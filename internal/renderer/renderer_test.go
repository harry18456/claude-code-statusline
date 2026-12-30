package renderer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claude-code-statusline/internal/model"
)

// helper: parse a JSON string into Payload
func mustParse(t *testing.T, jsonStr string) *model.Payload {
	t.Helper()
	p, err := model.ParsePayload(strings.NewReader(jsonStr))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return p
}

// helper: render with a given mode
func renderWith(p *model.Payload, gitInfo GitInfo, opts Options) (string, string) {
	return Render(p, gitInfo, SessionInfo{}, UsageInfo{}, opts)
}

// ─── Scenario fixtures ───────────────────────────────────────────────────────

const jsonNormal = `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_lines_added":150,"total_lines_removed":30,"total_duration_ms":222000},"workspace":{"current_dir":"/Users/dev/my-project"},"worktree":{"branch":"main"},"rate_limits":{"five_hour":{"used_percentage":15},"seven_day":{"used_percentage":8}}}`

const jsonWarning = `{"model":{"display_name":"Claude Sonnet 4.6"},"context_window":{"used_percentage":75,"context_window_size":200000},"cost":{"total_cost_usd":3.20,"total_lines_added":280,"total_lines_removed":45,"total_duration_ms":725000},"workspace":{"current_dir":"/Users/dev/my-project"},"worktree":{"branch":"feat/auth"},"rate_limits":{"five_hour":{"used_percentage":48}}}`

const jsonDanger = `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":92,"context_window_size":1000000},"cost":{"total_cost_usd":15.30,"total_lines_added":500,"total_lines_removed":120,"total_duration_ms":2712000},"workspace":{"current_dir":"/Users/dev/api-server"},"worktree":{"branch":"main"},"rate_limits":{"five_hour":{"used_percentage":85},"seven_day":{"used_percentage":62}}}`

const jsonStartup = `{"model":{"display_name":"Opus 4.6 (1M context)"},"context_window":{"used_percentage":0,"context_window_size":1000000},"cost":{"total_cost_usd":0,"total_duration_ms":0},"workspace":{"current_dir":"/Users/dev/my-project"}}`

const jsonAgent = `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_lines_added":150,"total_lines_removed":30,"total_duration_ms":222000},"workspace":{"current_dir":"/Users/dev/my-project"},"worktree":{"branch":"main"},"agent":{"name":"code-reviewer"}}`

const jsonWorktree = `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_lines_added":150,"total_lines_removed":30,"total_duration_ms":222000},"workspace":{"current_dir":"/Users/dev/my-project"},"worktree":{"branch":"worktree-my-feature","name":"my-feature","path":"/path/to/worktree"}}`

const jsonAllSections = `{"model":{"display_name":"Claude Opus 4.6"},"effort":{"level":"high"},"thinking":{"enabled":true},"fast_mode":true,"context_window":{"used_percentage":73,"context_window_size":200000,"current_usage":{"input_tokens":1,"output_tokens":374,"cache_creation_input_tokens":1302,"cache_read_input_tokens":144198}},"cost":{"total_cost_usd":0.85,"total_lines_added":150,"total_lines_removed":30,"total_duration_ms":222000},"workspace":{"current_dir":"/Users/dev/my-project"},"worktree":{"branch":"main"},"agent":{"name":"code-reviewer"},"rate_limits":{"five_hour":{"used_percentage":15},"seven_day":{"used_percentage":8}}}`

// ─── Line 1 structure ─────────────────────────────────────────────────────────

func TestRenderLine1ContainsModel(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	if !strings.Contains(line1, "Claude Opus 4.6") {
		t.Errorf("line1 should contain model name, got: %q", stripANSI(line1))
	}
}

func TestRenderLine1ContainsCost(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	if !strings.Contains(line1, "$0.85") {
		t.Errorf("line1 should contain cost, got: %q", stripANSI(line1))
	}
}

func TestRenderLine1ContainsDuration(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	// 222000 ms = 3m42s
	if !strings.Contains(plain, "3m42s") {
		t.Errorf("line1 should contain duration 3m42s, got: %q", plain)
	}
}

func TestRenderLine1ContainsRateLimits(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "5h:15%") {
		t.Errorf("line1 should contain 5h rate, got: %q", plain)
	}
	if !strings.Contains(plain, "7d:8%") {
		t.Errorf("line1 should contain 7d rate, got: %q", plain)
	}
}

// ─── Line 2 structure ─────────────────────────────────────────────────────────

func TestRenderLine2ContainsBranch(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := renderWith(p, GitInfo{Branch: "main", Dirty: false}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "main") {
		t.Errorf("line2 should contain branch, got: %q", plain)
	}
}

func TestRenderLine2ContainsDirname(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "my-project") {
		t.Errorf("line2 should contain dirname, got: %q", plain)
	}
}

func TestRenderLine2LinesAddedRemoved(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "+150") {
		t.Errorf("line2 should contain +150, got: %q", plain)
	}
	if !strings.Contains(plain, "-30") {
		t.Errorf("line2 should contain -30, got: %q", plain)
	}
}

// ─── Zero-value hiding ────────────────────────────────────────────────────────

func TestRenderStartupNoDuration(t *testing.T) {
	p := mustParse(t, jsonStartup)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	// 0 ms → no duration
	if strings.Contains(plain, "0m0s") || strings.Contains(plain, "m") {
		t.Errorf("startup should have no duration, got: %q", plain)
	}
}

func TestRenderStartupNoLines(t *testing.T) {
	p := mustParse(t, jsonStartup)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if strings.Contains(plain, "+0") || strings.Contains(plain, "-0") {
		t.Errorf("startup should have no lines added/removed, got: %q", plain)
	}
}

func TestRenderStartupNoRateLimits(t *testing.T) {
	p := mustParse(t, jsonStartup)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if strings.Contains(plain, "5h:") || strings.Contains(plain, "7d:") {
		t.Errorf("startup should have no rate limits, got: %q", plain)
	}
}

// ─── Duration sub-minute suppression ─────────────────────────────────────────

func TestRenderDurationSubMinuteSuppressed(t *testing.T) {
	// 500 ms total → < 1 second → should be suppressed
	jsonShort := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":10,"context_window_size":1000000},"cost":{"total_cost_usd":0.01,"total_duration_ms":500},"workspace":{"current_dir":"/tmp/x"}}`
	p := mustParse(t, jsonShort)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if strings.Contains(plain, "0m0s") || strings.Contains(plain, "m0s") {
		t.Errorf("sub-second duration should be suppressed, got: %q", plain)
	}
}

// ─── Warning symbol ────────────────────────────────────────────────────────────

func TestRenderWarningSymbolAt90(t *testing.T) {
	p := mustParse(t, jsonDanger)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "⚠") {
		t.Errorf("danger scenario should show ⚠, got: %q", plain)
	}
}

func TestRenderNoWarningSymbolBelow90(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if strings.Contains(plain, "⚠") {
		t.Errorf("normal scenario should NOT show ⚠, got: %q", plain)
	}
}

// ─── ASCII mode ────────────────────────────────────────────────────────────────

func TestRenderASCIIBar(t *testing.T) {
	p := mustParse(t, jsonNormal)
	opts := DefaultOptions()
	opts.ASCIIMode = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	// 42% → 4 filled
	if !strings.Contains(line1, "####------") {
		t.Errorf("ASCII 42%% should be '####------', got: %q", line1)
	}
}

func TestRenderASCIIWarning(t *testing.T) {
	p := mustParse(t, jsonDanger)
	opts := DefaultOptions()
	opts.ASCIIMode = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	if !strings.Contains(line1, "!") {
		t.Errorf("ASCII danger should show !, got: %q", line1)
	}
	if strings.Contains(line1, "⚠") {
		t.Errorf("ASCII mode should NOT use ⚠, got: %q", line1)
	}
}

// ─── Context window label ─────────────────────────────────────────────────────

func TestRenderContextLabel1M(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "1M") {
		t.Errorf("1M context window label missing, got: %q", plain)
	}
}

func TestRenderContextLabelNotSuppressedWhenModelNameContainsContext(t *testing.T) {
	p := mustParse(t, jsonStartup) // "Opus 4.6 (1M context)"
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	// Model name already contains "context", but label SHALL still be shown.
	// Strip the model name substring so the remaining text must still contain "1M".
	withoutModel := strings.Replace(plain, "Opus 4.6 (1M context)", "", 1)
	if !strings.Contains(withoutModel, "1M") {
		t.Errorf("context label must not be suppressed by model name substring; remaining: %q", withoutModel)
	}
}

func TestCtxLabel_1MGrayBelow200k(t *testing.T) {
	got := ctxLabel(1_000_000, false)
	if !strings.Contains(got, "1M") {
		t.Errorf("ctxLabel should emit 1M, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("1M label should be gray when exceeds200k=false, got: %q", got)
	}
}

func TestCtxLabel_1MRedWhenExceeds(t *testing.T) {
	got := ctxLabel(1_000_000, true)
	if !strings.Contains(got, "1M") {
		t.Errorf("ctxLabel should emit 1M, got: %q", got)
	}
	if !strings.Contains(got, ansiRed) {
		t.Errorf("1M label should be red when exceeds200k=true, got: %q", got)
	}
}

// ─── Agent and Worktree indicator ─────────────────────────────────────────────

func TestRenderAgentIndicator(t *testing.T) {
	p := mustParse(t, jsonAgent)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "code-reviewer") {
		t.Errorf("line2 should show agent name, got: %q", plain)
	}
}

func TestRenderWorktreeIndicator(t *testing.T) {
	p := mustParse(t, jsonWorktree)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "worktree:my-feature") {
		t.Errorf("line2 should show worktree, got: %q", plain)
	}
}

