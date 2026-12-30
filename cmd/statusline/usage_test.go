package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"claude-code-statusline/internal/model"
	"claude-code-statusline/internal/renderer"
	"claude-code-statusline/internal/usage"
)

// usageTranscript is fake on purpose: no test may touch a real config
// directory. The lookup itself is always replaced by a fake.
const usageTranscript = "/home/someone/.claude-team/projects/-work-app/" + sessionTestID + ".jsonl"

// usageNow is the clock every usage test runs on.
var usageNow = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

// fakeUsage is a usageSource that records how it was used.
type fakeUsage struct {
	snap     usage.Snapshot
	warnings []string // sent through warn during the lookup
	notOK    bool     // the source reports that lookups are not possible

	opened  int
	lookups int
	gotPath string
	gotNow  time.Time
}

func (f *fakeUsage) source(warn func(string)) (usageLookup, bool) {
	f.opened++
	if f.notOK {
		return nil, false
	}
	return func(transcriptPath string, now time.Time) usage.Snapshot {
		f.lookups++
		f.gotPath = transcriptPath
		f.gotNow = now
		for _, w := range f.warnings {
			warn(w)
		}
		return f.snap
	}, true
}

// warnLog collects warnings; the mutex lets the race detector prove that a
// late warning from an abandoned lookup never reaches it.
type warnLog struct {
	mu   sync.Mutex
	msgs []string
}

func (w *warnLog) add(msg string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.msgs = append(w.msgs, msg)
}

func (w *warnLog) all() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.msgs...)
}

// usagePayload builds a payload with an optional transcript path and an
// optional seven_day limit (sevenDayReset 0 means "no seven_day").
func usagePayload(t *testing.T, transcript string, sevenDayReset int64) *model.Payload {
	t.Helper()
	rate := ""
	if sevenDayReset != 0 {
		rate = fmt.Sprintf(`,"rate_limits":{"seven_day":{"used_percentage":55,"resets_at":%d}}`, sevenDayReset)
	}
	path := ""
	if transcript != "" {
		path = fmt.Sprintf(`,"transcript_path":%q`, transcript)
	}
	raw := `{"session_id":"` + sessionTestID + `","model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":200000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/project"}` + path + rate + `}`
	p, err := model.ParsePayload(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParsePayload: %v", err)
	}
	return p
}

func usageConfig(t *testing.T, args ...string) cliConfig {
	t.Helper()
	return parseCLIConfig(args, func(string) string { return "" })
}

func noEnv(string) string { return "" }

func TestParseCLIConfigUsageAPI(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "off by default", want: false},
		{name: "flag turns it on", args: []string{"--usage-api"}, want: true},
		{name: "explicit false", args: []string{"--usage-api=false"}, want: false},
		{name: "next to other flags", args: []string{"--ascii", "--usage-api", "--hide", "cost"}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := usageConfig(t, tt.args...)
			if cfg.UsageAPI != tt.want {
				t.Fatalf("UsageAPI = %v, want %v", cfg.UsageAPI, tt.want)
			}
			if len(cfg.Warnings) != 0 {
				t.Fatalf("warnings = %v, want none", cfg.Warnings)
			}
		})
	}
}

// TestParseCLIConfigUsageAPINeedsAFullyReadCommandLine covers arguments that
// end the parsing early. A boolean flag takes its value only after "=", so
// "--usage-api false" alone would leave the lookup on, and a "--hide rate"
// behind the bad argument would not be seen.
func TestParseCLIConfigUsageAPINeedsAFullyReadCommandLine(t *testing.T) {
	for _, args := range [][]string{
		{"--usage-api", "false"},
		{"--usage-api", "off", "--hide", "rate"},
		{"--usage-api", "--", "--hide", "rate"},
		{"--usage-api", "--no-such-flag", "--hide", "rate"},
		{"--usage-api", "--hide"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			cfg := usageConfig(t, args...)
			if cfg.UsageAPI {
				t.Fatal("UsageAPI is on")
			}
			requireWarning(t, cfg.Warnings, "ignoring --usage-api: some arguments were not understood")
		})
	}
	if cfg := usageConfig(t, "--hide", "rate", "typo"); len(cfg.Warnings) != 1 {
		t.Fatalf("warnings without the flag = %q, want only the one about the argument", cfg.Warnings)
	}
}

