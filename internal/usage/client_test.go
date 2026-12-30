package usage

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewUsesTheProductionSettings(t *testing.T) {
	c := New("cache", "agent", nil)
	if c.endpoint != "https://api.anthropic.com/api/oauth/usage" {
		t.Errorf("endpoint = %q", c.endpoint)
	}
	if c.httpClient.Timeout != 2*time.Second {
		t.Errorf("timeout = %v", c.httpClient.Timeout)
	}
	if err := c.httpClient.CheckRedirect(nil, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Errorf("CheckRedirect() = %v", err)
	}
	tr := c.httpClient.Transport.(*http.Transport)
	if tr.TLSNextProto == nil || len(tr.TLSNextProto) != 0 {
		t.Error("TLSNextProto does not turn HTTP/2 off")
	}
	if !tr.DisableKeepAlives || tr.TLSClientConfig != nil {
		t.Errorf("unexpected transport settings")
	}
	if reflect.ValueOf(tr.Proxy).Pointer() != reflect.ValueOf(http.ProxyFromEnvironment).Pointer() {
		t.Error("Proxy is not http.ProxyFromEnvironment")
	}
}

func TestRequestShape(t *testing.T) {
	type seen struct {
		method, uri, proto string
		header             http.Header
	}
	got := make(chan seen, 1)
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		got <- seen{r.Method, r.RequestURI, r.Proto, r.Header.Clone()}
		io.WriteString(w, okBody)
	})
	e.wantFable(e.lookup(0), 12)
	e.wantRequests(1)
	r := <-got
	if r.method != "GET" || r.uri != "/api/oauth/usage" || r.proto != "HTTP/1.1" {
		t.Errorf("request = %s %s %s", r.method, r.uri, r.proto)
	}
	for name, want := range map[string]string{
		"Authorization":  "Bearer " + testToken,
		"Anthropic-Beta": "oauth-2025-04-20",
		"Accept":         "application/json",
		"User-Agent":     "claude-code-statusline/test",
	} {
		if values := r.header.Values(name); len(values) != 1 || values[0] != want {
			t.Errorf("header %s = %q, want %q", name, values, want)
		}
	}
	e.wantWarnings()
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var second atomic.Int64
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		second.Add(1)
		io.WriteString(w, okBody)
	}))
	defer other.Close()
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	})
	e.wantFable(e.lookup(0), -1)
	e.wantRequests(1)
	if second.Load() != 0 {
		t.Fatal("the redirect target received a request")
	}
	e.wantWarnings("usage API: HTTP 302")
}