func TestRenderWorktreeTakesPriorityOverAgent(t *testing.T) {
	// Payload has both agent and worktree — worktree wins
	jsonBoth := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"worktree":{"branch":"main","name":"my-wt"},"agent":{"name":"some-agent"}}`
	p := mustParse(t, jsonBoth)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "worktree:my-wt") {
		t.Errorf("worktree should take priority, got: %q", plain)
	}
	if strings.Contains(plain, "some-agent") {
		t.Errorf("agent should NOT show when worktree present, got: %q", plain)
	}
}

// ─── Dirty marker ─────────────────────────────────────────────────────────────

func TestRenderDirtyMarker(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := renderWith(p, GitInfo{Branch: "main", Dirty: true}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "main*") {
		t.Errorf("dirty branch should show *, got: %q", plain)
	}
}

// ─── Rate limit coloring ──────────────────────────────────────────────────────

func TestRenderRateLimitAbove80IsRed(t *testing.T) {
	p := mustParse(t, jsonDanger) // 5h: 85%
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	// Check that the 5h rate appears with red ANSI code before it
	// Red ANSI = \033[31m
	if !strings.Contains(line1, "\033[31m") {
		t.Errorf("rate limit >= 80%% should be in red, line1: %q", line1)
	}
}

func TestFormatRateClampsPathologicalUsedPercentages(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	opts := DefaultOptions()
	opts.ASCIIMode = true

	tests := []struct {
		name string
		used float64
		want string
	}{
		{name: "negative", used: -25, want: "5h:0%"},
		{name: "above one hundred", used: 150, want: "5h:100%"},
		{name: "huge", used: 1e308, want: "5h:100%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rl := model.RateLimit{UsedPercentage: tt.used, Present: true}
			got := stripANSI(formatRateWith("5h", rl, rateStyle{}, now, opts))
			if got != tt.want {
				t.Fatalf("formatRateWith() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "-") {
				t.Fatalf("formatRateWith() should not render a negative percentage: %q", got)
			}
		})
	}
}

// ─── Cost color thresholds ────────────────────────────────────────────────────

func TestFormatExecutionModeEffortLevels(t *testing.T) {
	tests := []struct {
		level string
		color string
	}{
		{level: "low", color: ansiGray},
		{level: "medium", color: ansiCyan},
		{level: "high", color: ansiYellow},
		{level: "xhigh", color: ansiRed},
		{level: "max", color: ansiBoldRed},
	}

	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			p := executionModePayload(tt.level, false, false)
			got := formatExecutionMode(p, DefaultOptions())
			if stripANSI(got) != "⚙ "+tt.level {
				t.Fatalf("formatExecutionMode() = %q, want ⚙ %s", stripANSI(got), tt.level)
			}
			if !strings.Contains(got, tt.color) {
				t.Fatalf("formatExecutionMode() color mismatch: got %q, want color %q", got, tt.color)
			}
		})
	}
}

func TestFormatExecutionModeOnSuffixes(t *testing.T) {
	tests := []struct {
		name     string
		thinking bool
		fast     bool
		want     string
	}{
		{name: "thinking only", thinking: true, fast: false, want: "⚙ max T"},
		{name: "fast only", thinking: false, fast: true, want: "⚙ max F"},
		{name: "thinking and fast", thinking: true, fast: true, want: "⚙ max TF"},
		{name: "all off", thinking: false, fast: false, want: "⚙ max"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := executionModePayload("max", tt.thinking, tt.fast)
			got := formatExecutionMode(p, DefaultOptions())
			if stripANSI(got) != tt.want {
				t.Fatalf("formatExecutionMode() = %q, want %q", stripANSI(got), tt.want)
			}
			if tt.thinking || tt.fast {
				suffix := strings.TrimPrefix(tt.want, "⚙ max ")
				if !strings.Contains(got, ansiGray+suffix) {
					t.Fatalf("on suffix should be gray: got %q, want suffix %q in gray", got, suffix)
				}
			}
		})
	}
}

func TestFormatExecutionModeUnavailable(t *testing.T) {
	tests := []struct {
		name string
		p    *model.Payload
	}{
		{name: "nil payload", p: nil},
		{name: "absent effort", p: &model.Payload{}},
		{name: "empty effort", p: &model.Payload{Effort: &model.Effort{}}},
		{name: "unknown effort", p: &model.Payload{Effort: &model.Effort{Level: "ultra"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatExecutionMode(tt.p, DefaultOptions()); got != "" {
				t.Fatalf("formatExecutionMode() should suppress unavailable effort, got %q", got)
			}
		})
	}
}

func TestFormatExecutionModeASCII(t *testing.T) {
	opts := DefaultOptions()
	opts.ASCIIMode = true
	p := executionModePayload("max", true, true)
	got := formatExecutionMode(p, opts)
	if got != "effort:max think fast" {
		t.Fatalf("ASCII execution mode = %q, want effort:max think fast", got)
	}
	if strings.Contains(got, "\033[") {
		t.Fatalf("ASCII execution mode should contain no ANSI escape, got %q", got)
	}
	if containsNonASCII(got) {
		t.Fatalf("ASCII execution mode should contain no Unicode glyph, got %q", got)
	}
}

func TestFormatExecutionModeNerdFont(t *testing.T) {
	opts := DefaultOptions()
	opts.NerdFont = true
	p := executionModePayload("high", true, true)
	got := formatExecutionMode(p, opts)
	if stripANSI(got) != "⚙ high TF" {
		t.Fatalf("NerdFont execution mode = %q, want ⚙ high TF", stripANSI(got))
	}
	if !strings.Contains(got, ansiYellow) {
		t.Fatalf("high effort should be yellow, got %q", got)
	}
}

func TestRenderExecutionModeModelAdjacent(t *testing.T) {
	jsonWithMode := `{"model":{"display_name":"Claude Opus 4.6"},"effort":{"level":"max"},"thinking":{"enabled":true},"fast_mode":false,"context_window":{"used_percentage":73,"context_window_size":200000,"current_usage":{"input_tokens":1,"output_tokens":374,"cache_creation_input_tokens":1302,"cache_read_input_tokens":144198}},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":15},"seven_day":{"used_percentage":8}}}`
	p := mustParse(t, jsonWithMode)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "Claude Opus 4.6 ⚙ max T") {
		t.Fatalf("execution mode should sit directly after model, got %q", plain)
	}
	if !strings.Contains(plain, "⚙ max T") || !strings.Contains(plain, "$0.85") || !strings.Contains(plain, "5h:15%") {
		t.Fatalf("execution mode should preserve existing line 1 segments, got %q", plain)
	}
}

func TestRenderExecutionModeASCIIModelAdjacent(t *testing.T) {
	jsonWithMode := `{"model":{"display_name":"Claude Opus 4.6"},"effort":{"level":"high"},"thinking":{"enabled":true},"fast_mode":true,"context_window":{"used_percentage":73,"context_window_size":200000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"}}`
	p := mustParse(t, jsonWithMode)
	opts := DefaultOptions()
	opts.ASCIIMode = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	plain := stripANSI(line1)
	if !strings.Contains(plain, "Claude Opus 4.6 effort:high think fast |") {
		t.Fatalf("ASCII execution mode should sit directly after model, got %q", plain)
	}
	if containsNonASCII(plain) {
		t.Fatalf("ASCII line should contain no execution-mode Unicode glyph, got %q", plain)
	}
}

func TestRenderExecutionModeUnavailable(t *testing.T) {
	jsonWithoutMode := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":73,"context_window_size":200000},"cost":{"total_cost_usd":0.85,"total_duration_ms":0},"workspace":{"current_dir":"/tmp/x"}}`
	p := mustParse(t, jsonWithoutMode)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if strings.Contains(plain, "⚙") || strings.Contains(plain, "effort:") {
		t.Fatalf("unavailable execution mode should be omitted, got %q", plain)
	}
}

func TestFormatCacheHitCalculatesRoundedRate(t *testing.T) {
	usage := &model.CurrentUsage{
		InputTokens:              1,
		OutputTokens:             374,
		CacheCreationInputTokens: 1302,
		CacheReadInputTokens:     144198,
	}
	got := formatCacheHit(usage, DefaultOptions())
	if stripANSI(got) != "⚡99%" {
		t.Fatalf("formatCacheHit() = %q, want ⚡99%% after ANSI stripping", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Fatalf("99%% cache hit should be gray, got %q", got)
	}
}

func TestFormatCacheHitIgnoresOutputTokens(t *testing.T) {
	usage := &model.CurrentUsage{
		InputTokens:              10,
		OutputTokens:             900,
		CacheCreationInputTokens: 10,
		CacheReadInputTokens:     80,
	}
	got := stripANSI(formatCacheHit(usage, DefaultOptions()))
	if got != "⚡80%" {
		t.Fatalf("formatCacheHit() = %q, want ⚡80%%", got)
	}
}

func TestFormatCacheHitUnavailable(t *testing.T) {
	if got := formatCacheHit(nil, DefaultOptions()); got != "" {
		t.Fatalf("nil current usage should suppress cache hit, got %q", got)
	}
}

func TestFormatCacheHitZeroDenominator(t *testing.T) {
	usage := &model.CurrentUsage{}
	if got := formatCacheHit(usage, DefaultOptions()); got != "" {
		t.Fatalf("zero denominator should suppress cache hit, got %q", got)
	}
}

func TestFormatCacheHitASCII(t *testing.T) {
	opts := DefaultOptions()
	opts.ASCIIMode = true
	usage := &model.CurrentUsage{
		InputTokens:              1,
		OutputTokens:             374,
		CacheCreationInputTokens: 1302,
		CacheReadInputTokens:     144198,
	}
	got := formatCacheHit(usage, opts)
	if got != "cache:99%" {
		t.Fatalf("ASCII cache hit = %q, want cache:99%%", got)
	}
	if strings.Contains(got, "\033[") {
		t.Fatalf("ASCII cache hit should contain no ANSI escape, got %q", got)
	}
	if strings.Contains(got, "⚡") {
		t.Fatalf("ASCII cache hit should contain no Unicode glyph, got %q", got)
	}
}

func TestFormatCacheHitNerdFontUsesLightning(t *testing.T) {
	opts := DefaultOptions()
	opts.NerdFont = true
	usage := &model.CurrentUsage{
		InputTokens:              1,
		CacheCreationInputTokens: 1302,
		CacheReadInputTokens:     144198,
	}
	got := stripANSI(formatCacheHit(usage, opts))
	if got != "⚡99%" {
		t.Fatalf("NerdFont cache hit = %q, want ⚡99%%", got)
	}
}

func TestFormatCacheHitColorThresholds(t *testing.T) {
	tests := []struct {
		name string
		read int64
		want string
	}{
		{name: "high is gray", read: 80, want: ansiGray},
		{name: "medium is yellow", read: 50, want: ansiYellow},
		{name: "low is red", read: 49, want: ansiRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usage := &model.CurrentUsage{
				InputTokens:          100 - tt.read,
				CacheReadInputTokens: tt.read,
			}
			got := formatCacheHit(usage, DefaultOptions())
			if !strings.Contains(got, tt.want) {
				t.Fatalf("formatCacheHit() color mismatch: got %q, want color %q", got, tt.want)
			}
		})
	}
}

func TestRenderCacheHitCostSameSegment(t *testing.T) {
	jsonWithCache := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":73,"context_window_size":200000,"current_usage":{"input_tokens":1,"output_tokens":374,"cache_creation_input_tokens":1302,"cache_read_input_tokens":144198}},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":15},"seven_day":{"used_percentage":8}}}`
	p := mustParse(t, jsonWithCache)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "$0.85 ⚡99%") {
		t.Fatalf("cache hit should sit in the same cost segment with one space, got %q", plain)
	}
}

func TestRenderCacheHitUnavailableLeavesCostSegmentClean(t *testing.T) {
	jsonWithoutCache := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":73,"context_window_size":200000,"current_usage":null},"cost":{"total_cost_usd":0.85,"total_duration_ms":0},"workspace":{"current_dir":"/tmp/x"}}`
	p := mustParse(t, jsonWithoutCache)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.HasSuffix(plain, "$0.85") {
		t.Fatalf("unavailable cache should leave cost segment without trailing cache space, got %q", plain)
	}
}

