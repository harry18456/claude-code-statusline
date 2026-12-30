package main

import (
	"strings"
	"sync"
	"time"

	"claude-code-statusline/internal/model"
	"claude-code-statusline/internal/renderer"
	"claude-code-statusline/internal/usage"
)

// usageDeadline bounds the whole quota lookup: file reads, the request and
// the cache writes. When it passes, the status line renders without the
// extra quota items.
const usageDeadline = 2500 * time.Millisecond

// usageResetToleranceSeconds is how far the payload's and the API's weekly
// reset times may be apart and still belong to the same account.
const usageResetToleranceSeconds = 60

// usageUserAgentProduct is the product part of the User-Agent header.
const usageUserAgentProduct = "claude-code-statusline/"

// maxUserAgentVersionLen caps the version part of the User-Agent header.
const maxUserAgentVersionLen = 64

// The warnings that this file produces itself. The lookup produces the others.
const (
	usageWarnTimeout  = "usage API: timeout"
	usageWarnInternal = "usage API: internal error"
	usageWarnMismatch = "usage API: reset time differs from the payload"
)

// authEnvVars are the environment variables that can make a session run on
// another account than the one stored in .credentials.json. When one of them
// is set, the stored login says nothing reliable about this session.
var authEnvVars = []string{
	"ANTHROPIC_API_KEY",
	"ANTHROPIC_AUTH_TOKEN",
	"CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_USE_BEDROCK",
	"CLAUDE_CODE_USE_VERTEX",
	"CLAUDE_CODE_USE_FOUNDRY",
}

// usageLookup returns the quota values for the session whose transcript is at
// transcriptPath. It has the shape of (*usage.Client).Lookup.
type usageLookup func(transcriptPath string, now time.Time) usage.Snapshot

// usageSource returns the lookup for one run. warn receives short
// "usage API: ..." messages. ok is false when lookups are not possible on
// this machine.
type usageSource func(warn func(string)) (lookup usageLookup, ok bool)

// defaultUsageSource returns the source that talks to the real usage API.
// Building it does no IO; nothing is read or sent until the lookup runs.
func defaultUsageSource(buildVersion string) usageSource {
	return func(warn func(string)) (usageLookup, bool) {
		cacheDir, err := usage.DefaultCacheDir()
		if err != nil {
			// Without a cache the request rate cannot be limited.
			return nil, false
		}
		return usage.New(cacheDir, usageUserAgent(buildVersion), warn).Lookup, true
	}
}