func TestResolveUsageSkipsTheLookup(t *testing.T) {
	envWith := func(name string) func(string) string {
		return func(key string) string {
			if key == name {
				return "x"
			}
			return ""
		}
	}
	tests := []struct {
		name       string
		args       []string
		transcript string
		getenv     func(string) string
	}{
		{name: "flag off", transcript: usageTranscript, getenv: noEnv},
		{name: "rate section hidden", args: []string{"--usage-api", "--hide", "rate"}, transcript: usageTranscript, getenv: noEnv},
		{name: "payload has no transcript path", args: []string{"--usage-api"}, getenv: noEnv},
		{name: "ANTHROPIC_API_KEY set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("ANTHROPIC_API_KEY")},
		{name: "ANTHROPIC_AUTH_TOKEN set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("ANTHROPIC_AUTH_TOKEN")},
		{name: "CLAUDE_CODE_OAUTH_TOKEN set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("CLAUDE_CODE_OAUTH_TOKEN")},
		{name: "CLAUDE_CODE_USE_BEDROCK set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("CLAUDE_CODE_USE_BEDROCK")},
		{name: "CLAUDE_CODE_USE_VERTEX set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("CLAUDE_CODE_USE_VERTEX")},
		{name: "CLAUDE_CODE_USE_FOUNDRY set", args: []string{"--usage-api"}, transcript: usageTranscript, getenv: envWith("CLAUDE_CODE_USE_FOUNDRY")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeUsage{snap: usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 62}}}
			var warns warnLog
			got := resolveUsage(usageConfig(t, tt.args...), usagePayload(t, tt.transcript, 0), tt.getenv, usageNow, fake.source, time.Second, warns.add)
			if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
				t.Fatalf("resolveUsage() = %+v, want the zero value", got)
			}
			if fake.opened != 0 || fake.lookups != 0 {
				t.Fatalf("source opened %d time(s), lookup ran %d time(s); want 0 and 0", fake.opened, fake.lookups)
			}
			if msgs := warns.all(); len(msgs) != 0 {
				t.Fatalf("warnings = %v, want none", msgs)
			}
		})
	}
}

func TestResolveUsageUnrelatedEnvDoesNotSkip(t *testing.T) {
	getenv := func(key string) string {
		if key == "CLAUDE_CONFIG_DIR" || key == "COLORTERM" {
			return "x"
		}
		return ""
	}
	fake := &fakeUsage{snap: usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 62}}}
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), getenv, usageNow, fake.source, time.Second, func(string) {})
	if fake.lookups != 1 || !got.SevenDay.Present {
		t.Fatalf("lookups = %d, SevenDay.Present = %v; want 1 and true", fake.lookups, got.SevenDay.Present)
	}
}

func TestResolveUsageSourceUnavailable(t *testing.T) {
	fake := &fakeUsage{notOK: true}
	var warns warnLog
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, fake.source, time.Second, warns.add)
	if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
		t.Fatalf("resolveUsage() = %+v, want the zero value", got)
	}
	if msgs := warns.all(); len(msgs) != 0 {
		t.Fatalf("warnings = %v, want none", msgs)
	}
	// A nil source must be safe too.
	got = resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, nil, time.Second, warns.add)
	if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
		t.Fatalf("resolveUsage(nil source) = %+v, want the zero value", got)
	}
}

func TestResolveUsageConvertsTheSnapshot(t *testing.T) {
	fiveHourReset := usageNow.Add(2 * time.Hour).Unix()
	weekReset := usageNow.Add(72 * time.Hour).Unix()
	otherReset := usageNow.Add(100 * time.Hour).Unix()
	fake := &fakeUsage{snap: usage.Snapshot{
		FiveHour: &usage.Window{UsedPercentage: 35, ResetsAt: fiveHourReset},
		SevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: weekReset},
		Scoped: []usage.ScopedLimit{
			{Label: "fable", Window: usage.Window{UsedPercentage: 48, ResetsAt: weekReset}},
			{Label: "opus", Window: usage.Window{UsedPercentage: 10, ResetsAt: otherReset}},
		},
		Spend: &usage.Spend{UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500},
		Stale: true,
	}}
	var warns warnLog
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, fake.source, time.Second, warns.add)

	want := renderer.UsageInfo{
		FiveHour: model.RateLimit{UsedPercentage: 35, ResetsAt: fiveHourReset, Present: true},
		SevenDay: model.RateLimit{UsedPercentage: 62, ResetsAt: weekReset, Present: true},
		Extra: []renderer.UsageLimit{
			{Label: "fable", UsedPercentage: 48, ResetsAt: weekReset},
			{Label: "opus", UsedPercentage: 10, ResetsAt: otherReset},
			// spend goes last and never carries a countdown
			{Label: "spend", UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500},
		},
		Stale: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolveUsage() =\n  %+v\nwant\n  %+v", got, want)
	}
	if fake.opened != 1 || fake.lookups != 1 {
		t.Fatalf("source opened %d time(s), lookup ran %d time(s); want 1 and 1", fake.opened, fake.lookups)
	}
	if fake.gotPath != usageTranscript {
		t.Fatalf("lookup got path %q, want %q", fake.gotPath, usageTranscript)
	}
	if !fake.gotNow.Equal(usageNow) {
		t.Fatalf("lookup got now %v, want %v", fake.gotNow, usageNow)
	}
	if msgs := warns.all(); len(msgs) != 0 {
		t.Fatalf("warnings = %v, want none", msgs)
	}
}