func TestRenderCacheHitASCIIInCostSegment(t *testing.T) {
	jsonWithCache := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":73,"context_window_size":200000,"current_usage":{"input_tokens":1,"output_tokens":374,"cache_creation_input_tokens":1302,"cache_read_input_tokens":144198}},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"}}`
	p := mustParse(t, jsonWithCache)
	opts := DefaultOptions()
	opts.ASCIIMode = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	plain := stripANSI(line1)
	if !strings.Contains(plain, "$0.85 cache:99%") {
		t.Fatalf("ASCII cache hit should sit in cost segment, got %q", plain)
	}
	if strings.Contains(plain, "⚡") {
		t.Fatalf("ASCII rendered line should not use cache glyph, got %q", plain)
	}
}

func TestRenderCostZeroIsGray(t *testing.T) {
	p := mustParse(t, jsonStartup)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "$0.00") {
		t.Errorf("zero cost should still show, got: %q", plain)
	}
}

func TestRenderCostAbove10IsRed(t *testing.T) {
	p := mustParse(t, jsonDanger) // cost = 15.30
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "$15.30") {
		t.Errorf("cost not shown, got: %q", plain)
	}
}

// ─── Progress bar width ───────────────────────────────────────────────────────

func TestRenderBarWidth10(t *testing.T) {
	p := mustParse(t, jsonNormal)
	opts := DefaultOptions()
	opts.ASCIIMode = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	// Count # and - characters in the bar
	barStart := strings.Index(line1, "#")
	if barStart == -1 {
		barStart = strings.Index(line1, "-")
	}
	if barStart == -1 {
		t.Fatal("no bar found in ASCII line1")
	}
	// The bar should be exactly "####------" (10 chars)
	bar := ""
	for _, ch := range line1[barStart:] {
		if ch == '#' || ch == '-' {
			bar += string(ch)
		} else {
			break
		}
	}
	if len(bar) != 10 {
		t.Errorf("bar width should be 10, got %d: %q", len(bar), bar)
	}
}

// ─── Nerd Font mode ────────────────────────────────────────────────────────────

func TestRenderNerdFontBranchSymbol(t *testing.T) {
	p := mustParse(t, jsonNormal)
	opts := DefaultOptions()
	opts.NerdFont = true
	_, line2 := renderWith(p, GitInfo{Branch: "main"}, opts)
	// Nerd Font branch symbol: " " (nf-dev-git_branch U+E0A0)
	if !strings.Contains(line2, " ") {
		t.Errorf("nerd font mode should use  branch symbol, got: %q", line2)
	}
}

// ─── Powerline separators ─────────────────────────────────────────────────────

func TestRenderPowerlineSeparator(t *testing.T) {
	p := mustParse(t, jsonNormal)
	opts := DefaultOptions()
	opts.NerdFont = true
	opts.Powerline = true
	line1, _ := renderWith(p, GitInfo{}, opts)
	// Powerline separator U+E0B0
	const powerlineSep = "\ue0b0"
	if !strings.Contains(line1, powerlineSep) {
		t.Errorf("powerline mode should use \ue0b0 separator, got: %q", line1)
	}
}

func TestRenderNoPowerlineByDefault(t *testing.T) {
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	const powerlineSep = "\ue0b0"
	if strings.Contains(line1, powerlineSep) {
		t.Errorf("default mode should NOT use powerline separator")
	}
	if !strings.Contains(line1, "│") {
		t.Errorf("default mode should use │ separator, got: %q", line1)
	}
}

// ─── 200k label ───────────────────────────────────────────────────────────────

func TestRenderContextLabel200k(t *testing.T) {
	p := mustParse(t, jsonWarning) // context_window_size: 200000
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "200k") {
		t.Errorf("200k label missing, got: %q", plain)
	}
}

// ─── Directory display (line 2) ──────────────────────────────────────────────

func TestDirectoryDisplay_CurrentEqualsProject(t *testing.T) {
	dir := filepath.Join(string(filepath.Separator)+"Users", "dev", "my-project")
	got := directoryDisplay(dir, dir)
	if got != "my-project" {
		t.Errorf("current==project: got %q, want %q", got, "my-project")
	}
}

func TestDirectoryDisplay_CurrentIsDescendant(t *testing.T) {
	project := filepath.Join(string(filepath.Separator)+"Users", "dev", "my-project")
	current := filepath.Join(project, "internal", "renderer")
	got := directoryDisplay(current, project)
	want := "my-project/internal/renderer"
	if got != want {
		t.Errorf("descendant: got %q, want %q", got, want)
	}
}

func TestDirectoryDisplay_ProjectEmpty(t *testing.T) {
	current := filepath.Join(string(filepath.Separator)+"Users", "dev", "my-project")
	got := directoryDisplay(current, "")
	if got != "my-project" {
		t.Errorf("empty project: got %q, want %q", got, "my-project")
	}
}

func TestDirectoryDisplay_CurrentEmpty(t *testing.T) {
	got := directoryDisplay("", "")
	if got != "." {
		t.Errorf("empty current: got %q, want %q", got, ".")
	}
}

func TestDirectoryDisplay_CurrentIsDot(t *testing.T) {
	got := directoryDisplay(".", "")
	if got != "." {
		t.Errorf("current=.: got %q, want %q", got, ".")
	}
}

func TestDirectoryDisplay_CurrentNotDescendant(t *testing.T) {
	// current is outside project — fallback to base of current
	project := filepath.Join(string(filepath.Separator)+"Users", "dev", "project-a")
	current := filepath.Join(string(filepath.Separator)+"Users", "dev", "project-b")
	got := directoryDisplay(current, project)
	if got != "project-b" {
		t.Errorf("non-descendant fallback: got %q, want %q", got, "project-b")
	}
}

// ─── resolveProjectRoot via directoryDisplay: git-root fallback ──────────────

func TestDirectoryDisplay_GitRootFromSubfolder(t *testing.T) {
	// tmpDir/proj/.git/ (dir) + tmpDir/proj/sub/
	tmp := t.TempDir()
	proj := filepath.Join(tmp, "proj")
	sub := filepath.Join(proj, "sub")
	if err := os.MkdirAll(filepath.Join(proj, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// payload's project_dir == current (Claude Code subfolder-start behavior)
	got := directoryDisplay(sub, sub)
	want := "proj/sub"
	if got != want {
		t.Errorf("git-root walk: got %q, want %q", got, want)
	}
}

func TestDirectoryDisplay_GitRootAsFile(t *testing.T) {
	// .git as a regular file (worktree / submodule-style structure)
	tmp := t.TempDir()
	proj := filepath.Join(tmp, "wt")
	sub := filepath.Join(proj, "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := directoryDisplay(sub, sub)
	want := "wt/src"
	if got != want {
		t.Errorf(".git-as-file: got %q, want %q", got, want)
	}
}

func TestDirectoryDisplay_SubmoduleFirstGitWins(t *testing.T) {
	// parent/.git (dir) + parent/sub/.git (file) + parent/sub/src/
	// Expected: submodule (sub) wins; display is "sub/src", not "parent/sub/src"
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "parent")
	sub := filepath.Join(parent, "sub")
	src := filepath.Join(sub, "src")
	if err := os.MkdirAll(filepath.Join(parent, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, ".git"), []byte("gitdir: ../.git/modules/sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := directoryDisplay(src, src)
	want := "sub/src"
	if got != want {
		t.Errorf("submodule first-git-wins: got %q, want %q", got, want)
	}
}

func TestDirectoryDisplay_NoGitFallbackToBase(t *testing.T) {
	// Pure non-git directory tree → walk finds nothing → base name fallback
	tmp := t.TempDir()
	folder := filepath.Join(tmp, "standalone", "deep", "folder")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	got := directoryDisplay(folder, folder)
	// May match base name OR (if a stray .git exists in ancestors of tmp) a
	// "<root>/standalone/deep/folder" path. In the latter case, skip.
	if got == "folder" {
		return // expected path
	}
	if strings.HasSuffix(got, "/standalone/deep/folder") {
		t.Skipf("ancestor of t.TempDir()=%q contains a .git entry; skipping (got=%q)", tmp, got)
	}
	t.Errorf("no-git fallback: got %q, want %q", got, "folder")
}

func TestDirectoryDisplay_PayloadAncestorBeatsGitWalk(t *testing.T) {
	// Payload project_dir is a strict ancestor → use it, do NOT walk for .git.
	// Setup: tmp/outer/inner/.git + tmp/outer/inner/src; payload=tmp/outer.
	// Without the "payload wins" rule, walk would pick "inner" and show "inner/src".
	// With the rule, result is "outer/inner/src".
	tmp := t.TempDir()
	outer := filepath.Join(tmp, "outer")
	inner := filepath.Join(outer, "inner")
	src := filepath.Join(inner, "src")
	if err := os.MkdirAll(filepath.Join(inner, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	got := directoryDisplay(src, outer)
	want := "outer/inner/src"
	if got != want {
		t.Errorf("payload-ancestor-wins: got %q, want %q", got, want)
	}
}

func TestRenderLine2UsesProjectRelative(t *testing.T) {
	// Use platform-appropriate paths via filepath.Join; JSON-escape backslashes.
	project := filepath.Join(string(filepath.Separator)+"Users", "dev", "my-project")
	current := filepath.Join(project, "internal", "renderer")
	projectJSON := strings.ReplaceAll(project, `\`, `\\`)
	currentJSON := strings.ReplaceAll(current, `\`, `\\`)
	jsonSubdir := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"` + currentJSON + `","project_dir":"` + projectJSON + `"}}`
	p := mustParse(t, jsonSubdir)
	_, line2 := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line2)
	if !strings.Contains(plain, "my-project/internal/renderer") {
		t.Errorf("line2 should show project-relative path, got: %q", plain)
	}
}

// ─── 1M label color based on exceeds_200k_tokens ─────────────────────────────

func TestRenderContextLabel1M_NotExceeding_IsGray(t *testing.T) {
	// jsonNormal: 1M context, no exceeds_200k_tokens field → gray
	p := mustParse(t, jsonNormal)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	if !strings.Contains(line1, ansiGray+"1M") {
		t.Errorf("1M without exceeds_200k_tokens should be gray, got: %q", line1)
	}
	if strings.Contains(line1, ansiRed+"1M") {
		t.Errorf("1M without exceeds_200k_tokens should NOT be red, got: %q", line1)
	}
}