func TestTimeouts(t *testing.T) {
	// The handlers must not react to the client going away: a handler that
	// returns then ends the body cleanly, and the client can still see that
	// end while it closes the connection.
	var release chan struct{}
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"slow headers", func(http.ResponseWriter, *http.Request) { <-release }},
		{"stalled body", func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"limits":`)
			w.(http.Flusher).Flush()
			<-release
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			release = make(chan struct{})
			e := newEnv(t, tt.handler)
			t.Cleanup(func() { close(release) }) // before the server closes
			e.client.httpClient.Timeout = 80 * time.Millisecond
			start := time.Now()
			e.wantFable(e.lookup(0), -1)
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("Lookup() took %v", elapsed)
			}
			e.wantWarnings("usage API: timeout")
			if got, want := e.saved().NextAttempt, testNow.Add(5*time.Minute).Unix(); got != want {
				t.Fatalf("next attempt = %d, want %d", got, want)
			}
		})
	}
}

func TestNetworkError(t *testing.T) {
	t.Run("nothing listens", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		closed := httptest.NewTLSServer(nil)
		e.client.endpoint = closed.URL
		closed.Close()
		e.wantFable(e.lookup(0), -1)
		e.wantWarnings("usage API: network error")
	})
	t.Run("untrusted certificate", func(t *testing.T) {
		e := newEnv(t, reply(okBody))
		e.client.httpClient.Transport.(*http.Transport).TLSClientConfig = &tls.Config{}
		e.wantFable(e.lookup(0), -1)
		e.wantRequests(0)
		e.wantWarnings("usage API: network error")
	})
	t.Run("body cut short", func(t *testing.T) {
		e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, okBody)
		})
		e.wantFable(e.lookup(0), -1)
		e.wantWarnings("usage API: network error")
	})
}

// TestEndlessBody: reading must stop at the size limit, not at the timeout.
func TestEndlessBody(t *testing.T) {
	e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 32<<10)
		for r.Context().Err() == nil {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	})
	e.wantFable(e.lookup(0), -1)
	e.wantWarnings("usage API: bad response")
}

func TestResponseBodies(t *testing.T) {
	pad := func(size int) string { return okBody + strings.Repeat(" ", size-len(okBody)) }
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"exactly 256 KiB", pad(256 << 10), true},
		{"over 256 KiB", pad(256<<10 + 1), false},
		{"not JSON", "<html>", false},
		{"empty object", "{}", false},
		{"array", "[]", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, reply(tt.body))
			got := e.lookup(0)
			if tt.ok {
				e.wantFable(got, 12)
				e.wantWarnings()
				return
			}
			e.wantFable(got, -1)
			e.wantWarnings("usage API: bad response")
		})
	}
}

func TestBackoffAfterErrorStatus(t *testing.T) {
	date := func(d time.Duration) string { return testNow.Add(d).Format(http.TimeFormat) }
	tests := []struct {
		status     int
		retryAfter string
		want       time.Duration
	}{
		{401, "", 5 * time.Minute},
		{403, "", 5 * time.Minute},
		{500, "", 5 * time.Minute},
		{503, "3600", 5 * time.Minute}, // only 429 honors Retry-After
		{429, "", 15 * time.Minute},
		{429, "30", 15 * time.Minute},
		{429, "1200", 20 * time.Minute},
		{429, "7200", 60 * time.Minute},
		{429, "9223372036854775807", 60 * time.Minute},
		{429, date(25 * time.Minute), 25 * time.Minute},
		{429, date(3 * time.Hour), 60 * time.Minute},
		{429, date(-time.Hour), 15 * time.Minute},
		{429, "-1200", 15 * time.Minute},
		{429, "soon", 15 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d %q", tt.status, tt.retryAfter), func(t *testing.T) {
			e := newEnv(t, func(w http.ResponseWriter, _ *http.Request) {
				if tt.retryAfter != "" {
					w.Header().Set("Retry-After", tt.retryAfter)
				}
				w.WriteHeader(tt.status)
				io.WriteString(w, okBody) // an error body is never used
			})
			e.wantFable(e.lookup(0), -1)
			e.wantWarnings(fmt.Sprintf("usage API: HTTP %d", tt.status))
			if got := time.Duration(e.saved().NextAttempt-testNow.Unix()) * time.Second; got != tt.want {
				t.Fatalf("next attempt in %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTokenStaysPrivate lets the server echo the token in every place it
// controls and checks that none of it comes out again.
func TestTokenStaysPrivate(t *testing.T) {
	for _, status := range []int{200, 302, 429, 500} {
		e := newEnv(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://"+testToken+".invalid/")
			w.Header().Set("Retry-After", testToken)
			w.WriteHeader(status)
			io.WriteString(w, `{"error":"`+testToken+`"}`)
		})
		got := e.lookup(0)
		e.wantRequests(1)
		file, err := os.ReadFile(e.store.path)
		if err != nil {
			t.Fatal(err)
		}
		captured := fmt.Sprintf("%+v %q %s", got, e.warnings, file)
		if strings.Contains(captured, "sentinel") {
			t.Fatalf("status %d: the token leaked", status)
		}
	}
}

const debugChildEnv = "USAGE_TEST_HTTP2_DEBUG_CHILD"

// TestHTTP2DebugChild is the body of the subprocess of the next test.
func TestHTTP2DebugChild(t *testing.T) {
	if os.Getenv(debugChildEnv) == "" {
		t.Skip("only runs as a subprocess")
	}
	e := newEnv(t, reply(okBody))
	e.wantFable(e.lookup(0), 12)
	fmt.Printf("child sent %d request\n", e.requests.Load())
}

// TestHTTP2DebugDoesNotPrintTheToken guards the HTTP/1.1-only transport: with
// this GODEBUG value Go's HTTP/2 code logs every request header to stderr.
func TestHTTP2DebugDoesNotPrintTheToken(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHTTP2DebugChild$", "-test.v")
	cmd.Env = append(os.Environ(), debugChildEnv+"=1", "GODEBUG=http2debug=2")
	out, err := cmd.CombinedOutput()
	if strings.Contains(string(out), testToken) {
		t.Fatal("the token was printed")
	}
	if err != nil || !strings.Contains(string(out), "child sent 1 request") {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
}