func TestResolveUsageEmptySnapshot(t *testing.T) {
	fake := &fakeUsage{}
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, fake.source, time.Second, func(string) {})
	if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
		t.Fatalf("resolveUsage() = %+v, want the zero value", got)
	}
	if fake.lookups != 1 {
		t.Fatalf("lookups = %d, want 1", fake.lookups)
	}
}

func TestResolveUsageForwardsWarnings(t *testing.T) {
	fake := &fakeUsage{
		snap:     usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 62}},
		warnings: []string{"usage API: HTTP 429"},
	}
	var warns warnLog
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, fake.source, time.Second, warns.add)
	if !got.SevenDay.Present {
		t.Fatal("the old value must still be shown after a failed request")
	}
	if msgs := warns.all(); !reflect.DeepEqual(msgs, []string{"usage API: HTTP 429"}) {
		t.Fatalf("warnings = %v, want the one from the lookup", msgs)
	}
}

func TestResolveUsageResetTimeCheck(t *testing.T) {
	future := usageNow.Add(72 * time.Hour).Unix()
	past := usageNow.Add(-10 * time.Second).Unix()
	const mismatch = "usage API: reset time differs from the payload"
	tests := []struct {
		name         string
		payloadReset int64 // 0 = the payload has no seven_day
		apiSevenDay  *usage.Window
		wantShown    bool
	}{
		{name: "same reset time", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future}, wantShown: true},
		{name: "60 seconds later", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future + 60}, wantShown: true},
		{name: "60 seconds earlier", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future - 60}, wantShown: true},
		{name: "61 seconds later", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future + 61}, wantShown: false},
		{name: "61 seconds earlier", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future - 61}, wantShown: false},
		{name: "another week", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future + 3*24*3600}, wantShown: false},
		{name: "payload reset already passed", payloadReset: past, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future}, wantShown: true},
		{name: "API reset already passed", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: past}, wantShown: true},
		{name: "API reset unknown", payloadReset: future, apiSevenDay: &usage.Window{UsedPercentage: 62}, wantShown: true},
		{name: "payload has no seven_day", apiSevenDay: &usage.Window{UsedPercentage: 62, ResetsAt: future + 3600}, wantShown: true},
		{name: "API has no seven_day", payloadReset: future, wantShown: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeUsage{snap: usage.Snapshot{
				SevenDay: tt.apiSevenDay,
				Scoped:   []usage.ScopedLimit{{Label: "fable", Window: usage.Window{UsedPercentage: 16, ResetsAt: future}}},
				Spend:    &usage.Spend{UsedPercentage: 23},
			}}
			var warns warnLog
			got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, tt.payloadReset), noEnv, usageNow, fake.source, time.Second, warns.add)
			msgs := warns.all()
			if tt.wantShown {
				if len(got.Extra) != 2 {
					t.Fatalf("Extra = %+v, want fable and spend", got.Extra)
				}
				if len(msgs) != 0 {
					t.Fatalf("warnings = %v, want none", msgs)
				}
				return
			}
			if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
				t.Fatalf("resolveUsage() = %+v, want the zero value: every API item must go", got)
			}
			if !reflect.DeepEqual(msgs, []string{mismatch}) {
				t.Fatalf("warnings = %v, want [%q]", msgs, mismatch)
			}
		})
	}
}