func TestRenderContextLabel1M_Exceeding_IsRed(t *testing.T) {
	jsonExceed := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"exceeds_200k_tokens":true}`
	p := mustParse(t, jsonExceed)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	if !strings.Contains(line1, ansiRed+"1M") {
		t.Errorf("1M with exceeds_200k_tokens=true should be red, got: %q", line1)
	}
}

func TestRenderContextLabel200k_ExceedsFlagIgnored(t *testing.T) {
	// 200k label stays gray even if exceeds_200k_tokens is true
	jsonExceed200k := `{"model":{"display_name":"Claude Sonnet 4.6"},"context_window":{"used_percentage":75,"context_window_size":200000},"cost":{"total_cost_usd":3.20,"total_duration_ms":725000},"workspace":{"current_dir":"/tmp/x"},"exceeds_200k_tokens":true}`
	p := mustParse(t, jsonExceed200k)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	if !strings.Contains(line1, ansiGray+"200k") {
		t.Errorf("200k should remain gray regardless of exceeds flag, got: %q", line1)
	}
	if strings.Contains(line1, ansiRed+"200k") {
		t.Errorf("200k should NOT be red, got: %q", line1)
	}
}

// ─── Seven-day pace arrow unit tests ─────────────────────────────────────────

// computePaceArrow uses a 604800-second (7-day) window. Tests anchor "now"
// so the calculation is deterministic regardless of real clock.

// Daily-granularity expected_pct = ceil(elapsed/86400) * (100/7), capped at 7 days.
// Step boundaries align with resets_at clock time (window start = resets_at - 604800).

func TestComputePaceArrow_Day1At1Second(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// elapsed = 1s → ceil(1/86400) = 1 → expected ≈ 14.2857; used=0 → dev ≈ -14.29 → ▼14%
	resetsAt := now.Unix() + 604800 - 1
	rl := model.RateLimit{UsedPercentage: 0, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼14%") {
		t.Errorf("day-1 at 1 second with used=0 should contain ▼14%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("day-1 under-pace should use ansiGray, got: %q", got)
	}
}

func TestComputePaceArrow_Day1Under6Percent(t *testing.T) {
	// User-reported case: elapsed = 7 hours (25200s), used = 6 → elapsed_days=1
	// → expected ≈ 14.29 → dev ≈ -8.29 → ▼8%
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Unix() + 604800 - 25200
	rl := model.RateLimit{UsedPercentage: 6, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼8%") {
		t.Errorf("day-1 under 6%% should contain ▼8%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("day-1 under-pace should use ansiGray, got: %q", got)
	}
	if strings.Contains(got, "≈") {
		t.Errorf("day-1 under 6%% should NOT show ≈ (must show ▼), got: %q", got)
	}
}

func TestComputePaceArrow_DayBoundaryStepUp(t *testing.T) {
	// At elapsed=86400 (exactly day-1 boundary): ceil(86400/86400)=1 → expected ≈ 14.29
	// At elapsed=86401 (just past boundary):    ceil(86401/86400)=2 → expected ≈ 28.57
	// So a fixed used should jump category as elapsed crosses 86400.
	now := time.Unix(1_000_000_000, 0)

	// Exactly at boundary: used=14 → dev ≈ -0.29 → magnitude floor → ▼1%
	resetsAtExact := now.Unix() + 604800 - 86400
	rlExact := model.RateLimit{UsedPercentage: 14, ResetsAt: resetsAtExact, Present: true}
	gotExact := computePaceArrow(rlExact, now, DefaultOptions())
	if !strings.Contains(gotExact, "▼1%") {
		t.Errorf("at boundary elapsed=86400 with used=14 should contain ▼1%% (magnitude floor), got: %q", gotExact)
	}

	// Just past boundary: used=14 → dev ≈ -14.57 → ▼15%
	resetsAtPast := now.Unix() + 604800 - 86401
	rlPast := model.RateLimit{UsedPercentage: 14, ResetsAt: resetsAtPast, Present: true}
	gotPast := computePaceArrow(rlPast, now, DefaultOptions())
	if !strings.Contains(gotPast, "▼15%") {
		t.Errorf("just past boundary elapsed=86401 with used=14 should contain ▼15%%, got: %q", gotPast)
	}
}

func TestComputePaceArrow_AtWindowStart(t *testing.T) {
	// elapsed = 0 (the instant of reset): ceil(0/86400) = 0 → expected = 0
	// used = 0 → deviation = 0 → ≈ (within tolerance)
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Unix() + 604800
	rl := model.RateLimit{UsedPercentage: 0, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "≈") {
		t.Errorf("at window start (elapsed=0) with used=0 should contain ≈, got: %q", got)
	}
	if strings.ContainsAny(got, "▲▼") {
		t.Errorf("at window start should NOT contain arrow, got: %q", got)
	}
}

func TestComputePaceArrow_ElapsedDaysCappedAtSeven(t *testing.T) {
	// Simulate elapsed > 604800 via remaining = 1 (so elapsed = 604799 inside the
	// guard, but we want to exercise the cap logic). Test the cap by setting
	// elapsed exactly at the upper boundary: remaining = 1 → elapsed = 604799
	// → ceil(604799/86400) = 7 → expected = 100. used = 100 → dev = 0 → ≈.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Unix() + 1
	rl := model.RateLimit{UsedPercentage: 100, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "≈") {
		t.Errorf("elapsed_days capped at 7 with used=100 should yield ≈, got: %q", got)
	}
	// Also check used=0 at the cap → expected=100 → dev=-100 → ▼100%
	rlUnder := model.RateLimit{UsedPercentage: 0, ResetsAt: resetsAt, Present: true}
	gotUnder := computePaceArrow(rlUnder, now, DefaultOptions())
	if !strings.Contains(gotUnder, "▼100%") {
		t.Errorf("elapsed_days capped at 7 with used=0 should yield ▼100%%, got: %q", gotUnder)
	}
}

func TestComputePaceArrow_OverPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// elapsed = 172800s → ceil(172800/86400)=2 → elapsed_days=2 → expected ≈ 28.5714
	// used=55 → deviation ≈ +26.43 → magnitude 26 → ▲26%
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 55, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▲26%") {
		t.Errorf("over-pace should contain ▲26%%, got: %q", got)
	}
	if !strings.Contains(got, ansiRed) {
		t.Errorf("over-pace should use ansiRed, got: %q", got)
	}
}

func TestComputePaceArrow_UnderPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// elapsed_days=2 → expected ≈ 28.5714; used=20 → deviation ≈ -8.57 → magnitude 9 → ▼9%
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 20, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼9%") {
		t.Errorf("under-pace should contain ▼9%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("under-pace should use ansiGray, got: %q", got)
	}
}

func TestComputePaceArrow_ExactMatch(t *testing.T) {
	// Zero-tolerance regime: ≈ only on exact deviation == 0.
	// elapsed_days=2 → expected = 2 * (100/7); set used to the same float so dev = 0.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	const expected = 2 * (100.0 / 7.0) // ≈ 28.5714
	rl := model.RateLimit{UsedPercentage: expected, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "≈") {
		t.Errorf("exact match (dev=0) should contain ≈, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("exact match should use ansiGray, got: %q", got)
	}
	if strings.ContainsAny(got, "▲▼") {
		t.Errorf("exact match should NOT contain an arrow, got: %q", got)
	}
}

func TestComputePaceArrow_FivePercentBoundary(t *testing.T) {
	// Under zero tolerance, dev = +5 / -5 are no longer "within tolerance":
	// dev=-5 → ▼5%, dev=0 → ≈, dev=+5 → ▲5%. Verify each branch separately.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	const expected = 2 * (100.0 / 7.0) // ≈ 28.5714

	rlNeg := model.RateLimit{UsedPercentage: expected - 5, ResetsAt: resetsAt, Present: true}
	gotNeg := computePaceArrow(rlNeg, now, DefaultOptions())
	if !strings.Contains(gotNeg, "▼5%") {
		t.Errorf("dev=-5 should render ▼5%%, got: %q", gotNeg)
	}

	rlZero := model.RateLimit{UsedPercentage: expected, ResetsAt: resetsAt, Present: true}
	gotZero := computePaceArrow(rlZero, now, DefaultOptions())
	if !strings.Contains(gotZero, "≈") {
		t.Errorf("dev=0 should render ≈, got: %q", gotZero)
	}

	rlPos := model.RateLimit{UsedPercentage: expected + 5, ResetsAt: resetsAt, Present: true}
	gotPos := computePaceArrow(rlPos, now, DefaultOptions())
	if !strings.Contains(gotPos, "▲5%") {
		t.Errorf("dev=+5 should render ▲5%%, got: %q", gotPos)
	}
}

func TestComputePaceArrow_WithinOldToleranceNowOverPace(t *testing.T) {
	// Zero-tolerance regime: dev in (0, 5] now produces ▲<N>% (was ≈).
	// elapsed_days=2 → expected ≈ 28.5714; used=30 → dev ≈ +1.43 → magnitude 1 → ▲1%.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 30, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▲1%") {
		t.Errorf("dev≈+1.43 under zero tolerance should contain ▲1%%, got: %q", got)
	}
	if strings.Contains(got, "≈") {
		t.Errorf("dev≈+1.43 under zero tolerance should NOT contain ≈, got: %q", got)
	}
}

func TestComputePaceArrow_WithinOldToleranceNowUnderPace(t *testing.T) {
	// Zero-tolerance regime: dev in [-5, 0) now produces ▼<N>% (was ≈).
	// elapsed_days=2 → expected ≈ 28.5714; used=27 → dev ≈ -1.57 → magnitude 2 → ▼2% gray.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 27, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼2%") {
		t.Errorf("dev≈-1.57 under zero tolerance should contain ▼2%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("under-pace should use ansiGray, got: %q", got)
	}
	if strings.Contains(got, "≈") {
		t.Errorf("dev≈-1.57 under zero tolerance should NOT contain ≈, got: %q", got)
	}
}

func TestComputePaceArrow_MagnitudeFloorAtOne(t *testing.T) {
	// |deviation| < 0.5 but non-zero → magnitude floors to 1, not 0.
	// elapsed_days=2 → expected ≈ 28.5714; used=29 → dev ≈ +0.43 (|dev| < 0.5).
	// Without the floor, round(0.43) = 0 → would render "▲0%". With floor: ▲1%.
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 29, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▲1%") {
		t.Errorf("magnitude floor: dev≈+0.43 should render ▲1%%, got: %q", got)
	}
	if strings.Contains(got, "▲0%") || strings.Contains(got, "▼0%") {
		t.Errorf("magnitude must never render as 0%%, got: %q", got)
	}
}

func TestComputePaceArrowClampsPathologicalMagnitude(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	opts := DefaultOptions()
	opts.ASCIIMode = true

	tests := []struct {
		name     string
		used     float64
		resetsAt int64
		want     string
	}{
		{
			name:     "negative",
			used:     -25,
			resetsAt: now.Unix() + 1,
			want:     "v100%",
		},
		{
			name:     "above one hundred",
			used:     150,
			resetsAt: now.Unix() + sevenDayWindowSeconds,
			want:     "^100%",
		},
		{
			name:     "huge",
			used:     1e308,
			resetsAt: now.Unix() + sevenDayWindowSeconds,
			want:     "^100%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rl := model.RateLimit{UsedPercentage: tt.used, ResetsAt: tt.resetsAt, Present: true}
			got := computePaceArrow(rl, now, opts)
			if got != tt.want {
				t.Fatalf("computePaceArrow() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "-") {
				t.Fatalf("computePaceArrow() should not render a negative magnitude: %q", got)
			}
		})
	}
}

func TestComputePaceArrow_NearResetOverPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// remaining = 86400s = 1 day; elapsed = 518400 → ceil(518400/86400)=6 → elapsed_days=6
	// → expected = 6 * (100/7) ≈ 85.7143
	// used = 95 → deviation ≈ +9.29 → magnitude 9 → ▲9%
	resetsAt := now.Unix() + 86400
	rl := model.RateLimit{UsedPercentage: 95, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▲9%") {
		t.Errorf("near-reset over-pace should contain ▲9%%, got: %q", got)
	}
	if !strings.Contains(got, ansiRed) {
		t.Errorf("near-reset over-pace should use ansiRed, got: %q", got)
	}
}

func TestComputePaceArrow_NearResetUnderPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// remaining = 4500s (1h 15m) < 60480s; elapsed = 600300 → ceil(600300/86400)=7
	// → elapsed_days=7 → expected = 100
	// used = 12 → deviation = -88 → magnitude 88 → ▼88%
	resetsAt := now.Unix() + 4500
	rl := model.RateLimit{UsedPercentage: 12, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼88%") {
		t.Errorf("near-reset under-pace should contain ▼88%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("near-reset under-pace should use ansiGray, got: %q", got)
	}
}

func TestComputePaceArrow_NearResetWithinTolerance(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	// remaining = 60000s < 60480s; elapsed = 544800 → ceil(544800/86400)=7
	// → elapsed_days=7 → expected = 100
	// used = 98 → deviation = -2 → magnitude 2 → ▼2% (zero tolerance, was ≈)
	resetsAt := now.Unix() + 60000
	rl := model.RateLimit{UsedPercentage: 98, ResetsAt: resetsAt, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if !strings.Contains(got, "▼2%") {
		t.Errorf("near-reset under-pace dev=-2 should contain ▼2%%, got: %q", got)
	}
	if !strings.Contains(got, ansiGray) {
		t.Errorf("near-reset under-pace should use ansiGray, got: %q", got)
	}
	if strings.Contains(got, "≈") {
		t.Errorf("near-reset under-pace dev=-2 should NOT contain ≈ (zero tolerance), got: %q", got)
	}
}

func TestComputePaceArrow_ResetsAtAbsent(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	rl := model.RateLimit{UsedPercentage: 80, ResetsAt: 0, Present: true}
	got := computePaceArrow(rl, now, DefaultOptions())
	if got != "" {
		t.Errorf("resets_at=0 should suppress arrow, got: %q", got)
	}
}

func TestComputePaceArrow_ASCIIOverPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 55, ResetsAt: resetsAt, Present: true}
	opts := DefaultOptions()
	opts.ASCIIMode = true
	got := computePaceArrow(rl, now, opts)
	if got != "^26%" {
		t.Errorf("ASCII over-pace should be '^26%%' with no color, got: %q", got)
	}
}

func TestComputePaceArrow_ASCIIUnderPace(t *testing.T) {
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 20, ResetsAt: resetsAt, Present: true}
	opts := DefaultOptions()
	opts.ASCIIMode = true
	got := computePaceArrow(rl, now, opts)
	if got != "v9%" {
		t.Errorf("ASCII under-pace should be 'v9%%' with no color, got: %q", got)
	}
}

func TestComputePaceArrow_ASCIIWithinOldToleranceNowOverPace(t *testing.T) {
	// Zero-tolerance regime: dev≈+1.43 in ASCII mode now produces ^1% (was ~).
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	rl := model.RateLimit{UsedPercentage: 30, ResetsAt: resetsAt, Present: true}
	opts := DefaultOptions()
	opts.ASCIIMode = true
	got := computePaceArrow(rl, now, opts)
	if got != "^1%" {
		t.Errorf("ASCII over-pace dev≈+1.43 should be '^1%%' with no color, got: %q", got)
	}
}

func TestComputePaceArrow_ASCIIExactMatch(t *testing.T) {
	// ASCII exact-match: dev=0 → "~" (no color, no magnitude).
	now := time.Unix(1_000_000_000, 0)
	resetsAt := now.Add(5 * 24 * time.Hour).Unix()
	const expected = 2 * (100.0 / 7.0)
	rl := model.RateLimit{UsedPercentage: expected, ResetsAt: resetsAt, Present: true}
	opts := DefaultOptions()
	opts.ASCIIMode = true
	got := computePaceArrow(rl, now, opts)
	if got != "~" {
		t.Errorf("ASCII exact match should be '~' with no color, got: %q", got)
	}
}

func TestRenderSevenDayOverPaceArrow(t *testing.T) {
	// Integration: 7d over-pace should show "▲<N>%" between % and countdown.
	// Use real-clock-based resetsAt at 4.5 days (mid day-3) to be robust against
	// sub-second clock drift between test and renderer (avoids day-boundary flake).
	// elapsed ≈ 2.5 days (216000s) → ceil(216000/86400)=3 → expected ≈ 42.86;
	// used=55 → deviation ≈ +12.14 → magnitude 12 → ▲12%.
	resetsAt := time.Now().Add(4*24*time.Hour + 12*time.Hour).Unix()
	jsonPace := fmt.Sprintf(`{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"seven_day":{"used_percentage":55,"resets_at":%d}}}`, resetsAt)
	p := mustParse(t, jsonPace)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "7d:55% ▲12%") {
		t.Errorf("7d over-pace should render '7d:55%% ▲12%%', got: %q", plain)
	}
}

func TestRenderSevenDayMagnitudeFloorRendersArrow(t *testing.T) {
	// Integration: with zero tolerance + magnitude floor, even tiny non-zero deviation
	// must render an arrow with magnitude ≥ 1.
	// Mid day-3 setup (4.5 days remaining): elapsed_days=3 → expected ≈ 42.86;
	// used=43 → deviation ≈ +0.14 → magnitude floor → ▲1%.
	resetsAt := time.Now().Add(4*24*time.Hour + 12*time.Hour).Unix()
	jsonPace := fmt.Sprintf(`{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"seven_day":{"used_percentage":43,"resets_at":%d}}}`, resetsAt)
	p := mustParse(t, jsonPace)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if !strings.Contains(plain, "7d:43% ▲1%") {
		t.Errorf("7d magnitude floor should render '7d:43%% ▲1%%', got: %q", plain)
	}
	if strings.Contains(plain, "≈") {
		t.Errorf("non-zero deviation should NOT contain ≈ under zero tolerance, got: %q", plain)
	}
}

func TestRenderFiveHourNeverShowsArrow(t *testing.T) {
	// Even with over-pace-like usage, 5h never shows an arrow.
	resetsAt := time.Now().Add(2 * time.Hour).Unix()
	jsonPace := fmt.Sprintf(`{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":90,"resets_at":%d}}}`, resetsAt)
	p := mustParse(t, jsonPace)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	if strings.Contains(plain, "▲") || strings.Contains(plain, "▼") {
		t.Errorf("5h should never have arrow, got: %q", plain)
	}
}

