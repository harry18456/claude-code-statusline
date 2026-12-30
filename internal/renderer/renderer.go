// Package renderer assembles the two-line ANSI status output for Claude Code.
package renderer

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"claude-code-statusline/internal/model"
)

// GitInfo carries branch and dirty-state resolved by the gitcache package.
type GitInfo struct {
	Branch string
	Dirty  bool
}

// SessionInfo carries session data resolved outside the payload by the
// caller. Render prints both fields as-is, so the caller must pass an
// already sanitized name and an already validated bridge id
// (peername.Lookup does both).
type SessionInfo struct {
	// PeerName is the SendMessage address for sessions on the same machine;
	// empty when unknown.
	PeerName string
	// BridgeSessionID is the Remote Control bridge id; sessions on other
	// machines use "bridge:" + BridgeSessionID. Empty when Remote Control
	// is off.
	BridgeSessionID string
}

// UsageLimit is one extra quota item resolved outside the payload.
// The caller owns the label rules and passes a clean Label. As a last guard,
// Render skips an item whose Label is empty or holds a byte that is not
// visible ASCII, so a label can never carry terminal control bytes.
type UsageLimit struct {
	Label          string
	UsedPercentage float64
	ResetsAt       int64 // unix seconds; 0 = no countdown

	// UsedUSD and LimitUSD are shown instead of the percentage when LimitUSD
	// is positive. The percentage still decides the color.
	UsedUSD  float64
	LimitUSD float64
}

// UsageInfo carries quota values resolved outside the payload by the caller
// (the usage API). The zero value adds nothing to the output.
type UsageInfo struct {
	FiveHour model.RateLimit // used only when the payload has no five_hour
	SevenDay model.RateLimit // used only when the payload has no seven_day
	Extra    []UsageLimit    // shown after 7d, in this order
	Stale    bool            // every value taken from this struct gets a "~" prefix
}

// SectionKey identifies a top-level statusline section that can be hidden.
type SectionKey string

const (
	SectionModel    SectionKey = "model"
	SectionEffort   SectionKey = "effort"
	SectionBar      SectionKey = "bar"
	SectionSize     SectionKey = "size"
	SectionCost     SectionKey = "cost"
	SectionCache    SectionKey = "cache"
	SectionDuration SectionKey = "duration"
	SectionRate     SectionKey = "rate"
	SectionBranch   SectionKey = "branch"
	SectionLines    SectionKey = "lines"
	SectionDir      SectionKey = "dir"
	SectionAgent    SectionKey = "agent"
	SectionSession  SectionKey = "session"
	SectionBridge   SectionKey = "bridge"
)

var validSectionKeys = map[string]SectionKey{
	string(SectionModel):    SectionModel,
	string(SectionEffort):   SectionEffort,
	string(SectionBar):      SectionBar,
	string(SectionSize):     SectionSize,
	string(SectionCost):     SectionCost,
	string(SectionCache):    SectionCache,
	string(SectionDuration): SectionDuration,
	string(SectionRate):     SectionRate,
	string(SectionBranch):   SectionBranch,
	string(SectionLines):    SectionLines,
	string(SectionDir):      SectionDir,
	string(SectionAgent):    SectionAgent,
	string(SectionSession):  SectionSession,
	string(SectionBridge):   SectionBridge,
}

// SectionKeyForName returns the canonical section key for a command-line name.
func SectionKeyForName(name string) (SectionKey, bool) {
	key, ok := validSectionKeys[name]
	return key, ok
}

// Options controls rendering behavior driven by command-line flags and terminal capabilities.
type Options struct {
	ASCIIMode      bool // --ascii
	NerdFont       bool // --nerdfont
	Powerline      bool // --powerline (or follows NerdFont)
	TrueColor      bool // COLORTERM=truecolor|24bit
	HiddenSections map[SectionKey]bool
}

// DefaultOptions returns Options with all features disabled (safest fallback).
func DefaultOptions() Options {
	return Options{}
}

// Hidden reports whether --hide suppresses the section identified by key.
func (o Options) Hidden(key SectionKey) bool {
	return o.HiddenSections != nil && o.HiddenSections[key]
}

// ─── ANSI helpers ─────────────────────────────────────────────────────────────