// usageUserAgent builds the User-Agent header value. The version comes from
// the build, so every byte that is not plainly safe in a header becomes "-".
func usageUserAgent(buildVersion string) string {
	var b strings.Builder
	for i := 0; i < len(buildVersion) && b.Len() < maxUserAgentVersionLen; i++ {
		c := buildVersion[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '-', c == '_', c == '+':
			b.WriteByte(c)
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return usageUserAgentProduct + "dev"
	}
	return usageUserAgentProduct + b.String()
}

// resolveUsage returns the quota values that come from the usage API. It
// does nothing at all — no file read, no request — unless --usage-api is set,
// the rate section is visible, the payload names a transcript, and no
// environment variable points the session at another account. A failure
// yields the zero value: only the extra quota items disappear.
func resolveUsage(
	cfg cliConfig,
	p *model.Payload,
	getenv func(string) string,
	now time.Time,
	source usageSource,
	deadline time.Duration,
	warn func(string),
) renderer.UsageInfo {
	if warn == nil {
		warn = func(string) {}
	}
	transcriptPath := string(p.TranscriptPath)
	if !cfg.UsageAPI || cfg.Options.Hidden(renderer.SectionRate) || transcriptPath == "" || source == nil {
		return renderer.UsageInfo{}
	}
	for _, name := range authEnvVars {
		if getenv(name) != "" {
			return renderer.UsageInfo{}
		}
	}

	gate := &warnGate{warn: warn}
	lookup, ok := source(gate.Warn)
	if !ok || lookup == nil {
		return renderer.UsageInfo{}
	}

	snap, outcome := lookupWithDeadline(lookup, transcriptPath, now, deadline)
	// From here on a lookup that is still running must stay silent.
	gate.Close()
	switch outcome {
	case lookupTimedOut:
		warn(usageWarnTimeout)
		return renderer.UsageInfo{}
	case lookupPanicked:
		warn(usageWarnInternal)
		return renderer.UsageInfo{}
	}

	if resetTimesDiffer(p.RateLimits.SevenDay, snap.SevenDay, now) {
		warn(usageWarnMismatch)
		return renderer.UsageInfo{}
	}
	return usageInfoFromSnapshot(snap)
}

// lookupOutcome says how a lookup ended.
type lookupOutcome int

const (
	lookupDone lookupOutcome = iota
	lookupTimedOut
	lookupPanicked
)

// lookupWithDeadline runs lookup and waits at most deadline for it. After a
// timeout the lookup keeps running until the process exits; its result is
// dropped. A panic in the lookup is contained: the status line must render.
func lookupWithDeadline(lookup usageLookup, transcriptPath string, now time.Time, deadline time.Duration) (usage.Snapshot, lookupOutcome) {
	type result struct {
		snap     usage.Snapshot
		panicked bool
	}
	// Buffered, so the goroutine never blocks after a timeout.
	done := make(chan result, 1)
	go func() {
		defer func() {
			// The panic value is dropped on purpose: it could hold
			// response text.
			if recover() != nil {
				done <- result{panicked: true}
			}
		}()
		done <- result{snap: lookup(transcriptPath, now)}
	}()

	timer := time.NewTimer(deadline)
	defer timer.Stop()
	select {
	case r := <-done:
		if r.panicked {
			return usage.Snapshot{}, lookupPanicked
		}
		return r.snap, lookupDone
	case <-timer.C:
		return usage.Snapshot{}, lookupTimedOut
	}
}

// resetTimesDiffer reports whether the payload and the API name different
// weekly reset times. Both values describe the same quota of the same
// account, so a difference means the API answered for another account. Reset
// times that are unknown or already passed prove nothing and are ignored.
func resetTimesDiffer(payload model.RateLimit, api *usage.Window, now time.Time) bool {
	if !payload.Present || api == nil {
		return false
	}
	nowSec := now.Unix()
	if payload.ResetsAt <= nowSec || api.ResetsAt <= nowSec {
		return false
	}
	diff := payload.ResetsAt - api.ResetsAt
	return diff > usageResetToleranceSeconds || diff < -usageResetToleranceSeconds
}

// usageInfoFromSnapshot turns a snapshot into the plain values the renderer
// takes. spend goes last and never carries a countdown.
func usageInfoFromSnapshot(snap usage.Snapshot) renderer.UsageInfo {
	if snap.Empty() {
		return renderer.UsageInfo{}
	}
	info := renderer.UsageInfo{Stale: snap.Stale}
	if snap.FiveHour != nil {
		info.FiveHour = rateLimitFromWindow(*snap.FiveHour)
	}
	if snap.SevenDay != nil {
		info.SevenDay = rateLimitFromWindow(*snap.SevenDay)
	}
	for _, limit := range snap.Scoped {
		info.Extra = append(info.Extra, renderer.UsageLimit{
			Label:          limit.Label,
			UsedPercentage: limit.UsedPercentage,
			ResetsAt:       limit.ResetsAt,
		})
	}
	if snap.Spend != nil {
		info.Extra = append(info.Extra, renderer.UsageLimit{
			Label:          "spend",
			UsedPercentage: snap.Spend.UsedPercentage,
			UsedUSD:        snap.Spend.UsedUSD,
			LimitUSD:       snap.Spend.LimitUSD,
		})
	}
	return info
}

func rateLimitFromWindow(w usage.Window) model.RateLimit {
	return model.RateLimit{UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt, Present: true}
}

// warnGate forwards warnings until it is closed. A lookup that outlives its
// deadline keeps running; its late warnings must not reach a writer that the
// caller is using again.
type warnGate struct {
	mu     sync.Mutex
	closed bool
	warn   func(string)
}

// Warn forwards msg unless the gate is closed.
func (g *warnGate) Warn(msg string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed || g.warn == nil {
		return
	}
	g.warn(msg)
}

// Close stops forwarding. It returns only after a Warn in flight has ended.
func (g *warnGate) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
}