// ─── formatCountdown unit tests ───────────────────────────────────────────────

func TestFormatCountdown_AboveOneDay(t *testing.T) {
	// 50 hours from now → (2d 2h)
	resetsAt := time.Now().Add(50 * time.Hour).Unix()
	result := formatCountdown(resetsAt)
	if !strings.Contains(result, "d") {
		t.Errorf(">=24h should show days, got: %q", result)
	}
	if !strings.Contains(result, "h") {
		t.Errorf(">=24h should show hours, got: %q", result)
	}
	if !strings.HasPrefix(result, "(") || !strings.HasSuffix(result, ")") {
		t.Errorf("result should be wrapped in parens, got: %q", result)
	}
}

func TestFormatCountdown_AboveOneHour(t *testing.T) {
	// 90 minutes from now → should show (Xh Ym)
	resetsAt := time.Now().Add(90 * time.Minute).Unix()
	result := formatCountdown(resetsAt)
	if !strings.Contains(result, "h") || !strings.Contains(result, "m") {
		t.Errorf(">=60 min should show (Xh Ym), got: %q", result)
	}
	if !strings.HasPrefix(result, "(") || !strings.HasSuffix(result, ")") {
		t.Errorf("result should be wrapped in parens, got: %q", result)
	}
}

func TestFormatCountdown_BelowOneHour(t *testing.T) {
	// 30 minutes from now → should show (Ym), no hours
	resetsAt := time.Now().Add(30 * time.Minute).Unix()
	result := formatCountdown(resetsAt)
	if strings.Contains(result, "h") {
		t.Errorf("<60 min should NOT show hours, got: %q", result)
	}
	if !strings.Contains(result, "m") {
		t.Errorf("<60 min should show minutes, got: %q", result)
	}
	if !strings.HasPrefix(result, "(") || !strings.HasSuffix(result, ")") {
		t.Errorf("result should be wrapped in parens, got: %q", result)
	}
}

func TestFormatCountdown_Expired(t *testing.T) {
	// In the past → should show (now)
	resetsAt := time.Now().Add(-5 * time.Minute).Unix()
	result := formatCountdown(resetsAt)
	if result != "(now)" {
		t.Errorf("expired should show (now), got: %q", result)
	}
}

// ─── Rate limit countdown integration ─────────────────────────────────────────

func TestRenderRateLimitCountdownShownAbove80(t *testing.T) {
	// rate limit >= 80% and resets_at present → countdown appears in line1
	futureTs := time.Now().Add(90 * time.Minute).Unix()
	jsonWith := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":85,"resets_at":` + itoa(futureTs) + `}}}`
	p := mustParse(t, jsonWith)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	// Countdown should appear: either "h" or "m" in parentheses after percentage
	if !strings.Contains(plain, "(") || !strings.Contains(plain, ")") {
		t.Errorf("line1 should contain countdown in parens when rate >= 80%%, got: %q", plain)
	}
}

func TestRenderRateLimitCountdownShownBelow80(t *testing.T) {
	// rate limit < 80% but resets_at present → countdown always shown
	futureTs := time.Now().Add(90 * time.Minute).Unix()
	jsonWith := `{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":42,"context_window_size":1000000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":50,"resets_at":` + itoa(futureTs) + `}}}`
	p := mustParse(t, jsonWith)
	line1, _ := renderWith(p, GitInfo{}, DefaultOptions())
	plain := stripANSI(line1)
	// Countdown should appear regardless of pct
	if !strings.Contains(plain, "(") || !strings.Contains(plain, ")") {
		t.Errorf("line1 should contain countdown even when rate < 80%%, got: %q", plain)
	}
}

func TestRenderHideSections(t *testing.T) {
	tests := []struct {
		name       string
		key        SectionKey
		line       string
		mustHide   []string
		mustRemain []string
	}{
		{name: "model", key: SectionModel, line: "line1", mustHide: []string{"Claude Opus 4.6"}, mustRemain: []string{"effort:high think fast"}},
		{name: "effort", key: SectionEffort, line: "line1", mustHide: []string{"effort:high"}, mustRemain: []string{"Claude Opus 4.6"}},
		{name: "bar", key: SectionBar, line: "line1", mustHide: []string{"#######---", "73%"}, mustRemain: []string{"200k"}},
		{name: "size", key: SectionSize, line: "line1", mustHide: []string{"200k"}, mustRemain: []string{"73%"}},
		{name: "cost", key: SectionCost, line: "line1", mustHide: []string{"$0.85"}, mustRemain: []string{"cache:99%"}},
		{name: "cache", key: SectionCache, line: "line1", mustHide: []string{"cache:99%"}, mustRemain: []string{"$0.85"}},
		{name: "duration", key: SectionDuration, line: "line1", mustHide: []string{"3m42s"}, mustRemain: []string{"5h:15%"}},
		{name: "rate", key: SectionRate, line: "line1", mustHide: []string{"5h:15%", "7d:8%"}, mustRemain: []string{"3m42s"}},
		{name: "branch", key: SectionBranch, line: "line2", mustHide: []string{"main"}, mustRemain: []string{"my-project"}},
		{name: "lines", key: SectionLines, line: "line2", mustHide: []string{"+150", "-30"}, mustRemain: []string{"my-project"}},
		{name: "dir", key: SectionDir, line: "line2", mustHide: []string{"my-project"}, mustRemain: []string{"main"}},
		{name: "agent", key: SectionAgent, line: "line2", mustHide: []string{"code-reviewer"}, mustRemain: []string{"my-project"}},
	}

	p := mustParse(t, jsonAllSections)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line1, line2 := renderWith(p, GitInfo{Branch: "main", Dirty: true}, hiddenASCIIOptions(tt.key))
			got := stripANSI(line1)
			if tt.line == "line2" {
				got = stripANSI(line2)
			}
			for _, hidden := range tt.mustHide {
				if strings.Contains(got, hidden) {
					t.Fatalf("%s should hide %q, got %q", tt.key, hidden, got)
				}
			}
			for _, visible := range tt.mustRemain {
				if !strings.Contains(got, visible) {
					t.Fatalf("%s should keep %q, got %q", tt.key, visible, got)
				}
			}
			assertNoOrphanSeparators(t, line1)
			assertNoOrphanSeparators(t, line2)
		})
	}
}

func TestRenderHideSectionsDefaultShowsAll(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, line2 := renderWith(p, GitInfo{Branch: "main", Dirty: true}, hiddenASCIIOptions())
	plain1 := stripANSI(line1)
	plain2 := stripANSI(line2)
	for _, want := range []string{"Claude Opus 4.6", "effort:high think fast", "#######---", "73%", "200k", "$0.85", "cache:99%", "3m42s", "5h:15%", "7d:8%"} {
		if !strings.Contains(plain1, want) {
			t.Fatalf("line1 missing %q: %q", want, plain1)
		}
	}
	for _, want := range []string{"main*", "+150", "-30", "my-project", "code-reviewer"} {
		if !strings.Contains(plain2, want) {
			t.Fatalf("line2 missing %q: %q", want, plain2)
		}
	}
}

func TestRenderHideSectionsNoOrphanSeparators(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	opts := hiddenASCIIOptions(SectionModel, SectionEffort, SectionBar, SectionSize, SectionCost, SectionCache)
	line1, line2 := renderWith(p, GitInfo{Branch: "main"}, opts)
	plain1 := stripANSI(line1)
	if !strings.Contains(plain1, "3m42s | 5h:15% 7d:8%") {
		t.Fatalf("remaining line1 sections should have one separator, got %q", plain1)
	}
	assertNoOrphanSeparators(t, line1)
	assertNoOrphanSeparators(t, line2)
}

func TestRenderHideSectionsAllLineSections(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, line2 := renderWith(p, GitInfo{Branch: "main"}, hiddenASCIIOptions(
		SectionModel,
		SectionEffort,
		SectionBar,
		SectionSize,
		SectionCost,
		SectionCache,
		SectionDuration,
		SectionRate,
		SectionBranch,
		SectionLines,
		SectionDir,
		SectionAgent,
	))
	if line1 != "" {
		t.Fatalf("all hidden line1 sections should render empty line1, got %q", line1)
	}
	if line2 != "" {
		t.Fatalf("all hidden line2 sections should render empty line2, got %q", line2)
	}
}

