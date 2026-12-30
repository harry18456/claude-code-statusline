package usage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-code-statusline/internal/sharedfile"
)

const (
	stateVersion = 1
	maxStateSize = 64 << 10

	staleAfter      = 15 * time.Minute // older data is marked stale
	dropAfter       = 24 * time.Hour   // older data is not shown
	maxFetchedAhead = 5 * time.Minute  // later than now: the clock was changed
	maxAttemptAhead = 65 * time.Minute // same, for the next attempt

	renameTries  = 3
	renameDelay  = 20 * time.Millisecond
	staleTempAge = time.Hour
)

// stamp tells whether the credentials file changed, without opening it.
type stamp struct {
	ModTime int64 `json:"credentials_mtime_ns"`
	Size    int64 `json:"credentials_size"`
}

// state is the content of one state file. It must never hold a token, an
// account id or raw response text. Times are unix seconds; 0 means never.
type state struct {
	Version     int   `json:"version"`
	NextAttempt int64 `json:"next_attempt_at"`
	FetchedAt   int64 `json:"fetched_at"`
	stamp
	Identity string `json:"identity"` // account fingerprint; "" when unknown
	Limits   limits `json:"limits"`
}

// due reports whether a request may be sent.
// Implausible times never get here: read drops them.
func (s state) due(now time.Time) bool {
	return now.Unix() >= s.NextAttempt
}

func tooFarAhead(at int64, now time.Time, limit time.Duration) bool {
	return at > now.Add(limit).Unix()
}

// postpone moves the next attempt to at least d after now, never closer.
func (s *state) postpone(now time.Time, d time.Duration) {
	next := now.Add(d)
	seconds := next.Unix()
	if next.Nanosecond() > 0 {
		seconds++ // round up, so the interval is never cut short
	}
	s.NextAttempt = max(s.NextAttempt, seconds)
}

// merge takes over what another process saved for the same account.
// Implausible times never get here: read drops them.
func (s *state) merge(disk state) {
	if disk.Identity == "" || disk.Identity != s.Identity {
		return
	}
	s.NextAttempt = max(s.NextAttempt, disk.NextAttempt)
	if disk.FetchedAt > s.FetchedAt {
		s.FetchedAt, s.Limits = disk.FetchedAt, disk.Limits
	}
}

func (s *state) dropLimits() {
	s.FetchedAt, s.Limits = 0, limits{}
}

// clean re-applies the parsing rules to values from disk and drops times
// that can only come from a changed clock.
func (s *state) clean(now time.Time) {
	if tooFarAhead(s.NextAttempt, now, maxAttemptAhead) {
		s.NextAttempt = 0
	}
	if tooFarAhead(s.FetchedAt, now, maxFetchedAhead) {
		s.dropLimits()
	}
	if !validIdentity(s.Identity) {
		s.Identity = ""
	}
	for _, w := range []*Window{s.Limits.FiveHour, s.Limits.SevenDay} {
		if w != nil {
			*w = newWindow(w.UsedPercentage, w.ResetsAt)
		}
	}
	if spend := s.Limits.Spend; spend != nil {
		*spend = newSpend(spend.UsedPercentage, spend.UsedUSD, spend.LimitUSD)
	}
	s.Limits.Scoped = cleanScoped(s.Limits.Scoped)
}

// snapshot returns what may be shown at the given time.
func (s state) snapshot(now time.Time) Snapshot {
	if tooFarAhead(s.FetchedAt, now, maxFetchedAhead) || s.FetchedAt < now.Add(-dropAfter).Unix() {
		return Snapshot{}
	}
	current := func(w *Window) *Window {
		if w == nil || w.passed(now) {
			return nil
		}
		return w
	}
	out := Snapshot{
		FiveHour: current(s.Limits.FiveHour),
		SevenDay: current(s.Limits.SevenDay),
		Spend:    s.Limits.Spend,
	}
	for _, item := range s.Limits.Scoped {
		if !item.passed(now) {
			out.Scoped = append(out.Scoped, item)
		}
	}
	out.Stale = !out.Empty() && s.FetchedAt < now.Add(-staleAfter).Unix()
	return out
}

func (w Window) passed(now time.Time) bool {
	return w.ResetsAt != 0 && w.ResetsAt <= now.Unix()
}

// store reads and writes one state file.
type store struct {
	path   string
	rename func(from, to string) error
}

// statePath names the state file of a config directory. Windows paths that
// differ only in case are the same directory and share one file.
func statePath(cacheDir, configDir, goos string) string {
	if goos == "windows" {
		configDir = strings.ToLower(configDir)
	}
	return filepath.Join(cacheDir, "usage-"+shortHash(configDir)+".json")
}

// read returns the cleaned state. A missing, corrupt or oversized file is an
// empty state. Any other error is returned: the file may hold a backoff that
// cannot be seen right now, so the caller must not send a request.
func (f store) read(now time.Time) (state, error) {
	empty := state{Version: stateVersion}
	data, err := sharedfile.ReadRegular(f.path, maxStateSize)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, sharedfile.ErrTooLarge) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}

	var header struct {
		Version     lenient[int]   `json:"version"`
		NextAttempt lenient[int64] `json:"next_attempt_at"`
	}
	if json.Unmarshal(data, &header) != nil {
		return empty, nil
	}
	s := empty
	if header.Version.value == stateVersion {
		if json.Unmarshal(data, &s) != nil {
			return empty, nil
		}
	} else {
		s.NextAttempt = header.NextAttempt.value
	}
	s.clean(now)
	return s, nil
}

// write replaces the state file through a temp file and a rename. Another
// process that reads the file can block the rename on Windows for a moment,
// so the rename is retried.
func (f store) write(s state) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, f.tempPrefix()+"*") // mode 0600
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = f.renameWithRetry(temp.Name())
	}
	if err != nil {
		_ = os.Remove(temp.Name())
	}
	return err
}

func (f store) renameWithRetry(from string) error {
	var err error
	for try := 0; try < renameTries; try++ {
		if try > 0 {
			time.Sleep(renameDelay)
		}
		if err = f.rename(from, f.path); err == nil {
			return nil
		}
	}
	return err
}

func (f store) tempPrefix() string {
	return filepath.Base(f.path) + ".tmp-"
}

// removeStaleTemps deletes temp files of this state file that a killed
// process left behind.
func (f store) removeStaleTemps(now time.Time) {
	dir := filepath.Dir(f.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), f.tempPrefix()) {
			continue
		}
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > staleTempAge {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
