package usage

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"claude-code-statusline/internal/sharedfile"
)

func TestLookupSendsAtMostOncePerInterval(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.wantFable(e.lookup(0), 12)
	e.wantRequests(1)
	e.wantCredReads(1)

	// Not due and an unchanged stamp: the credentials are not even opened.
	e.wantFable(e.lookup(5*time.Minute-time.Second), 12)
	e.wantRequests(1)
	e.wantCredReads(1)

	e.wantFable(e.lookup(5*time.Minute), 12)
	e.wantRequests(2)
	e.wantCredReads(2)
	e.wantWarnings()
}

func TestLookupIntervalIgnoresFractionsOfASecond(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(900 * time.Millisecond)
	e.lookup(5*time.Minute + 100*time.Millisecond) // 4m59.2s later
	e.wantRequests(1)
}

func TestLookupReservesTheAttemptBeforeSending(t *testing.T) {
	var e *env
	var during atomic.Int64
	e = newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		data, _ := os.ReadFile(e.store.path)
		var s state
		_ = json.Unmarshal(data, &s)
		during.Store(s.NextAttempt)
		w.Write([]byte(okBody))
	})
	e.lookup(0)
	if want := testNow.Add(5 * time.Minute).Unix(); during.Load() != want {
		t.Fatalf("next attempt during the request = %d, want %d", during.Load(), want)
	}
}

func TestLookupReservesTheAttemptBeforeReadingCredentials(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	reads := 0
	e.client.readFile = func(string, int64) ([]byte, error) {
		reads++
		if got, want := e.saved().NextAttempt, testNow.Add(11*time.Minute).Unix(); got != want {
			t.Errorf("next attempt during the read = %d, want %d", got, want)
		}
		return nil, errors.New("busy")
	}
	e.lookup(6 * time.Minute)
	e.lookup(7 * time.Minute) // the failed read used up the interval
	if reads != 1 {
		t.Fatalf("%d credential reads, want 1", reads)
	}
}

func TestLookupHonorsAnAbandonedReservation(t *testing.T) {
	// A process killed during its first request leaves only the reservation.
	e := newEnv(t, reply(okBody))
	if err := e.store.write(state{Version: stateVersion, NextAttempt: testNow.Add(time.Minute).Unix()}); err != nil {
		t.Fatal(err)
	}
	e.wantFable(e.lookup(0), -1)
	e.wantRequests(0)
	e.wantFable(e.lookup(time.Minute), 12)
}

func TestLookupWithoutAWritableCache(t *testing.T) {
	t.Run("the cache directory cannot be created", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.client.cacheDir = filepath.Join(e.credPath(), "cache") // below a file
		e.wantFable(e.lookup(0), -1)
		e.wantRequests(0)
		e.wantCredReads(0)
	})
	t.Run("the first write fails", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.client.rename = func(string, string) error { return errors.New(e.store.path) }
		e.wantFable(e.lookup(0), -1)
		e.wantRequests(0)
		e.wantCredReads(0)
		e.wantWarnings("usage API: cache write failed")
	})
	t.Run("the first write fails with cached data", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.lookup(0)
		e.client.rename = func(string, string) error { return errors.New("busy") }
		e.wantFable(e.lookup(6*time.Minute), 12)
		e.writeCreds(nil) // a new stamp: the data may belong to someone else
		e.wantFable(e.lookup(6*time.Minute), -1)
		e.wantRequests(1)
	})
	t.Run("the write before the request fails", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		calls := 0
		e.client.rename = func(from, to string) error {
			if calls++; calls > 1 {
				return errors.New("busy")
			}
			return os.Rename(from, to)
		}
		e.wantFable(e.lookup(0), -1)
		e.wantCredReads(1)
		e.wantRequests(0)
		e.wantWarnings("usage API: cache write failed")
	})
	t.Run("the result write fails", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.client.rename = func(from, to string) error {
			if e.requests.Load() > 0 {
				return errors.New("busy")
			}
			return os.Rename(from, to)
		}
		e.wantFable(e.lookup(0), 12)
		e.wantWarnings("usage API: cache write failed")
	})
	t.Run("no cache directory", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.client.cacheDir = ""
		e.wantFable(e.lookup(0), -1)
		e.wantRequests(0)
		e.wantCredReads(0)
	})
}