func TestRenderHideCostCache(t *testing.T) {
	tests := []struct {
		name      string
		keys      []SectionKey
		wantCost  bool
		wantCache bool
	}{
		{name: "both visible", wantCost: true, wantCache: true},
		{name: "cost hidden only", keys: []SectionKey{SectionCost}, wantCache: true},
		{name: "cache hidden only", keys: []SectionKey{SectionCache}, wantCost: true},
		{name: "both hidden", keys: []SectionKey{SectionCost, SectionCache}},
	}

	p := mustParse(t, jsonAllSections)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line1, _ := renderWith(p, GitInfo{}, hiddenASCIIOptions(tt.keys...))
			plain := stripANSI(line1)
			if strings.Contains(plain, "$0.85") != tt.wantCost {
				t.Fatalf("cost visibility mismatch in %q: %q", tt.name, plain)
			}
			if strings.Contains(plain, "cache:99%") != tt.wantCache {
				t.Fatalf("cache visibility mismatch in %q: %q", tt.name, plain)
			}
			assertNoOrphanSeparators(t, line1)
		})
	}
}

func TestRenderHideEffort(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, _ := renderWith(p, GitInfo{}, hiddenASCIIOptions(SectionEffort))
	plain := stripANSI(line1)
	if strings.Contains(plain, "effort:") || strings.Contains(plain, "think") || strings.Contains(plain, "fast") {
		t.Fatalf("hidden effort should suppress execution mode, got %q", plain)
	}
	if !strings.Contains(plain, "Claude Opus 4.6") {
		t.Fatalf("hiding effort should keep model, got %q", plain)
	}
}

func TestRenderHideRate(t *testing.T) {
	futureTs := time.Now().Add(4*24*time.Hour + 12*time.Hour).Unix()
	jsonWithRate := fmt.Sprintf(`{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":73,"context_window_size":200000},"cost":{"total_cost_usd":0.85,"total_duration_ms":222000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":85,"resets_at":%d},"seven_day":{"used_percentage":55,"resets_at":%d}}}`, time.Now().Add(90*time.Minute).Unix(), futureTs)
	p := mustParse(t, jsonWithRate)
	line1, _ := renderWith(p, GitInfo{}, hiddenASCIIOptions(SectionRate))
	plain := stripANSI(line1)
	for _, hidden := range []string{"5h:", "7d:", "^", "v", "~", "("} {
		if strings.Contains(plain, hidden) {
			t.Fatalf("hidden rate should suppress %q, got %q", hidden, plain)
		}
	}
	if !strings.Contains(plain, "3m42s") {
		t.Fatalf("hiding rate should keep duration, got %q", plain)
	}
}

func itoa(n int64) string {
	return fmt.Sprintf("%d", n)
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func hiddenASCIIOptions(keys ...SectionKey) Options {
	opts := DefaultOptions()
	opts.ASCIIMode = true
	if len(keys) == 0 {
		return opts
	}
	opts.HiddenSections = make(map[SectionKey]bool, len(keys))
	for _, key := range keys {
		opts.HiddenSections[key] = true
	}
	return opts
}

func assertNoOrphanSeparators(t *testing.T, line string) {
	t.Helper()
	plain := stripANSI(line)
	if strings.HasPrefix(plain, " | ") {
		t.Fatalf("line has leading separator: %q", plain)
	}
	if strings.HasSuffix(plain, " | ") {
		t.Fatalf("line has trailing separator: %q", plain)
	}
	if strings.Contains(plain, " |  | ") {
		t.Fatalf("line has duplicate separators: %q", plain)
	}
}

func executionModePayload(level string, thinking, fast bool) *model.Payload {
	return &model.Payload{
		Effort: &model.Effort{Level: level},
		Thinking: &model.Thinking{Enabled: model.OptionalBool{
			Value:   thinking,
			Present: true,
		}},
		FastMode: model.OptionalBool{
			Value:   fast,
			Present: true,
		},
	}
}

func containsNonASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

// stripANSI removes ANSI escape sequences for plain-text comparison.
func stripANSI(s string) string {
	var result strings.Builder
	i := 0
	for i < len(s) {
		if s[i] == '\033' && i+1 < len(s) && s[i+1] == '[' {
			// Skip until 'm'
			i += 2
			for i < len(s) && s[i] != 'm' {
				i++
			}
			i++ // skip 'm'
			continue
		}
		result.WriteByte(s[i])
		i++
	}
	return result.String()
}

// TestMain allows reading env vars for integration-style checks.
func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

// ─── Session peer name ────────────────────────────────────────────────────────

const testPeerName = "demo-project-07"

func TestRenderSessionPeerNameDefaultMode(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, DefaultOptions())
	want := " │ \033[90m⇄ " + testPeerName + "\033[0m"
	if !strings.HasSuffix(line2, want) {
		t.Fatalf("line2 should end with %q, got %q", want, line2)
	}
}

func TestRenderSessionPeerNameNerdFontMode(t *testing.T) {
	opts := DefaultOptions()
	opts.NerdFont = true
	opts.Powerline = true
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, opts)
	powerlineArrow := string(rune(0xe0b0))
	want := " " + powerlineArrow + " \033[90m⇄ " + testPeerName + "\033[0m"
	if !strings.HasSuffix(line2, want) {
		t.Fatalf("line2 should end with %q, got %q", want, line2)
	}
}

func TestRenderSessionPeerNameASCIIMode(t *testing.T) {
	opts := DefaultOptions()
	opts.ASCIIMode = true
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, opts)
	if !strings.HasSuffix(line2, " | peer:"+testPeerName) {
		t.Fatalf("line2 should end with %q, got %q", " | peer:"+testPeerName, line2)
	}
	last := line2[strings.LastIndex(line2, " | ")+len(" | "):]
	if strings.Contains(last, "\033") || containsNonASCII(last) {
		t.Fatalf("ASCII session section should have no ANSI or Unicode, got %q", last)
	}
	assertNoOrphanSeparators(t, line2)
}

func TestRenderSessionPeerNameKeepsNameText(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: "session id 顯示查詢"}, UsageInfo{}, DefaultOptions())
	if !strings.HasSuffix(stripANSI(line2), " │ ⇄ session id 顯示查詢") {
		t.Fatalf("line2 should end with the peer name as-is, got %q", stripANSI(line2))
	}
}

func TestRenderSessionPeerNameAfterAgentAndWorktree(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{name: "agent", json: jsonAgent, want: "⚙ code-reviewer │ ⇄ " + testPeerName},
		{name: "worktree", json: jsonWorktree, want: "⚙ worktree:my-feature │ ⇄ " + testPeerName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := mustParse(t, tt.json)
			_, line2 := Render(p, GitInfo{}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, DefaultOptions())
			plain := stripANSI(line2)
			if !strings.HasSuffix(plain, tt.want) {
				t.Fatalf("line2 should end with %q, got %q", tt.want, plain)
			}
		})
	}
}

func TestRenderLine2FullOrderWithSession(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	_, line2 := Render(p, GitInfo{Branch: "main", Dirty: true}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, hiddenASCIIOptions())
	want := ">main* | +150/-30 | my-project | ⚙ code-reviewer | peer:" + testPeerName
	if got := stripANSI(line2); got != want {
		t.Fatalf("line2 = %q, want %q", got, want)
	}
}

func TestRenderSessionPeerNameEmptyLeavesLine2Unchanged(t *testing.T) {
	asciiOpts := DefaultOptions()
	asciiOpts.ASCIIMode = true
	tests := []struct {
		name string
		opts Options
		want string
	}{
		{name: "default", opts: DefaultOptions(), want: "⎇ main │ +150/-30 │ my-project │ ⚙ code-reviewer"},
		{name: "ascii", opts: asciiOpts, want: ">main | +150/-30 | my-project | ⚙ code-reviewer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := mustParse(t, jsonAgent)
			_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{}, UsageInfo{}, tt.opts)
			if got := stripANSI(line2); got != tt.want {
				t.Fatalf("line2 = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderHideSession(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, line2 := Render(p, GitInfo{Branch: "main", Dirty: true}, SessionInfo{PeerName: testPeerName}, UsageInfo{}, hiddenASCIIOptions(SectionSession))
	plain := stripANSI(line2)
	if strings.Contains(plain, testPeerName) || strings.Contains(plain, "peer:") {
		t.Fatalf("--hide session should omit the peer name, got %q", plain)
	}
	for _, want := range []string{"main*", "+150", "my-project", "code-reviewer"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("--hide session should keep %q, got %q", want, plain)
		}
	}
	assertNoOrphanSeparators(t, line1)
	assertNoOrphanSeparators(t, line2)
}

func TestRenderHideLine1KeepsSession(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{},
		hiddenASCIIOptions(SectionModel, SectionEffort, SectionBar, SectionSize, SectionCost, SectionCache, SectionDuration, SectionRate))
	if line1 != "" {
		t.Fatalf("all hidden line1 sections should render empty line1, got %q", line1)
	}
	if !strings.HasSuffix(line2, " | peer:"+testPeerName) {
		t.Fatalf("hiding line1 sections should keep the session section, got %q", stripANSI(line2))
	}
}

func TestRenderSessionOnlyVisibleLine2Section(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{},
		hiddenASCIIOptions(SectionBranch, SectionLines, SectionDir, SectionAgent))
	if line2 != "peer:"+testPeerName {
		t.Fatalf("line2 = %q, want %q", line2, "peer:"+testPeerName)
	}
}

func TestRenderHideAllLine2SectionsIncludingSession(t *testing.T) {
	p := mustParse(t, jsonAllSections)
	line1, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName}, UsageInfo{},
		hiddenASCIIOptions(SectionBranch, SectionLines, SectionDir, SectionAgent, SectionSession))
	if line2 != "" {
		t.Fatalf("all hidden line2 sections should render empty line2, got %q", line2)
	}
	plain1 := stripANSI(line1)
	for _, want := range []string{"Claude Opus 4.6", "effort:high think fast", "$0.85", "5h:15%"} {
		if !strings.Contains(plain1, want) {
			t.Fatalf("hiding line2 sections should leave line1 intact; missing %q in %q", want, plain1)
		}
	}
}

func TestSectionKeyForNameSession(t *testing.T) {
	key, ok := SectionKeyForName("session")
	if !ok || key != SectionSession {
		t.Fatalf("SectionKeyForName(session) = (%q, %v), want (%q, true)", key, ok, SectionSession)
	}
}

func TestOptionsHidden(t *testing.T) {
	opts := hiddenASCIIOptions(SectionSession)
	if !opts.Hidden(SectionSession) {
		t.Fatal("Hidden(session) should be true when session is hidden")
	}
	if opts.Hidden(SectionDir) {
		t.Fatal("Hidden(dir) should be false when only session is hidden")
	}
	if DefaultOptions().Hidden(SectionSession) {
		t.Fatal("default options should hide nothing")
	}
}

// ─── Remote Control bridge address ────────────────────────────────────────────

const testBridgeID = "session_01EXAMPLEb2kQ7mZp4Lx9VdR"

func TestRenderBridgeDefaultMode(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName, BridgeSessionID: testBridgeID}, UsageInfo{}, DefaultOptions())
	want := " │ \033[90m⇄ " + testPeerName + " · bridge:" + testBridgeID + "\033[0m"
	if !strings.HasSuffix(line2, want) {
		t.Fatalf("line2 should end with %q, got %q", want, line2)
	}
}

