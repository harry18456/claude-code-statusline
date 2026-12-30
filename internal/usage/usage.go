// Package usage looks up quota values that the statusLine payload does not
// carry. It reads the login of the session's own Claude Code config
// directory, asks the usage API at most once per 5 minutes and caches the
// cleaned values. The rules are in docs/decisions/0002-usage-api-opt-in.md.
package usage

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"claude-code-statusline/internal/sharedfile"
)

// Window is one quota value.
type Window struct {
	UsedPercentage float64 `json:"used_percentage"`     // clamped to 0..100
	ResetsAt       int64   `json:"resets_at,omitempty"` // unix seconds; 0 when unknown
}

// ScopedLimit is a weekly quota for one model or surface.
type ScopedLimit struct {
	Label string `json:"label"` // sanitized: matches ^[a-z0-9._-]{1,16}$ and is not "5h", "7d" or "spend"
	Window
}

// Spend tells how much of a spend limit is used. The two amounts are a pair:
// LimitUSD is 0 when they are not both known in US dollars.
type Spend struct {
	UsedPercentage float64 `json:"used_percentage"` // clamped to 0..100
	UsedUSD        float64 `json:"used_usd,omitempty"`
	LimitUSD       float64 `json:"limit_usd,omitempty"`
}

// Snapshot is what the status line may show. The zero value shows nothing.
type Snapshot struct {
	FiveHour *Window
	SevenDay *Window
	Scoped   []ScopedLimit // at most 4, in response order
	Spend    *Spend
	Stale    bool // the data is older than 15 minutes
}

// Empty reports whether the snapshot holds no quota value.
func (s Snapshot) Empty() bool {
	return s.FiveHour == nil && s.SevenDay == nil && s.Spend == nil && len(s.Scoped) == 0
}

// Client looks up quota values through the usage API. Use New.
type Client struct {
	cacheDir  string
	userAgent string
	warnFunc  func(string)

	// Fixed in production; tests replace them.
	endpoint   string
	goos       string
	httpClient *http.Client
	readFile   func(path string, maxSize int64) ([]byte, error) // credentials only
	rename     func(from, to string) error
}

// New returns a client. cacheDir is where state files live; with "" every
// Lookup returns an empty Snapshot, because requests could not be limited.
// userAgent is sent as the User-Agent header. warn, when not nil, receives
// one short fixed message per problem, never a token, a path or response text.
func New(cacheDir, userAgent string, warn func(string)) *Client {
	return &Client{
		cacheDir:   cacheDir,
		userAgent:  userAgent,
		warnFunc:   warn,
		endpoint:   usageEndpoint,
		goos:       runtime.GOOS,
		httpClient: newHTTPClient(),
		readFile:   sharedfile.ReadRegular,
		rename:     os.Rename,
	}
}

// DefaultCacheDir returns the claude-code-statusline directory inside the
// user's cache directory.
func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "claude-code-statusline"), nil
}

// Lookup returns the quota values of the account that the session with this
// transcript is logged in to. It answers from the state file while no request
// is due. Every failure yields the best Snapshot that is still allowed.
func (c *Client) Lookup(transcriptPath string, now time.Time) Snapshot {
	// On macOS the login is in the Keychain; a credentials file would be a
	// leftover that may belong to another account.
	if c.goos == "darwin" || c.cacheDir == "" {
		return Snapshot{}
	}
	configDir, ok := ConfigDir(transcriptPath)
	if !ok {
		return Snapshot{}
	}
	credPath := filepath.Join(configDir, ".credentials.json")
	current, ok := statCredentials(credPath)
	if !ok {
		return Snapshot{}
	}
	// Whoever can write to the cache directory can plant numbers, and can
	// remove the file that limits the requests. A missing directory is fine:
	// it will be created with access for this user only.
	if info, err := os.Stat(c.cacheDir); err == nil && !privateDir(info) {
		c.warn("cache directory is not private")
		return Snapshot{}
	}
	file := store{path: statePath(c.cacheDir, configDir, c.goos), rename: c.rename}
	s, err := file.read(now)
	if err != nil {
		return Snapshot{}
	}
	if s.stamp == current && !s.due(now) {
		return s.snapshot(now)
	}
	return c.refresh(file, s, credPath, current, now)
}

func statCredentials(path string) (stamp, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return stamp{}, false
	}
	return stamp{ModTime: info.ModTime().UnixNano(), Size: info.Size()}, true
}

// refresh reads the credentials and, when a request is due, sends one. The
// next attempt is on disk before anything else happens, so a process that is
// killed half-way still counts against the interval.
func (c *Client) refresh(file store, s state, credPath string, current stamp, now time.Time) Snapshot {
	// Until the credentials are read, cached data is only known to belong to
	// this account when the file has not changed.
	var fallback Snapshot
	if s.stamp == current {
		fallback = s.snapshot(now)
	}

	due := s.due(now)
	if due {
		file.removeStaleTemps(now)
		s.postpone(now, attemptInterval)
	}
	if !c.save(file, s) {
		return fallback
	}

	data, err := c.readFile(credPath, maxCredentialsSize)
	if err != nil {
		return fallback
	}
	cred, ok := parseCredentials(data)
	if !ok {
		return fallback
	}

	if s.Identity != cred.identity {
		// An unknown account ("") is not a change: that state may hold the
		// reservation of a killed process, which still counts.
		if s.Identity != "" {
			due = true
			s.NextAttempt = 0
		}
		s.Identity = cred.identity
		s.dropLimits()
	}
	s.stamp = current
	if due {
		s.postpone(now, attemptInterval)
	}
	saved := c.mergeAndSave(file, &s, now)
	if !due || !saved || !cred.usable(now) {
		return s.snapshot(now)
	}

	got := c.fetch(cred.token, now)
	if got.problem != "" {
		c.warn(got.problem)
	}
	mergeFromDisk(file, &s, now)
	s.postpone(now, got.backoff)
	if got.problem == "" && s.FetchedAt <= now.Unix() {
		s.FetchedAt, s.Limits = now.Unix(), got.limits
	}
	c.save(file, s)
	if got.backoff > attemptInterval {
		c.keepBackoff(file, &s, now)
	}
	return s.snapshot(now)
}

// keepBackoff saves s again when another process has replaced the state file
// with an earlier next attempt. That happens when both send their requests at
// the same moment and the other one saves its result right after s was saved.
func (c *Client) keepBackoff(file store, s *state, now time.Time) {
	time.Sleep(settleDelay)
	disk, err := file.read(now)
	if err != nil || disk.Identity != s.Identity || disk.NextAttempt >= s.NextAttempt {
		return
	}
	s.merge(disk)
	c.save(file, *s)
}

// mergeFromDisk folds in what another process saved since s was read. When
// the file cannot be read, s stays as it is.
func mergeFromDisk(file store, s *state, now time.Time) {
	if disk, err := file.read(now); err == nil {
		s.merge(disk)
	}
}

func (c *Client) mergeAndSave(file store, s *state, now time.Time) bool {
	mergeFromDisk(file, s, now)
	return c.save(file, *s)
}

// save writes the state file and warns when that fails.
func (c *Client) save(file store, s state) bool {
	if err := file.write(s); err != nil {
		c.warn("cache write failed")
		return false
	}
	return true
}

// warn reports one of the fixed problem classes.
func (c *Client) warn(problem string) {
	if c.warnFunc != nil {
		c.warnFunc("usage API: " + problem)
	}
}