const (
	ansiReset   = "\033[0m"
	ansiCyan    = "\033[36m"
	ansiBlue    = "\033[34m"
	ansiGray    = "\033[90m"
	ansiYellow  = "\033[33m"
	ansiGreen   = "\033[32m"
	ansiRed     = "\033[31m"
	ansiBoldRed = "\033[1;31m"
	ansiMagenta = "\033[35m"
)

func ansiRGB(r, g, b int) string {
	return fmt.Sprintf("\033[38;2;%d;%d;%dm", r, g, b)
}

// Anthropic brand purple RGB(114,102,234).
const ansiPurple = "\033[35m" // ANSI fallback

func purpleCode(trueColor bool) string {
	if trueColor {
		return ansiRGB(114, 102, 234)
	}
	return ansiPurple
}

// ─── Symbols ──────────────────────────────────────────────────────────────────

type symbols struct {
	brand  string
	branch string
	warn   string
	time   string
	cost   string
	sep    string
}

func symbolSet(opts Options) symbols {
	if opts.ASCIIMode {
		return symbols{
			brand:  "<>",
			branch: ">",
			warn:   "!",
			time:   "",
			cost:   "",
			sep:    " | ",
		}
	}
	sep := " │ "
	if opts.Powerline {
		sep = " \ue0b0 "
	}
	if opts.NerdFont {
		return symbols{
			brand:  "◆",
			branch: " ",
			warn:   " \uf026", // nf-mdi-alert  (󰀦)
			time:   "\uf017 ", // nf-fa-clock_o (󰔟)
			cost:   " ",       // nf-fa-money
			sep:    sep,
		}
	}
	return symbols{
		brand:  "◆",
		branch: "⎇ ",
		warn:   " ⚠",
		time:   "",
		cost:   "",
		sep:    sep,
	}
}

// ─── Progress bar ─────────────────────────────────────────────────────────────

// Gradient colors (10 cells, green → yellow → red).
var gradR = [10]int{46, 116, 186, 241, 239, 236, 233, 231, 211, 192}
var gradG = [10]int{204, 195, 186, 196, 161, 126, 101, 76, 66, 57}
var gradB = [10]int{113, 89, 64, 15, 24, 34, 44, 60, 50, 43}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func buildBar(pct int, opts Options) string {
	filled := clamp(pct/10, 0, 10)

	if opts.ASCIIMode {
		var sb strings.Builder
		for i := range 10 {
			if i < filled {
				sb.WriteByte('#')
			} else {
				sb.WriteByte('-')
			}
		}
		return sb.String()
	}

	if opts.TrueColor {
		var sb strings.Builder
		for i := range 10 {
			if i < filled {
				sb.WriteString(ansiRGB(gradR[i], gradG[i], gradB[i]))
				sb.WriteString("█")
			} else {
				sb.WriteString(ansiRGB(60, 60, 60))
				sb.WriteString("░")
			}
		}
		sb.WriteString(ansiReset)
		return sb.String()
	}

	// ANSI fallback: solid color
	var barColor string
	switch {
	case pct >= 90:
		barColor = ansiRed
	case pct >= 70:
		barColor = ansiYellow
	default:
		barColor = ansiGreen
	}

	var bar strings.Builder
	for i := range 10 {
		if i < filled {
			bar.WriteString("█")
		} else {
			bar.WriteString("░")
		}
	}
	return barColor + bar.String() + ansiReset
}

func pctColor(pct int) string {
	switch {
	case pct >= 90:
		return ansiRed
	case pct >= 70:
		return ansiYellow
	default:
		return ansiGreen
	}
}

// ─── Cost ─────────────────────────────────────────────────────────────────────

func costColor(usd float64) string {
	switch {
	case usd >= 10:
		return ansiRed
	case usd > 0:
		return ansiYellow
	default:
		return ansiGray
	}
}

// ─── Duration ─────────────────────────────────────────────────────────────────

func cacheHitColor(pct int) string {
	switch {
	case pct >= 80:
		return ansiGray
	case pct >= 50:
		return ansiYellow
	default:
		return ansiRed
	}
}

func formatCacheHit(usage *model.CurrentUsage, opts Options) string {
	if usage == nil {
		return ""
	}
	denominator := usage.InputTokens + usage.CacheCreationInputTokens + usage.CacheReadInputTokens
	if denominator == 0 {
		return ""
	}
	pct := int(math.Round(float64(usage.CacheReadInputTokens) / float64(denominator) * 100))
	if opts.ASCIIMode {
		return fmt.Sprintf("cache:%d%%", pct)
	}
	return fmt.Sprintf("%s⚡%d%%%s", cacheHitColor(pct), pct, ansiReset)
}

