package usage

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"claude-code-statusline/internal/sharedfile"
)

const okBody = `{"limits":[{"kind":"weekly_scoped","scope_key":"fable","percent":12}]}`

// env is one config directory, one cache directory and one fake API.
type env struct {
	t          *testing.T
	client     *Client
	configDir  string
	transcript string
	store      store
	requests   atomic.Int64
	credReads  atomic.Int64
	credWrites int

	mu       sync.Mutex
	warnings []string
}

// newEnv starts a fake API that offers HTTP/2, like the real one, and writes
// usable credentials. The client is the production client, except that it
// calls the fake API, trusts its certificate and counts credential reads.
func newEnv(t *testing.T, handler http.HandlerFunc) *env {
	t.Helper()
	root := t.TempDir()
	e := &env{t: t, configDir: filepath.Join(root, "cfg")}
	e.transcript = filepath.Join(e.configDir, "projects", "p", "s.jsonl")

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.requests.Add(1)
		handler(w, r)
	}))
	server.EnableHTTP2 = true
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)

	c := New(filepath.Join(root, "cache"), "claude-code-statusline/test", func(msg string) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.warnings = append(e.warnings, msg)
	})
	c.endpoint = server.URL + "/api/oauth/usage"
	c.goos = "linux"
	tr := c.httpClient.Transport.(*http.Transport)
	tr.TLSClientConfig = &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
	// A custom TLS config turns HTTP/2 off by itself. Asking for it again
	// leaves the production TLSNextProto setting as the only guard.
	tr.ForceAttemptHTTP2 = true
	c.readFile = func(path string, limit int64) ([]byte, error) {
		e.credReads.Add(1)
		return sharedfile.ReadRegular(path, limit)
	}
	e.client = c
	e.store = store{path: statePath(c.cacheDir, e.configDir, c.goos), rename: os.Rename}
	e.writeCreds(nil)
	return e
}

func reply(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }
}

// writeCreds rewrites the credentials file. Every call yields a new stamp.
func (e *env) writeCreds(edit func(map[string]any)) {
	e.t.Helper()
	e.writeCredsRaw(credJSON(e.t, edit))
}

func (e *env) credPath() string { return filepath.Join(e.configDir, ".credentials.json") }

func (e *env) writeCredsRaw(data []byte) {
	e.t.Helper()
	if err := os.MkdirAll(e.configDir, 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(e.credPath(), data, 0o600); err != nil {
		e.t.Fatal(err)
	}
	e.credWrites++
	mtime := testNow.Add(time.Duration(e.credWrites) * time.Second)
	if err := os.Chtimes(e.credPath(), mtime, mtime); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) lookup(after time.Duration) Snapshot {
	return e.client.Lookup(e.transcript, testNow.Add(after))
}

// saved decodes the state file without any of the cleaning read() does.
func (e *env) saved() state {
	e.t.Helper()
	data, err := os.ReadFile(e.store.path)
	if err != nil {
		e.t.Fatal(err)
	}
	var s state
	if err := json.Unmarshal(data, &s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// editState changes the state file the way another process would.
func (e *env) editState(edit func(*state)) {
	e.t.Helper()
	s := e.saved()
	edit(&s)
	if err := e.store.write(s); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) wantRequests(want int64) {
	e.t.Helper()
	if got := e.requests.Load(); got != want {
		e.t.Fatalf("%d requests, want %d", got, want)
	}
}

func (e *env) wantCredReads(want int64) {
	e.t.Helper()
	if got := e.credReads.Load(); got != want {
		e.t.Fatalf("%d credential reads, want %d", got, want)
	}
}

func (e *env) wantWarnings(want ...string) {
	e.t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if !slices.Equal(e.warnings, want) {
		e.t.Fatalf("warnings = %q, want %q", e.warnings, want)
	}
}

// wantFable checks that the snapshot holds only the fable limit. A negative
// percentage means that nothing may be shown.
func (e *env) wantFable(got Snapshot, percent float64) {
	e.t.Helper()
	if percent < 0 {
		if !got.Empty() {
			e.t.Fatalf("Lookup() = %+v, want nothing", got)
		}
		return
	}
	if len(got.Scoped) != 1 || got.Scoped[0].Label != "fable" || got.Scoped[0].UsedPercentage != percent ||
		got.FiveHour != nil || got.SevenDay != nil || got.Spend != nil {
		e.t.Fatalf("Lookup() = %+v, want only fable at %v", got, percent)
	}
}