func TestResolveUsageDeadline(t *testing.T) {
	if usageDeadline < 2*time.Second || usageDeadline > 3*time.Second {
		t.Fatalf("usageDeadline = %v; a request may take 2 s and the status line must not wait much longer", usageDeadline)
	}

	release := make(chan struct{})
	finished := make(chan struct{})
	source := func(warn func(string)) (usageLookup, bool) {
		return func(string, time.Time) usage.Snapshot {
			defer close(finished)
			<-release
			// A late warning from the abandoned lookup must go nowhere.
			warn("usage API: HTTP 500")
			return usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 62}}
		}, true
	}
	var warns warnLog

	start := time.Now()
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, source, 30*time.Millisecond, warns.add)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("resolveUsage took %v with a 30ms deadline", elapsed)
	}
	if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
		t.Fatalf("resolveUsage() = %+v, want the zero value", got)
	}
	if msgs := warns.all(); !reflect.DeepEqual(msgs, []string{"usage API: timeout"}) {
		t.Fatalf("warnings = %v, want only the timeout", msgs)
	}

	close(release)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the abandoned lookup never finished")
	}
	if msgs := warns.all(); !reflect.DeepEqual(msgs, []string{"usage API: timeout"}) {
		t.Fatalf("warnings after the late lookup = %v, want only the timeout", msgs)
	}
}

func TestResolveUsagePanickingLookup(t *testing.T) {
	source := func(func(string)) (usageLookup, bool) {
		return func(string, time.Time) usage.Snapshot {
			panic("secret-looking text that must never be printed")
		}, true
	}
	var warns warnLog
	got := resolveUsage(usageConfig(t, "--usage-api"), usagePayload(t, usageTranscript, 0), noEnv, usageNow, source, time.Second, warns.add)
	if !reflect.DeepEqual(got, renderer.UsageInfo{}) {
		t.Fatalf("resolveUsage() = %+v, want the zero value", got)
	}
	if msgs := warns.all(); !reflect.DeepEqual(msgs, []string{"usage API: internal error"}) {
		t.Fatalf("warnings = %v, want only the internal error", msgs)
	}
}

func TestUsageUserAgent(t *testing.T) {
	tests := []struct {
		version string
		want    string
	}{
		{version: "v1.8.0", want: "claude-code-statusline/v1.8.0"},
		{version: "dev", want: "claude-code-statusline/dev"},
		{version: "v1.7.0-2-g5ecc9b7-dirty", want: "claude-code-statusline/v1.7.0-2-g5ecc9b7-dirty"},
		{version: "", want: "claude-code-statusline/dev"},
		{version: "v1 .0\r\nX-Evil: yes", want: "claude-code-statusline/v1-.0--X-Evil--yes"},
		{version: strings.Repeat("9", 200), want: "claude-code-statusline/" + strings.Repeat("9", 64)},
	}
	for _, tt := range tests {
		t.Run(tt.version, func(t *testing.T) {
			if got := usageUserAgent(tt.version); got != tt.want {
				t.Fatalf("usageUserAgent(%q) = %q, want %q", tt.version, got, tt.want)
			}
		})
	}
}