func effortColor(level string) string {
	switch level {
	case "low":
		return ansiGray
	case "medium":
		return ansiCyan
	case "high":
		return ansiYellow
	case "xhigh":
		return ansiRed
	case "max":
		return ansiBoldRed
	default:
		return ""
	}
}

func formatExecutionMode(p *model.Payload, opts Options) string {
	if p == nil || p.Effort == nil {
		return ""
	}

	level := strings.TrimSpace(p.Effort.Level)
	color := effortColor(level)
	if color == "" {
		return ""
	}

	thinkingOn := p.Thinking != nil && p.Thinking.Enabled.Present && p.Thinking.Enabled.Value
	fastOn := p.FastMode.Present && p.FastMode.Value

	if opts.ASCIIMode {
		parts := []string{"effort:" + level}
		if thinkingOn {
			parts = append(parts, "think")
		}
		if fastOn {
			parts = append(parts, "fast")
		}
		return strings.Join(parts, " ")
	}

	segment := color + "⚙ " + level + ansiReset
	suffix := ""
	if thinkingOn {
		suffix += "T"
	}
	if fastOn {
		suffix += "F"
	}
	if suffix != "" {
		segment += " " + ansiGray + suffix + ansiReset
	}
	return segment
}

// formatSessionSection renders the line 2 session section, or "" when the
// peer name is empty. While Remote Control is connected and the bridge
// section is not hidden, the bridge address follows the name in the same
// section.
func formatSessionSection(session SessionInfo, opts Options) string {
	if session.PeerName == "" {
		return ""
	}
	text := session.PeerName
	if session.BridgeSessionID != "" && !opts.Hidden(SectionBridge) {
		sep := " · "
		if opts.ASCIIMode {
			sep = " "
		}
		text += sep + "bridge:" + session.BridgeSessionID
	}
	if opts.ASCIIMode {
		return "peer:" + text
	}
	return ansiGray + "⇄ " + text + ansiReset
}

func formatDuration(ms int64) string {
	if ms <= 0 {
		return ""
	}
	totalSec := ms / 1000
	mins := totalSec / 60
	secs := totalSec % 60
	if mins == 0 && secs == 0 {
		return "" // sub-second: suppress
	}
	return fmt.Sprintf("%dm%ds", mins, secs)
}

// ─── Context window label ─────────────────────────────────────────────────────

func ctxLabel(size int64, exceeds200k bool) string {
	switch {
	case size >= 1_000_000:
		color := ansiGray
		if exceeds200k {
			color = ansiRed
		}
		return " " + color + "1M" + ansiReset
	case size >= 200_000:
		return " " + ansiGray + "200k" + ansiReset
	default:
		return ""
	}
}

// ─── Directory display ───────────────────────────────────────────────────────

// resolveProjectRoot determines the project root via a three-step fallback:
//  1. If payloadProjectDir is a strict ancestor of currentDir, return it.
//  2. Otherwise walk upward from currentDir; the first directory containing a
//     .git entry (file or directory) wins.
//  3. Otherwise return "" (no root detected).
//
// The walk uses os.Stat only — no git CLI, so it works without git installed
// and handles worktrees/submodules (where .git is a file) transparently.
func resolveProjectRoot(currentDir, payloadProjectDir string) string {
	if currentDir == "" {
		return ""
	}
	if payloadProjectDir != "" && payloadProjectDir != currentDir {
		rel, err := filepath.Rel(payloadProjectDir, currentDir)
		if err == nil && rel != "." && rel != "" && !strings.HasPrefix(rel, "..") {
			return payloadProjectDir
		}
	}
	p := currentDir
	for {
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return ""
		}
		p = parent
	}
}