func TestRenderBridgeNerdFontMode(t *testing.T) {
	opts := DefaultOptions()
	opts.NerdFont = true
	opts.Powerline = true
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName, BridgeSessionID: testBridgeID}, UsageInfo{}, opts)
	want := " " + string(rune(0xe0b0)) + " \033[90m⇄ " + testPeerName + " · bridge:" + testBridgeID + "\033[0m"
	if !strings.HasSuffix(line2, want) {
		t.Fatalf("line2 should end with %q, got %q", want, line2)
	}
}

func TestRenderBridgeASCIIMode(t *testing.T) {
	opts := DefaultOptions()
	opts.ASCIIMode = true
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName, BridgeSessionID: testBridgeID}, UsageInfo{}, opts)
	want := " | peer:" + testPeerName + " bridge:" + testBridgeID
	if !strings.HasSuffix(line2, want) {
		t.Fatalf("line2 should end with %q, got %q", want, line2)
	}
	last := line2[strings.LastIndex(line2, " | ")+len(" | "):]
	if strings.Contains(last, "\033") || containsNonASCII(last) {
		t.Fatalf("ASCII session section should have no ANSI or Unicode, got %q", last)
	}
}

func TestRenderBridgeHiddenByHideBridge(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName, BridgeSessionID: testBridgeID}, UsageInfo{}, hiddenASCIIOptions(SectionBridge))
	if !strings.HasSuffix(line2, " | peer:"+testPeerName) {
		t.Fatalf("--hide bridge should keep the name-only section, got %q", line2)
	}
	if strings.Contains(line2, "bridge:") {
		t.Fatalf("--hide bridge should omit the bridge address, got %q", line2)
	}
}

func TestRenderBridgeHiddenByHideSession(t *testing.T) {
	p := mustParse(t, jsonNormal)
	_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{PeerName: testPeerName, BridgeSessionID: testBridgeID}, UsageInfo{}, hiddenASCIIOptions(SectionSession))
	if strings.Contains(line2, "peer:") || strings.Contains(line2, "bridge:") {
		t.Fatalf("--hide session should omit the whole section, got %q", line2)
	}
	assertNoOrphanSeparators(t, line2)
}

func TestRenderBridgeWithoutPeerName(t *testing.T) {
	asciiOpts := DefaultOptions()
	asciiOpts.ASCIIMode = true
	for name, opts := range map[string]Options{"default": DefaultOptions(), "ascii": asciiOpts} {
		t.Run(name, func(t *testing.T) {
			p := mustParse(t, jsonNormal)
			_, without := Render(p, GitInfo{Branch: "main"}, SessionInfo{}, UsageInfo{}, opts)
			_, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{BridgeSessionID: testBridgeID}, UsageInfo{}, opts)
			if line2 != without {
				t.Fatalf("a bridge id without a peer name changed line2:\n got  %q\n want %q", line2, without)
			}
			for _, absent := range []string{"⇄", "peer:", "bridge:"} {
				if strings.Contains(line2, absent) {
					t.Fatalf("line2 should not contain %q, got %q", absent, line2)
				}
			}
		})
	}
}

func TestSectionKeyForNameBridge(t *testing.T) {
	key, ok := SectionKeyForName("bridge")
	if !ok || key != SectionBridge {
		t.Fatalf("SectionKeyForName(bridge) = (%q, %v), want (%q, true)", key, ok, SectionBridge)
	}
}

// ─── Usage from outside the payload ───────────────────────────────────────────

// fourAndHalfDays is a seven_day reset distance in the middle of a pace day,
// with a 30 s margin so the countdown minute cannot roll over during a test.
const fourAndHalfDays = 4*24*time.Hour + 12*time.Hour + 30*time.Second

// Golden full strings recorded before Render accepted a UsageInfo.
func TestRenderZeroUsageInfoKeepsOutput(t *testing.T) {
	withResets := fmt.Sprintf(`{"model":{"display_name":"Claude Opus 4.6"},"context_window":{"used_percentage":92,"context_window_size":1000000},"cost":{"total_cost_usd":15.30,"total_duration_ms":2712000},"workspace":{"current_dir":"/tmp/x"},"rate_limits":{"five_hour":{"used_percentage":85,"resets_at":%d},"seven_day":{"used_percentage":55,"resets_at":%d}}}`,
		time.Now().Add(90*time.Minute+30*time.Second).Unix(), time.Now().Add(fourAndHalfDays).Unix())
	tests := []struct {
		name  string
		json  string
		opts  Options
		line1 string
		line2 string
	}{
		{
			name: "all sections default", json: jsonAllSections, opts: DefaultOptions(),
			line1: "\033[35m◆\033[0m \033[36mClaude Opus 4.6\033[0m \033[33m⚙ high\033[0m \033[90mTF\033[0m │ \033[33m███████░░░\033[0m \033[33m73%\033[0m \033[90m200k\033[0m │ \033[33m$0.85\033[0m \033[90m⚡99%\033[0m │ \033[90m3m42s\033[0m │ \033[90m5h:15%\033[0m \033[90m7d:8%\033[0m",
			line2: "\033[90m⎇ main*\033[0m │ \033[32m+150\033[0m/\033[31m-30\033[0m │ \033[34mmy-project\033[0m │ \033[33m⚙ code-reviewer\033[0m",
		},
		{
			name: "all sections ascii", json: jsonAllSections, opts: hiddenASCIIOptions(),
			line1: "\033[35m<>\033[0m \033[36mClaude Opus 4.6\033[0m effort:high think fast | #######--- \033[33m73%\033[0m \033[90m200k\033[0m | \033[33m$0.85\033[0m cache:99% | \033[90m3m42s\033[0m | \033[90m5h:15%\033[0m \033[90m7d:8%\033[0m",
			line2: "\033[90m>main*\033[0m | \033[32m+150\033[0m/\033[31m-30\033[0m | \033[34mmy-project\033[0m | \033[33m⚙ code-reviewer\033[0m",
		},
		{
			name: "countdowns and pace default", json: withResets, opts: DefaultOptions(),
			line1: "\033[35m◆\033[0m \033[36mClaude Opus 4.6\033[0m │ \033[31m█████████░\033[0m \033[31m92%\033[0m\033[31m ⚠\033[0m \033[90m1M\033[0m │ \033[31m$15.30\033[0m │ \033[90m45m12s\033[0m │ \033[31m5h:85%\033[0m (1h 30m) \033[90m7d:55%\033[0m \033[31m▲12%\033[0m (4d 12h)",
			line2: "\033[90m⎇ main*\033[0m │ \033[34mx\033[0m",
		},
		{
			name: "countdowns and pace ascii", json: withResets, opts: hiddenASCIIOptions(),
			line1: "\033[35m<>\033[0m \033[36mClaude Opus 4.6\033[0m | #########- \033[31m92%\033[0m\033[31m!\033[0m \033[90m1M\033[0m | \033[31m$15.30\033[0m | \033[90m45m12s\033[0m | \033[31m5h:85%\033[0m (1h 30m) \033[90m7d:55%\033[0m ^12% (4d 12h)",
			line2: "\033[90m>main*\033[0m | \033[34mx\033[0m",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line1, line2 := renderWith(mustParse(t, tt.json), GitInfo{Branch: "main", Dirty: true}, tt.opts)
			if line1 != tt.line1 {
				t.Errorf("line1:\n got  %q\n want %q", line1, tt.line1)
			}
			if line2 != tt.line2 {
				t.Errorf("line2:\n got  %q\n want %q", line2, tt.line2)
			}
		})
	}
}

// ratePayload returns a payload with the given rate limits and nothing else.
func ratePayload(fiveHour, sevenDay model.RateLimit) *model.Payload {
	return &model.Payload{RateLimits: model.RateLimits{FiveHour: fiveHour, SevenDay: sevenDay}}
}

func rateLimit(pct float64, resetsAt int64) model.RateLimit {
	return model.RateLimit{UsedPercentage: pct, ResetsAt: resetsAt, Present: true}
}

// renderRate returns the raw rate section: line 1 with every other section hidden.
func renderRate(p *model.Payload, usage UsageInfo, ascii bool) string {
	opts := hiddenASCIIOptions(SectionModel, SectionEffort, SectionBar, SectionSize, SectionCost, SectionCache, SectionDuration)
	opts.ASCIIMode = ascii
	line1, _ := Render(p, GitInfo{}, SessionInfo{}, usage, opts)
	return line1
}