func TestRunWithUsageAPI(t *testing.T) {
	// The reset time must be in the real future: the renderer reads the
	// real clock for its countdown.
	weekReset := time.Now().Add(72 * time.Hour).Unix()
	payload := fmt.Sprintf(`{"session_id":"%s","transcript_path":%q,"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":200000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"rate_limits":{"seven_day":{"used_percentage":55,"resets_at":%d}},"workspace":{"current_dir":"/tmp/project"}}`,
		sessionTestID, usageTranscript, weekReset)
	fable := []usage.ScopedLimit{{Label: "fable", Window: usage.Window{UsedPercentage: 16, ResetsAt: weekReset}}}

	tests := []struct {
		name       string
		args       []string
		fake       *fakeUsage
		wantOut    []string
		absentOut  []string
		wantErr    string
		wantOpened int
	}{
		{
			name:       "without the flag nothing is looked up",
			args:       []string{"--hide", "session"},
			fake:       &fakeUsage{snap: usage.Snapshot{Scoped: fable}},
			wantOut:    []string{"7d:55%"},
			absentOut:  []string{"fable"},
			wantOpened: 0,
		},
		{
			name:       "with the flag the extra quota follows 7d",
			args:       []string{"--usage-api", "--hide", "session"},
			fake:       &fakeUsage{snap: usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 56, ResetsAt: weekReset}, Scoped: fable}},
			wantOut:    []string{"7d:55%", "fable:16%"},
			absentOut:  []string{"7d:56%", "~"},
			wantOpened: 1,
		},
		{
			name: "a failed request keeps the old value and warns on stderr",
			args: []string{"--usage-api", "--hide", "session"},
			fake: &fakeUsage{
				snap:     usage.Snapshot{Scoped: fable, Stale: true},
				warnings: []string{"usage API: HTTP 429"},
			},
			wantOut:    []string{"7d:55%", "fable:~16%"},
			wantErr:    "statusline warning: usage API: HTTP 429\n",
			wantOpened: 1,
		},
		{
			name:       "spend shows the amounts",
			args:       []string{"--usage-api", "--hide", "session"},
			fake:       &fakeUsage{snap: usage.Snapshot{Spend: &usage.Spend{UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500}}},
			wantOut:    []string{"spend:$112/$500"},
			absentOut:  []string{"23%"},
			wantOpened: 1,
		},
		{
			name:       "another account's numbers are not shown",
			args:       []string{"--usage-api", "--hide", "session"},
			fake:       &fakeUsage{snap: usage.Snapshot{SevenDay: &usage.Window{UsedPercentage: 99, ResetsAt: weekReset + 86400}, Scoped: fable}},
			wantOut:    []string{"7d:55%"},
			absentOut:  []string{"fable", "99%"},
			wantErr:    "statusline warning: usage API: reset time differs from the payload\n",
			wantOpened: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runWith(tt.args, strings.NewReader(payload), &stdout, &stderr, noEnv, "test-version", fakeGit, tt.fake.source)
			if code != 0 {
				t.Fatalf("runWith() exit = %d, want 0", code)
			}
			for _, want := range tt.wantOut {
				if !strings.Contains(stdout.String(), want) {
					t.Fatalf("stdout missing %q: %q", want, stdout.String())
				}
			}
			for _, absent := range tt.absentOut {
				if strings.Contains(stdout.String(), absent) {
					t.Fatalf("stdout should not contain %q: %q", absent, stdout.String())
				}
			}
			if stderr.String() != tt.wantErr {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tt.wantErr)
			}
			if tt.fake.opened != tt.wantOpened {
				t.Fatalf("source opened %d time(s), want %d", tt.fake.opened, tt.wantOpened)
			}
		})
	}
}

// TestRunWithTheRealLookup covers the production wiring down to the state
// file. The credentials file holds no login, so no request can be sent.
func TestRunWithTheRealLookup(t *testing.T) {
	root := t.TempDir()
	// Reading a file below unwritable reports "not found" and creating one
	// fails, for every user.
	var unwritable string
	switch runtime.GOOS {
	case "linux":
		unwritable = "/proc/claude-code-statusline-test"
	case "windows":
		unwritable = filepath.Join(root, "file")
		if err := os.WriteFile(unwritable, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	default:
		t.Skip("the flag has no effect on macOS")
	}
	configDir := filepath.Join(root, "cfg")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, ".credentials.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf(`{"transcript_path":%q,"workspace":{"current_dir":"/tmp/project"}}`,
		filepath.Join(configDir, "projects", "p", "s.jsonl"))
	runWithCache := func(base string) (stderr string) {
		t.Helper()
		t.Setenv("LocalAppData", base)
		t.Setenv("XDG_CACHE_HOME", base)
		var out, errOut bytes.Buffer
		code := runWithGit([]string{"--usage-api", "--hide", "session"}, strings.NewReader(payload), &out, &errOut, noEnv, "v1", fakeGit)
		if code != 0 || out.Len() == 0 {
			t.Fatalf("exit = %d, stdout = %q", code, out.String())
		}
		return errOut.String()
	}

	cache := filepath.Join(root, "cache")
	before := time.Now().Unix()
	if stderr := runWithCache(cache); stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	files, err := filepath.Glob(filepath.Join(cache, "claude-code-statusline", "usage-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("state files = %q, %v; want one", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		NextAttempt int64 `json:"next_attempt_at"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if wait := saved.NextAttempt - before; wait < 300 || wait > 360 {
		t.Fatalf("the next attempt is %d s away, want 5 minutes", wait)
	}

	if stderr := runWithCache(unwritable); stderr != "statusline warning: usage API: cache write failed\n" {
		t.Fatalf("stderr without a writable cache = %q", stderr)
	}
}

// TestRunSilencesTheStandardLogger: net/http reports some events, text from
// the server included, through the standard logger. None of it may be printed.
func TestRunSilencesTheStandardLogger(t *testing.T) {
	var logged bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(old) })

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, strings.NewReader(""), &stdout, &stderr, noEnv, "v1"); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	log.Print("text from the server")
	if logged.Len() != 0 {
		t.Fatalf("the standard logger still prints: %q", logged.String())
	}
}