// directoryDisplay returns the string shown on line 2 for the working directory.
// Resolves a project root via resolveProjectRoot, then displays
// "<root_base>" when current equals root, or "<root_base>/<relative>" when
// current is a descendant. Falls back to filepath.Base(currentDir) when no
// root is resolved. Returns "." for empty or "." current.
func directoryDisplay(currentDir, projectDir string) string {
	if currentDir == "" || currentDir == "." {
		return "."
	}
	currentDir = filepath.Clean(currentDir)
	if projectDir != "" {
		projectDir = filepath.Clean(projectDir)
	}
	root := resolveProjectRoot(currentDir, projectDir)
	if root == "" {
		return filepath.Base(currentDir)
	}
	if currentDir == root {
		return filepath.Base(root)
	}
	rel, err := filepath.Rel(root, currentDir)
	if err != nil || rel == "." || rel == "" || strings.HasPrefix(rel, "..") {
		return filepath.Base(currentDir)
	}
	return filepath.Base(root) + "/" + filepath.ToSlash(rel)
}

// ─── Rate limits ──────────────────────────────────────────────────────────────

// formatCountdown returns the remaining time until resetsAt as a parenthesised
// string: "(Xd Yh)" if >= 24h, "(Xh Ym)" if >= 60 min, "(Ym)" if < 60 min, "(now)" if expired.
// Returns "" when resetsAt is zero (absent).
func formatCountdown(resetsAt int64) string {
	if resetsAt == 0 {
		return ""
	}
	remaining := time.Until(time.Unix(resetsAt, 0))
	if remaining <= 0 {
		return "(now)"
	}
	totalMin := int(remaining.Minutes())
	hours := totalMin / 60
	mins := totalMin % 60
	if hours >= 24 {
		days := hours / 24
		remHours := hours % 24
		return fmt.Sprintf("(%dd %dh)", days, remHours)
	}
	if hours > 0 {
		return fmt.Sprintf("(%dh %dm)", hours, mins)
	}
	return fmt.Sprintf("(%dm)", mins)
}

// Seven-day rate-limit window length in seconds. Used only to derive
// expected_pct and deviation; the pace indicator is shown for the entire
// window as long as resets_at is present and has not elapsed.
const sevenDayWindowSeconds = int64(604800)

// One day in seconds. expected_pct uses day-level granularity:
// elapsed_days = ceil(elapsed / dayLengthSeconds), clamped to [0, 7].
const dayLengthSeconds = int64(86400)

// computePaceArrow returns a colored pace indicator for a seven_day rate
// limit, or "" when no indicator should be shown. Any non-zero deviation
// produces a directional arrow with magnitude floored at 1; the neutral "≈"
// only appears on exact deviation == 0 (rare).
// Caller is responsible for passing only seven_day rate limits — the function
// does not self-check label.
func computePaceArrow(rl model.RateLimit, now time.Time, opts Options) string {
	if !rl.Present || rl.ResetsAt == 0 {
		return ""
	}
	remaining := rl.ResetsAt - now.Unix()
	if remaining <= 0 {
		return ""
	}
	elapsed := sevenDayWindowSeconds - remaining
	elapsedDays := min(int64(math.Ceil(float64(elapsed)/float64(dayLengthSeconds))), int64(7))
	expectedPct := float64(elapsedDays) * (100.0 / 7.0)
	deviation := rl.UsedPercentage - expectedPct
	magnitude := clamp(int(math.Round(min(math.Abs(deviation), 100))), 0, 100)
	if magnitude == 0 && deviation != 0 {
		magnitude = 1
	}
	switch {
	case deviation > 0:
		if opts.ASCIIMode {
			return fmt.Sprintf("^%d%%", magnitude)
		}
		return fmt.Sprintf("%s▲%d%%%s", ansiRed, magnitude, ansiReset)
	case deviation < 0:
		if opts.ASCIIMode {
			return fmt.Sprintf("v%d%%", magnitude)
		}
		return fmt.Sprintf("%s▼%d%%%s", ansiGray, magnitude, ansiReset)
	}
	if opts.ASCIIMode {
		return "~"
	}
	return ansiGray + "≈" + ansiReset
}

// sameResetToleranceSeconds is how far apart two reset times may be and still
// count as the same reset.
const sameResetToleranceSeconds = int64(60)