func TestRenderUsageFallbackForPayloadRateLimits(t *testing.T) {
	absent := model.RateLimit{}
	past := time.Now().Add(-time.Hour).Unix()
	in90m := time.Now().Add(90*time.Minute + 30*time.Second).Unix()
	weekly := time.Now().Add(fourAndHalfDays).Unix()
	tests := []struct {
		name    string
		payload *model.Payload
		usage   UsageInfo
		want    string
	}{
		{
			name:    "payload wins for both",
			payload: ratePayload(rateLimit(15, 0), rateLimit(8, 0)),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(44, 0)},
			want:    "5h:15% 7d:8%",
		},
		{
			name:    "payload zero percent wins",
			payload: ratePayload(rateLimit(0, 0), rateLimit(0, 0)),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(44, 0)},
			want:    "5h:0% 7d:0%",
		},
		{
			name:    "expired payload wins",
			payload: ratePayload(rateLimit(15, past), rateLimit(8, past)),
			usage:   UsageInfo{FiveHour: rateLimit(33, in90m), SevenDay: rateLimit(44, weekly)},
			want:    "5h:15% (now) 7d:8% (now)",
		},
		{
			name:    "usage fills both, arrow on 7d only",
			payload: ratePayload(absent, absent),
			usage:   UsageInfo{FiveHour: rateLimit(90, in90m), SevenDay: rateLimit(55, weekly)},
			want:    "5h:90% (1h 30m) 7d:55% ▲12% (4d 12h)",
		},
		{
			name:    "usage fills 5h only",
			payload: ratePayload(absent, rateLimit(8, 0)),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(44, 0)},
			want:    "5h:33% 7d:8%",
		},
		{
			name:    "usage fills 7d only",
			payload: ratePayload(rateLimit(15, 0), absent),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(44, 0)},
			want:    "5h:15% 7d:44%",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripANSI(renderRate(tt.payload, tt.usage, false)); got != tt.want {
				t.Fatalf("rate section = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderUsageExtraOrder(t *testing.T) {
	usage := UsageInfo{Extra: []UsageLimit{
		{Label: "opus", UsedPercentage: 30},
		{Label: "fable", UsedPercentage: 16},
		{Label: "spend", UsedPercentage: 23},
	}}
	tests := []struct {
		name    string
		payload *model.Payload
		want    string
	}{
		{name: "after 5h and 7d", payload: ratePayload(rateLimit(15, 0), rateLimit(8, 0)), want: "5h:15% 7d:8% opus:30% fable:16% spend:23%"},
		{name: "no 5h and no 7d", payload: ratePayload(model.RateLimit{}, model.RateLimit{}), want: "opus:30% fable:16% spend:23%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripANSI(renderRate(tt.payload, usage, true)); got != tt.want {
				t.Fatalf("rate section = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderUsageExtraCountdown(t *testing.T) {
	const day = int64(24 * 60 * 60)
	weekly := time.Now().Add(fourAndHalfDays).Unix()
	absent := model.RateLimit{}
	tests := []struct {
		name          string
		payload7d     model.RateLimit
		usage7d       model.RateLimit
		extraResetsAt int64
		want          string // the extra item, which is always last
	}{
		{name: "equal to payload 7d", payload7d: rateLimit(8, weekly), extraResetsAt: weekly, want: " fable:16%"},
		{name: "60 s later", payload7d: rateLimit(8, weekly), extraResetsAt: weekly + 60, want: " fable:16%"},
		{name: "60 s earlier", payload7d: rateLimit(8, weekly), extraResetsAt: weekly - 60, want: " fable:16%"},
		{name: "61 s later", payload7d: rateLimit(8, weekly), extraResetsAt: weekly + 61, want: " fable:16% (4d 12h)"},
		{name: "61 s earlier", payload7d: rateLimit(8, weekly), extraResetsAt: weekly - 61, want: " fable:16% (4d 11h)"},
		{name: "equal to usage 7d", usage7d: rateLimit(8, weekly), extraResetsAt: weekly, want: " fable:16%"},
		{name: "differs from usage 7d", usage7d: rateLimit(8, weekly), extraResetsAt: weekly - day, want: " fable:16% (3d 12h)"},
		{name: "compares with the displayed 7d, not the unused one", payload7d: rateLimit(8, weekly), usage7d: rateLimit(8, weekly-day), extraResetsAt: weekly - day, want: " fable:16% (3d 12h)"},
		{name: "7d without a reset time", payload7d: rateLimit(8, 0), extraResetsAt: weekly, want: " fable:16% (4d 12h)"},
		{name: "no 7d", extraResetsAt: weekly, want: "fable:16% (4d 12h)"},
		{name: "no reset time, no 7d", extraResetsAt: 0, want: "fable:16%"},
		{name: "no reset time, with 7d", payload7d: rateLimit(8, weekly), extraResetsAt: 0, want: " fable:16%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usage := UsageInfo{SevenDay: tt.usage7d, Extra: []UsageLimit{{Label: "fable", UsedPercentage: 16, ResetsAt: tt.extraResetsAt}}}
			got := stripANSI(renderRate(ratePayload(absent, tt.payload7d), usage, false))
			if !strings.HasSuffix(got, tt.want) {
				t.Fatalf("rate section = %q, want suffix %q", got, tt.want)
			}
			if !strings.HasPrefix(tt.want, " ") && got != tt.want {
				t.Fatalf("rate section = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderUsageExtraNeverShowsArrow(t *testing.T) {
	weekly := time.Now().Add(fourAndHalfDays).Unix()
	// Even a "7d" label must not turn an extra item into the paced 7d item.
	for _, label := range []string{"fable", "7d"} {
		usage := UsageInfo{Extra: []UsageLimit{{Label: label, UsedPercentage: 90, ResetsAt: weekly}}}
		want := label + ":90% (4d 12h)"
		if got := stripANSI(renderRate(&model.Payload{}, usage, false)); got != want {
			t.Errorf("rate section = %q, want %q", got, want)
		}
	}
}

func TestRenderUsageExtraClampsPathologicalPercentages(t *testing.T) {
	tests := []struct {
		name string
		pct  float64
		want string
	}{
		{name: "negative", pct: -5, want: "fable:0%"},
		{name: "huge negative", pct: -1e300, want: "fable:0%"},
		{name: "above 100", pct: 150, want: "fable:100%"},
		{name: "huge", pct: 1e300, want: "fable:100%"},
		{name: "rounds", pct: 15.5, want: "fable:16%"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			usage := UsageInfo{Extra: []UsageLimit{{Label: "fable", UsedPercentage: tt.pct}}}
			if got := stripANSI(renderRate(&model.Payload{}, usage, false)); got != tt.want {
				t.Fatalf("rate section = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderUsageExtraAloneMakesRateSection(t *testing.T) {
	p := mustParse(t, jsonStartup)
	usage := UsageInfo{Extra: []UsageLimit{{Label: "fable", UsedPercentage: 16}}}
	line1, _ := Render(p, GitInfo{}, SessionInfo{}, usage, hiddenASCIIOptions())
	if got := stripANSI(line1); !strings.HasSuffix(got, "$0.00 | fable:16%") {
		t.Fatalf("an extra item alone should render the rate section, got %q", got)
	}
	assertNoOrphanSeparators(t, line1)
}

func TestRenderUsageStaleMarker(t *testing.T) {
	absent := model.RateLimit{}
	weekly := time.Now().Add(fourAndHalfDays).Unix()
	fable := []UsageLimit{{Label: "fable", UsedPercentage: 16, ResetsAt: weekly}}
	tests := []struct {
		name    string
		payload *model.Payload
		usage   UsageInfo
		want    string
		ascii   string
	}{
		{
			name:    "everything from usage",
			payload: ratePayload(absent, absent),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(62, weekly), Extra: fable, Stale: true},
			want:    "5h:~33% 7d:~62% ▲19% (4d 12h) fable:~16%",
			ascii:   "5h:~33% 7d:~62% ^19% (4d 12h) fable:~16%",
		},
		{
			name:    "payload values stay unmarked",
			payload: ratePayload(rateLimit(15, 0), rateLimit(8, 0)),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(62, 0), Extra: fable, Stale: true},
			want:    "5h:15% 7d:8% fable:~16% (4d 12h)",
			ascii:   "5h:15% 7d:8% fable:~16% (4d 12h)",
		},
		{
			name:    "mixed sources",
			payload: ratePayload(absent, rateLimit(8, 0)),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), Stale: true},
			want:    "5h:~33% 7d:8%",
			ascii:   "5h:~33% 7d:8%",
		},
		{
			name:    "fresh usage has no marker",
			payload: ratePayload(absent, absent),
			usage:   UsageInfo{FiveHour: rateLimit(33, 0), SevenDay: rateLimit(62, weekly), Extra: fable},
			want:    "5h:33% 7d:62% ▲19% (4d 12h) fable:16%",
			ascii:   "5h:33% 7d:62% ^19% (4d 12h) fable:16%",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripANSI(renderRate(tt.payload, tt.usage, false)); got != tt.want {
				t.Errorf("default mode = %q, want %q", got, tt.want)
			}
			if got := stripANSI(renderRate(tt.payload, tt.usage, true)); got != tt.ascii {
				t.Errorf("ASCII mode = %q, want %q", got, tt.ascii)
			}
		})
	}
}

func TestRenderUsageExtraColors(t *testing.T) {
	tests := []struct {
		pct   float64
		stale bool
		want  string
	}{
		{pct: 79, want: "\033[90mfable:79%\033[0m"},
		{pct: 80, want: "\033[31mfable:80%\033[0m"},
		{pct: 79, stale: true, want: "\033[90mfable:~79%\033[0m"},
		{pct: 80, stale: true, want: "\033[31mfable:~80%\033[0m"},
	}
	for _, tt := range tests {
		usage := UsageInfo{Extra: []UsageLimit{{Label: "fable", UsedPercentage: tt.pct}}, Stale: tt.stale}
		if got := renderRate(&model.Payload{}, usage, false); got != tt.want {
			t.Errorf("pct %v, stale %v: rate section = %q, want %q", tt.pct, tt.stale, got, tt.want)
		}
	}
}

func TestRenderHideRateHidesUsage(t *testing.T) {
	usage := UsageInfo{
		FiveHour: rateLimit(33, 0),
		SevenDay: rateLimit(62, time.Now().Add(fourAndHalfDays).Unix()),
		Extra:    []UsageLimit{{Label: "fable", UsedPercentage: 16}, {Label: "spend", UsedPercentage: 23}},
		Stale:    true,
	}
	for name, payload := range map[string]string{"payload with rate limits": jsonAllSections, "payload without rate limits": jsonAgent} {
		t.Run(name, func(t *testing.T) {
			p := mustParse(t, payload)
			opts := hiddenASCIIOptions(SectionRate)
			line1, line2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{}, usage, opts)
			want1, want2 := Render(p, GitInfo{Branch: "main"}, SessionInfo{}, UsageInfo{}, opts)
			if line1 != want1 || line2 != want2 {
				t.Fatalf("--hide rate should hide usage items:\n got  %q\n want %q", line1, want1)
			}
			if !strings.HasSuffix(stripANSI(line1), "| 3m42s") {
				t.Fatalf("line1 should end with the duration, got %q", stripANSI(line1))
			}
			assertNoOrphanSeparators(t, line1)
		})
	}
}

func TestRenderUsageSkipsUnprintableLabels(t *testing.T) {
	p := mustParse(t, jsonStartup)
	usage := UsageInfo{Extra: []UsageLimit{
		{Label: "", UsedPercentage: 11},
		{Label: "fa ble", UsedPercentage: 12},
		{Label: "fa\x1b[31mble", UsedPercentage: 13},
		{Label: "fable\u202e", UsedPercentage: 14},
		{Label: "fa\nble", UsedPercentage: 15},
		{Label: "fa\x7fble", UsedPercentage: 17},
		{Label: "ok-1.5_x", UsedPercentage: 10},
	}}
	line1, line2 := Render(p, GitInfo{}, SessionInfo{}, usage, hiddenASCIIOptions())
	if got := stripANSI(line1); !strings.HasSuffix(got, "$0.00 | ok-1.5_x:10%") {
		t.Fatalf("only the printable label should render, got %q", got)
	}
	// The raw line must not carry a byte that came from a bad label.
	for _, bad := range []string{"[31m", "\u202e", "\x7f", "fa ble"} {
		if strings.Contains(line1, bad) {
			t.Fatalf("line 1 carries %q from a skipped label: %q", bad, line1)
		}
	}
	if strings.Contains(line1+line2, "\n") {
		t.Fatalf("a label must not add a line break: %q / %q", line1, line2)
	}
	assertNoOrphanSeparators(t, line1)

	// Nothing printable at all: no rate section, no orphan separator.
	none := UsageInfo{Extra: []UsageLimit{{Label: "", UsedPercentage: 11}, {Label: "\x1b[2J", UsedPercentage: 12}}}
	line1, _ = Render(p, GitInfo{}, SessionInfo{}, none, hiddenASCIIOptions())
	if got := stripANSI(line1); !strings.HasSuffix(got, "$0.00") {
		t.Fatalf("no printable label should leave no rate section, got %q", got)
	}
	assertNoOrphanSeparators(t, line1)
}

func TestRenderUsageAmounts(t *testing.T) {
	const gray, red, reset = "\033[90m", "\033[31m", "\033[0m"
	tests := []struct {
		name  string
		limit UsageLimit
		stale bool
		want  string
	}{
		{name: "amounts replace the percentage", limit: UsageLimit{UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500}, want: gray + "spend:$112/$500" + reset},
		{name: "whole dollars", limit: UsageLimit{UsedPercentage: 23, UsedUSD: 112.5, LimitUSD: 499.4}, want: gray + "spend:$113/$499" + reset},
		{name: "nothing used", limit: UsageLimit{LimitUSD: 500}, want: gray + "spend:$0/$500" + reset},
		{name: "over the limit", limit: UsageLimit{UsedPercentage: 100, UsedUSD: 612, LimitUSD: 500}, want: red + "spend:$612/$500" + reset},
		{name: "the percentage decides the color", limit: UsageLimit{UsedPercentage: 79, UsedUSD: 490, LimitUSD: 500}, want: gray + "spend:$490/$500" + reset},
		{name: "red from 80 percent", limit: UsageLimit{UsedPercentage: 80, UsedUSD: 400, LimitUSD: 500}, want: red + "spend:$400/$500" + reset},
		{name: "stale", limit: UsageLimit{UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500}, stale: true, want: gray + "spend:~$112/$500" + reset},
		{name: "no limit falls back to the percentage", limit: UsageLimit{UsedPercentage: 23, UsedUSD: 112}, want: gray + "spend:23%" + reset},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.limit.Label = "spend"
			usage := UsageInfo{Extra: []UsageLimit{tt.limit}, Stale: tt.stale}
			for _, ascii := range []bool{false, true} {
				if got := renderRate(&model.Payload{}, usage, ascii); got != tt.want {
					t.Errorf("ascii %v: rate section = %q, want %q", ascii, got, tt.want)
				}
			}
		})
	}
}