func TestLookupWithAnUnusableToken(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	e.writeCreds(func(m map[string]any) { m["expiresAt"] = testNow.UnixMilli() })

	e.wantFable(e.lookup(6*time.Minute), 12) // old data stays
	e.wantCredReads(2)
	e.wantFable(e.lookup(10*time.Minute), 12)
	e.wantCredReads(2) // not read again within 5 minutes
	e.wantFable(e.lookup(11*time.Minute), 12)
	e.wantCredReads(3)
	e.wantRequests(1)
	e.wantWarnings()
}

func TestLookupWithUnusableCredentials(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env)
	}{
		{"missing file", func(e *env) { os.Remove(e.credPath()) }},
		{"directory", func(e *env) { os.Remove(e.credPath()); os.Mkdir(e.credPath(), 0o700) }},
		{"bad JSON", func(e *env) { e.writeCredsRaw([]byte("{")) }},
		{"over 1 MiB", func(e *env) {
			e.writeCredsRaw(append(credJSON(t, nil), strings.Repeat(" ", 1<<20)...))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, reply(okBody))
			e.lookup(0)
			tt.setup(e)
			e.wantFable(e.lookup(time.Minute), -1)
			e.wantFable(e.lookup(6*time.Minute), -1)
			e.wantRequests(1)
			e.wantWarnings()
		})
	}
	t.Run("a read failure with an unchanged stamp keeps the data", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.lookup(0)
		e.client.readFile = func(string, int64) ([]byte, error) { return nil, errors.New("busy") }
		e.wantFable(e.lookup(6*time.Minute), 12)
		e.wantRequests(1)
		e.wantWarnings()
	})
}