// formatExtraLimit renders one quota item that is not in the payload. Its
// countdown is left out when it would repeat the one of the displayed 7d item;
// sevenDay is that item, not Present when no 7d is displayed.
func formatExtraLimit(limit UsageLimit, sevenDay model.RateLimit, stale bool, now time.Time, opts Options) string {
	rl := model.RateLimit{UsedPercentage: limit.UsedPercentage, ResetsAt: limit.ResetsAt, Present: true}
	if sevenDay.Present {
		diff := limit.ResetsAt - sevenDay.ResetsAt
		if diff >= -sameResetToleranceSeconds && diff <= sameResetToleranceSeconds {
			rl.ResetsAt = 0
		}
	}
	style := rateStyle{stale: stale}
	if limit.LimitUSD > 0 {
		style.value = fmt.Sprintf("$%.0f/$%.0f", math.Round(limit.UsedUSD), math.Round(limit.LimitUSD))
	}
	return formatRateWith(limit.Label, rl, style, now, opts)
}

// printableLabel reports whether label is safe to print: not empty, and every
// byte is visible ASCII (no space, no control byte, no non-ASCII byte).
func printableLabel(label string) bool {
	if label == "" {
		return false
	}
	for i := 0; i < len(label); i++ {
		if label[i] < 0x21 || label[i] > 0x7e {
			return false
		}
	}
	return true
}

// rateStyle holds the parts of a rate item that depend on where it came from.
type rateStyle struct {
	paceArrow bool   // append the seven_day pace arrow
	stale     bool   // prefix the value with "~"
	value     string // shown instead of the percentage when not empty
}

func formatRateWith(label string, rl model.RateLimit, style rateStyle, now time.Time, opts Options) string {
	if !rl.Present {
		return ""
	}
	pct := clamp(int(math.Round(min(max(rl.UsedPercentage, 0), 100))), 0, 100)
	color := ansiGray
	if pct >= 80 {
		color = ansiRed
	}
	arrow := ""
	if style.paceArrow {
		arrow = computePaceArrow(rl, now, opts)
	}
	arrowSegment := ""
	if arrow != "" {
		arrowSegment = " " + arrow
	}
	value := style.value
	if value == "" {
		value = fmt.Sprintf("%d%%", pct)
	}
	if style.stale {
		value = "~" + value
	}
	item := color + label + ":" + value + ansiReset + arrowSegment
	if countdown := formatCountdown(rl.ResetsAt); countdown != "" {
		item += " " + countdown
	}
	return item
}

// ─── Render ───────────────────────────────────────────────────────────────────