// Without a login, for example with only an API key, there is nothing to show
// and nothing to send. The file must not be read again on every run.
func TestLookupWithoutALogin(t *testing.T) {
	for name, content := range map[string]string{
		"only MCP tokens":  `{"mcpOAuth":{"server":{"accessToken":"other"}}}`,
		"ids but no token": `{"claudeAiOauth":{"organizationUuid":"org-uuid-1","accountUuid":"account-uuid-1"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, reply(okBody))
			e.wantFable(e.lookup(0), 12)
			e.wantCredReads(1)

			// Logged out: the old numbers go at once.
			e.writeCredsRaw([]byte(content))
			e.wantFable(e.lookup(time.Minute), -1)
			e.wantCredReads(2)
			e.wantFable(e.lookup(2*time.Minute), -1)
			e.wantCredReads(2)
			if s := e.saved(); s.FetchedAt != 0 || s.Limits.Scoped != nil {
				t.Fatalf("saved state still holds the old account: %+v", s)
			}
			e.wantRequests(1)

			// Logged in again: no need to wait for the interval.
			e.writeCreds(nil)
			e.wantFable(e.lookup(3*time.Minute), 12)
			e.wantRequests(2)
			e.wantWarnings()
		})
	}
}

// Claude Code may be rewriting the file while it is read. A half-written file
// says nothing about the account, so the data must come back with the file.
func TestLookupReadsAHalfWrittenFileAgain(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	e.writeCredsRaw([]byte(`{"claudeAiOauth":{"accessToken":"x"`))
	e.wantFable(e.lookup(time.Minute), -1)
	e.wantCredReads(2)
	e.wantFable(e.lookup(time.Minute), -1)
	e.wantCredReads(3) // the stamp was not saved, so the next run looks again

	e.writeCreds(nil)
	e.wantFable(e.lookup(2*time.Minute), 12)
	e.wantRequests(1)
	e.wantWarnings()
}

func TestLookupReadsUnusualStateFiles(t *testing.T) {
	version2 := func(next time.Duration) string {
		data, _ := json.Marshal(map[string]any{
			"version": 2, "next_attempt_at": testNow.Add(next).Unix(), "fetched_at": testNow.Unix(),
			"identity": testIdentity, "limits": map[string]any{"five_hour": map[string]any{"used_percentage": 50}},
		})
		return string(data)
	}
	tests := []struct {
		name     string
		content  string
		requests int64
	}{
		{"corrupt", "{", 1},
		{"over 64 KiB", strings.Repeat(" ", 64<<10+1), 1},
		{"unknown version, not due", version2(time.Minute), 0},
		{"unknown version, due", version2(-time.Minute), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, reply(okBody))
			e.store.mustWriteRaw(t, tt.content)
			got := e.lookup(0)
			e.wantRequests(tt.requests)
			if tt.requests == 0 {
				e.wantFable(got, -1)
				return
			}
			e.wantFable(got, 12)
		})
	}
	t.Run("unreadable", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		if err := os.MkdirAll(e.store.path, 0o700); err != nil {
			t.Fatal(err)
		}
		e.wantFable(e.lookup(0), -1)
		e.wantRequests(0)
		e.wantCredReads(0)
		e.wantWarnings()
	})
}

func TestLookupNextAttemptFarAhead(t *testing.T) {
	tests := []struct {
		ahead    time.Duration
		requests int64
	}{
		{60*time.Minute + time.Second, 1},
		{66 * time.Minute, 2},
	}
	for _, tt := range tests {
		e := newEnv(t, reply(okBody))
		e.lookup(0)
		e.editState(func(s *state) { s.NextAttempt = testNow.Add(tt.ahead).Unix() })
		e.wantFable(e.lookup(0), 12)
		e.wantRequests(tt.requests)
	}
}

func TestLookupMergesConcurrentResults(t *testing.T) {
	other := limits{Scoped: []ScopedLimit{{"fable", Window{77, 0}}}}
	at := func(d time.Duration) int64 { return testNow.Add(d).Unix() }
	tests := []struct {
		name     string
		edit     func(*state) // what the other process writes during the request
		percent  float64
		next     int64
		fetched  int64
		identity bool // the account of the other process differs
	}{
		{"a longer backoff survives a success",
			func(s *state) { s.NextAttempt = at(40 * time.Minute) }, 12, at(40 * time.Minute), at(0), false},
		{"an implausible backoff does not",
			func(s *state) { s.NextAttempt = at(70 * time.Minute) }, 12, at(5 * time.Minute), at(0), false},
		{"newer data survives",
			func(s *state) { s.FetchedAt, s.Limits = at(time.Minute), other }, 77, at(5 * time.Minute), at(time.Minute), false},
		{"older data does not",
			func(s *state) { s.FetchedAt, s.Limits = at(-time.Minute), other }, 12, at(5 * time.Minute), at(0), false},
		{"data from the future does not",
			func(s *state) { s.FetchedAt, s.Limits = at(time.Hour), other }, 12, at(5 * time.Minute), at(0), false},
		{"another account is not merged",
			func(s *state) {
				s.Identity, s.NextAttempt, s.FetchedAt, s.Limits = testIdentity, at(40*time.Minute), at(time.Minute), other
			}, 12, at(5 * time.Minute), at(0), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var e *env
			e = newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
				e.editState(tt.edit)
				w.Write([]byte(okBody))
			})
			e.wantFable(e.lookup(0), tt.percent)
			s := e.saved()
			if s.NextAttempt != tt.next || s.FetchedAt != tt.fetched || s.Limits.Scoped[0].UsedPercentage != tt.percent {
				t.Fatalf("saved state = %+v", s)
			}
			if s.Identity == testIdentity {
				t.Fatal("the other account was kept")
			}
		})
	}
}

// TestLookupKeepsALongBackoff covers two processes that send their requests
// at the same moment. The one that gets data saves its result, with the
// normal interval, right over the backoff that the other one just saved.
func TestLookupKeepsALongBackoff(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	backoff := testNow.Add(time.Hour).Unix()
	overwritten := false
	e.client.rename = func(from, to string) error {
		err := os.Rename(from, to)
		if err == nil && !overwritten && e.saved().NextAttempt == backoff {
			overwritten = true
			e.editState(func(s *state) {
				s.NextAttempt = testNow.Add(5 * time.Minute).Unix()
				s.FetchedAt, s.Limits = testNow.Unix(), limits{Scoped: []ScopedLimit{{"fable", Window{12, 0}}}}
			})
		}
		return err
	}
	e.wantFable(e.lookup(0), 12) // what the other process got
	if s := e.saved(); !overwritten || s.NextAttempt != backoff || s.FetchedAt != testNow.Unix() || len(s.Limits.Scoped) != 1 {
		t.Fatalf("overwritten %v, saved state = %+v; want the backoff and the other process's data", overwritten, s)
	}
	e.wantFable(e.lookup(59*time.Minute), 12)
	e.wantRequests(1)
}

// TestLookupLeavesAnotherAccountsStateAlone: the user logged in to another
// account while the request ran, and a newer process already saved its state.
func TestLookupLeavesAnotherAccountsStateAlone(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	next := testNow.Add(5 * time.Minute).Unix()
	replaced := false
	e.client.rename = func(from, to string) error {
		err := os.Rename(from, to)
		if err == nil && !replaced && e.saved().NextAttempt > next {
			replaced = true
			e.editState(func(s *state) { s.Identity, s.NextAttempt = testIdentity, next })
		}
		return err
	}
	e.wantFable(e.lookup(0), -1)
	if s := e.saved(); !replaced || s.Identity != testIdentity || s.NextAttempt != next {
		t.Fatalf("replaced %v, saved state = %+v, want the other account's", replaced, s)
	}
}

// TestLookupKeepsABackoffSavedDuringTheCredentialRead covers a token refresh
// while another process waits for its answer.
func TestLookupKeepsABackoffSavedDuringTheCredentialRead(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	backoff := testNow.Add(40 * time.Minute).Unix()
	e.writeCreds(func(m map[string]any) { m["accessToken"] = "refreshed" })
	e.client.readFile = func(path string, limit int64) ([]byte, error) {
		e.editState(func(s *state) { s.NextAttempt = backoff })
		return sharedfile.ReadRegular(path, limit)
	}
	e.wantFable(e.lookup(time.Minute), 12)
	if got := e.saved().NextAttempt; got != backoff {
		t.Fatalf("next attempt = %d, want the other process's %d", got, backoff)
	}
}

func TestLookupAfterAnAccountChange(t *testing.T) {
	status := atomic.Int64{}
	status.Store(200)
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(status.Load()))
		w.Write([]byte(okBody))
	})
	e.wantFable(e.lookup(0), 12)
	before := e.saved().Identity

	// The new account's request fails: the old account's data must not show,
	// and the old account's backoff must not count.
	e.editState(func(s *state) { s.NextAttempt = testNow.Add(time.Hour).Unix() })
	status.Store(500)
	e.writeCreds(func(m map[string]any) { m["accountUuid"] = "account-uuid-2" })
	e.wantFable(e.lookup(time.Minute), -1)
	e.wantRequests(2)
	s := e.saved()
	if s.Identity == before || s.FetchedAt != 0 || s.Limits.Scoped != nil {
		t.Fatalf("saved state still holds the old account: %+v", s)
	}
	if want := testNow.Add(6 * time.Minute).Unix(); s.NextAttempt != want {
		t.Fatalf("next attempt = %d, want %d", s.NextAttempt, want)
	}

	// Back to an account whose token has expired: nothing to show or send,
	// and the interval counts as used.
	e.writeCreds(func(m map[string]any) { m["expiresAt"] = testNow.UnixMilli() })
	e.wantFable(e.lookup(2*time.Minute), -1)
	e.wantRequests(2)
	if want := testNow.Add(7 * time.Minute).Unix(); e.saved().NextAttempt != want {
		t.Fatalf("next attempt = %d, want %d", e.saved().NextAttempt, want)
	}
}

func TestLookupAfterATokenRefresh(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	e.writeCreds(func(m map[string]any) { m["accessToken"] = "another-token" })
	e.wantFable(e.lookup(time.Minute), 12)
	e.wantCredReads(2)
	e.wantFable(e.lookup(2*time.Minute), 12) // the new stamp was saved
	e.wantCredReads(2)
	e.wantRequests(1)
}

func TestLookupKeepsOldDataAfterAFailure(t *testing.T) {
	var status atomic.Int64
	status.Store(200)
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(status.Load()))
		w.Write([]byte(okBody))
	})
	e.lookup(0)
	status.Store(429)
	got := e.lookup(6 * time.Minute)
	e.wantFable(got, 12)
	if got.Stale {
		t.Fatal("6 minutes old data is marked stale")
	}
	e.wantWarnings("usage API: HTTP 429")
	got = e.lookup(16 * time.Minute)
	e.wantFable(got, 12)
	if !got.Stale {
		t.Fatal("16 minutes old data is not marked stale")
	}
	e.wantRequests(2)
}

func TestLookupSuccessWithoutItemsClearsOldData(t *testing.T) {
	var body atomic.Value
	body.Store(okBody)
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body.Load().(string))) })
	e.lookup(0)
	body.Store(`{"limits":[]}`)
	e.wantFable(e.lookup(6*time.Minute), -1)
	e.wantFable(e.lookup(7*time.Minute), -1)
	e.wantWarnings()
}

func TestLookupRemovesStaleTempFiles(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.lookup(0)
	temp := e.store.path + ".tmp-1"
	if err := os.WriteFile(temp, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := testNow.Add(-2 * time.Hour)
	if err := os.Chtimes(temp, old, old); err != nil {
		t.Fatal(err)
	}
	e.lookup(6 * time.Minute)
	if _, err := os.Stat(temp); err == nil {
		t.Fatal("the old temp file is still there")
	}
}

func TestLookupDoesNothingOnMacOS(t *testing.T) {
	e := newEnv(t, reply(okBody))
	e.client.goos = "darwin"
	e.wantFable(e.lookup(0), -1)
	e.wantRequests(0)
	e.wantCredReads(0)
	if _, err := os.Stat(e.client.cacheDir); err == nil {
		t.Fatal("the cache directory was created")
	}
}

func TestLookupRejectsOtherTranscriptPaths(t *testing.T) {
	e := newEnv(t, reply(okBody))
	for _, path := range []string{"", "s.jsonl", filepath.Join(e.configDir, "s.jsonl")} {
		e.wantFable(e.client.Lookup(path, testNow), -1)
	}
	e.wantRequests(0)
	e.wantCredReads(0)
}

func TestLookupSharesTheStateFileAcrossPathCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("needs a case-insensitive file system")
	}
	e := newEnv(t, reply(okBody))
	e.client.goos = "windows"
	e.lookup(0)
	upper := filepath.Join(filepath.Dir(e.configDir), "CFG", "projects", "q", "t.jsonl")
	e.wantFable(e.client.Lookup(upper, testNow), 12)
	e.wantRequests(1)
}

func TestLookupWithoutAWarnFunction(t *testing.T) {
	e := newEnv(t, reply("{}"))
	e.client.warnFunc = nil
	e.wantFable(e.lookup(0), -1)
	e.wantRequests(1)
}

// TestStateFileHoldsOnlyAllowedFields compares the file with an allow list,
// so a new field has to be added here on purpose.
func TestStateFileHoldsOnlyAllowedFields(t *testing.T) {
	for _, fixture := range []string{"usage-max.json", "usage-team.json", "usage-enterprise.json"} {
		t.Run(fixture, func(t *testing.T) { checkStateFields(t, fixture) })
	}
}

func checkStateFields(t *testing.T, fixture string) {
	body, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, reply(string(body)))
	if e.lookup(0).Empty() {
		t.Fatal("the fixture yields nothing to store")
	}
	data, err := os.ReadFile(e.store.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"sentinel", "uuid-1", "tier-a", "severity"} {
		if strings.Contains(string(data), secret) {
			t.Errorf("the state file contains %q", secret)
		}
	}
	allowed := []string{
		"version", "next_attempt_at", "fetched_at", "credentials_mtime_ns", "credentials_size", "identity", "limits",
		"five_hour", "seven_day", "scoped", "spend", "label", "used_percentage", "resets_at", "used_usd", "limit_usd",
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for key, child := range v {
				if !slices.Contains(allowed, key) {
					t.Errorf("unexpected field %q", key)
				}
				walk(child)
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	walk(decoded)
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(e.store.path); info.Mode().Perm() != 0o600 {
			t.Errorf("state file mode = %v", info.Mode())
		}
		if info, _ := os.Stat(e.client.cacheDir); info.Mode().Perm() != 0o700 {
			t.Errorf("cache directory mode = %v", info.Mode())
		}
	}
}

func TestDefaultCacheDir(t *testing.T) {
	base := t.TempDir()
	for _, key := range []string{"LocalAppData", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(key, base)
	}
	dir, err := DefaultCacheDir()
	if err != nil || filepath.Base(dir) != "claude-code-statusline" || !strings.HasPrefix(dir, base) {
		t.Fatalf("DefaultCacheDir() = %q, %v", dir, err)
	}
	for _, key := range []string{"LocalAppData", "XDG_CACHE_HOME", "HOME"} {
		t.Setenv(key, "")
	}
	if dir, err := DefaultCacheDir(); err == nil || dir != "" {
		t.Fatalf("DefaultCacheDir() = %q, %v; want an error", dir, err)
	}
}