// Render produces the two status lines.
// It does NOT run git, read the session registry or query the usage API
// itself — the caller passes pre-resolved GitInfo, SessionInfo and UsageInfo.
func Render(p *model.Payload, git GitInfo, session SessionInfo, usage UsageInfo, opts Options) (line1, line2 string) {
	sym := symbolSet(opts)

	// ── Percent ──────────────────────────────────────────────────────────────
	pct := clamp(int(p.ContextWindow.UsedPercentage), 0, 100)

	// ── Progress bar ──────────────────────────────────────────────────────────
	bar := buildBar(pct, opts)

	// ── Warning symbol ────────────────────────────────────────────────────────
	warnStr := ""
	if pct >= 90 {
		warnStr = ansiRed + sym.warn + ansiReset
	}

	// ── Context label ─────────────────────────────────────────────────────────
	label := ctxLabel(p.ContextWindow.ContextWindowSize, p.ExceedsTokens200k)

	// ── Cost ──────────────────────────────────────────────────────────────────
	costFmt := fmt.Sprintf("%.2f", p.Cost.TotalCostUSD)
	cColor := costColor(p.Cost.TotalCostUSD)
	cacheHit := formatCacheHit(p.ContextWindow.CurrentUsage, opts)
	executionMode := formatExecutionMode(p, opts)

	// ── Duration ──────────────────────────────────────────────────────────────
	durStr := formatDuration(p.Cost.TotalDurationMs)

	// ── Rate limits ───────────────────────────────────────────────────────────
	now := time.Now()
	// The payload wins; only values taken from usage can be stale.
	fiveHour, fiveHourStyle := p.RateLimits.FiveHour, rateStyle{}
	if !fiveHour.Present {
		fiveHour, fiveHourStyle.stale = usage.FiveHour, usage.Stale
	}
	sevenDay, sevenDayStyle := p.RateLimits.SevenDay, rateStyle{paceArrow: true}
	if !sevenDay.Present {
		sevenDay, sevenDayStyle.stale = usage.SevenDay, usage.Stale
	}
	r5h := formatRateWith("5h", fiveHour, fiveHourStyle, now, opts)
	r7d := formatRateWith("7d", sevenDay, sevenDayStyle, now, opts)

	rateParts := []string{}
	if r5h != "" {
		rateParts = append(rateParts, r5h)
	}
	if r7d != "" {
		rateParts = append(rateParts, r7d)
	}
	for _, limit := range usage.Extra {
		if !printableLabel(limit.Label) {
			continue
		}
		rateParts = append(rateParts, formatExtraLimit(limit, sevenDay, usage.Stale, now, opts))
	}

	// ── Brand diamond ─────────────────────────────────────────────────────────
	purple := purpleCode(opts.TrueColor)

	// ── Line 1 ────────────────────────────────────────────────────────────────
	l1Parts := []string{}
	modelSegment := ""
	if !opts.Hidden(SectionModel) {
		modelSegment = purple + sym.brand + ansiReset + " " + ansiCyan + p.Model.DisplayName + ansiReset
	}
	if !opts.Hidden(SectionEffort) && executionMode != "" {
		if modelSegment != "" {
			modelSegment += " " + executionMode
		} else {
			modelSegment = executionMode
		}
	}
	if modelSegment != "" {
		l1Parts = append(l1Parts, modelSegment)
	}

	barSegment := ""
	if !opts.Hidden(SectionBar) {
		barSegment = bar + " " + pctColor(pct) + fmt.Sprintf("%d%%", pct) + ansiReset + warnStr
	}
	if !opts.Hidden(SectionSize) && label != "" {
		if barSegment != "" {
			barSegment += label
		} else {
			barSegment = strings.TrimSpace(label)
		}
	}
	if barSegment != "" {
		l1Parts = append(l1Parts, barSegment)
	}

	costCacheParts := []string{}
	if !opts.Hidden(SectionCost) {
		costCacheParts = append(costCacheParts, cColor+sym.cost+"$"+costFmt+ansiReset)
	}
	if !opts.Hidden(SectionCache) && cacheHit != "" {
		costCacheParts = append(costCacheParts, cacheHit)
	}
	if len(costCacheParts) > 0 {
		l1Parts = append(l1Parts, strings.Join(costCacheParts, " "))
	}

	if !opts.Hidden(SectionDuration) && durStr != "" {
		l1Parts = append(l1Parts, ansiGray+sym.time+durStr+ansiReset)
	}
	if !opts.Hidden(SectionRate) && len(rateParts) > 0 {
		l1Parts = append(l1Parts, strings.Join(rateParts, " "))
	}

	// ── Line 2 ────────────────────────────────────────────────────────────────
	var parts []string

	// Branch
	branch := git.Branch
	if branch == "" {
		branch = p.Worktree.Branch
	}
	if !opts.Hidden(SectionBranch) && branch != "" {
		dirty := ""
		if git.Dirty {
			dirty = "*"
		}
		parts = append(parts, ansiGray+sym.branch+branch+dirty+ansiReset)
	}

	// Lines added/removed
	if !opts.Hidden(SectionLines) && (p.Cost.TotalLinesAdded > 0 || p.Cost.TotalLinesRemoved > 0) {
		parts = append(parts, fmt.Sprintf("%s+%d%s/%s-%d%s",
			ansiGreen, p.Cost.TotalLinesAdded, ansiReset,
			ansiRed, p.Cost.TotalLinesRemoved, ansiReset))
	}

	// Dirname
	if !opts.Hidden(SectionDir) {
		dir := directoryDisplay(p.Workspace.CurrentDir, p.Workspace.ProjectDir)
		parts = append(parts, ansiBlue+dir+ansiReset)
	}

	// Agent / Worktree indicator
	if !opts.Hidden(SectionAgent) {
		if p.Worktree.Name != "" {
			parts = append(parts, ansiYellow+"⚙ worktree:"+p.Worktree.Name+ansiReset)
		} else if p.Agent.Name != "" {
			parts = append(parts, ansiYellow+"⚙ "+p.Agent.Name+ansiReset)
		}
	}

	// Session peer name and, with Remote Control, the bridge address
	if !opts.Hidden(SectionSession) {
		if peer := formatSessionSection(session, opts); peer != "" {
			parts = append(parts, peer)
		}
	}

	line1 = strings.Join(l1Parts, sym.sep)
	line2 = strings.Join(parts, sym.sep)
	return line1, line2
}
