package usage

import (
	"encoding/json"
	"math"
	"strings"
	"time"
	"unicode"
)

const (
	maxScopedLimits = 4
	maxLabelLength  = 16
	// Larger numeric reset times are not plausible unix seconds.
	maxResetSeconds = 1e11

	// Spend amounts outside these bounds are not shown. The upper bound also
	// keeps the text short.
	minSpendLimitUSD = 1
	maxSpendUSD      = 1e7
	maxMoneyExponent = 6
)

// limits holds the cleaned quota values of one response.
type limits struct {
	FiveHour *Window       `json:"five_hour,omitempty"`
	SevenDay *Window       `json:"seven_day,omitempty"`
	Scoped   []ScopedLimit `json:"scoped,omitempty"`
	Spend    *Spend        `json:"spend,omitempty"`
}

type apiLimit struct {
	Kind           lenient[string]  `json:"kind"`
	Percent        lenient[float64] `json:"percent"`
	PercentPrecise lenient[float64] `json:"percent_precise"`
	ResetsAt       json.RawMessage  `json:"resets_at"`
	ScopeKey       lenient[string]  `json:"scope_key"`
	Scope          lenient[struct {
		Model lenient[struct {
			DisplayName lenient[string] `json:"display_name"`
		}] `json:"model"`
	}] `json:"scope"`
}

// parseResponse cleans one response body. It reports false when the body is
// not a JSON object with at least one known key. A known key without usable
// content is still a success: the account just has nothing to show.
func parseResponse(body []byte) (limits, bool) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return limits{}, false
	}
	known := false
	for _, key := range []string{"limits", "five_hour", "seven_day", "spend"} {
		if _, ok := top[key]; ok {
			known = true
		}
	}
	if !known {
		return limits{}, false
	}

	out := parseLimitItems(top["limits"])
	if out.FiveHour == nil {
		out.FiveHour = parseLegacy(top["five_hour"])
	}
	if out.SevenDay == nil {
		out.SevenDay = parseLegacy(top["seven_day"])
	}
	out.Spend = parseSpend(top["spend"])
	return out, true
}

// parseLimitItems reads the limits array. Every item that is malformed, has
// no percentage or has an unknown kind is skipped alone.
func parseLimitItems(raw json.RawMessage) limits {
	var out limits
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return out
	}
	var scoped []ScopedLimit
	for _, rawItem := range items {
		var item apiLimit
		if json.Unmarshal(rawItem, &item) != nil {
			continue
		}
		percent := item.Percent
		if !percent.ok {
			percent = item.PercentPrecise
		}
		if !percent.ok {
			continue
		}
		w := newWindow(percent.value, parseReset(item.ResetsAt))
		switch item.Kind.value {
		case "session":
			if out.FiveHour == nil {
				out.FiveHour = &w
			}
		case "weekly_all":
			if out.SevenDay == nil {
				out.SevenDay = &w
			}
		case "weekly_scoped":
			scoped = append(scoped, ScopedLimit{Label: item.label(), Window: w})
		}
	}
	out.Scoped = cleanScoped(scoped)
	return out
}

func (l apiLimit) label() string {
	if l.ScopeKey.value != "" {
		return l.ScopeKey.value
	}
	return l.Scope.value.Model.value.DisplayName.value
}

func parseLegacy(raw json.RawMessage) *Window {
	var item struct {
		Utilization lenient[float64] `json:"utilization"`
		ResetsAt    json.RawMessage  `json:"resets_at"`
	}
	if json.Unmarshal(raw, &item) != nil || !item.Utilization.ok {
		return nil
	}
	w := newWindow(item.Utilization.value, parseReset(item.ResetsAt))
	return &w
}

func parseSpend(raw json.RawMessage) *Spend {
	var item struct {
		Enabled lenient[bool]            `json:"enabled"`
		Used    lenient[apiMoney]        `json:"used"`
		Limit   lenient[json.RawMessage] `json:"limit"`
		Percent lenient[float64]         `json:"percent"`
	}
	// Any limit that is not null will do here: the percentage is enough.
	if json.Unmarshal(raw, &item) != nil || !item.Enabled.value || !item.Limit.ok || !item.Percent.ok {
		return nil
	}
	var limit lenient[apiMoney]
	_ = limit.UnmarshalJSON(item.Limit.value)
	s := newSpend(item.Percent.value, item.Used.value.usd(), limit.value.usd())
	return &s
}

type apiMoney struct {
	AmountMinor lenient[float64] `json:"amount_minor"`
	Currency    lenient[string]  `json:"currency"`
	Exponent    lenient[int]     `json:"exponent"`
}

// usd returns the amount in US dollars, or -1 when it is malformed or in
// another currency.
func (m apiMoney) usd() float64 {
	exponent := m.Exponent.value
	if m.Currency.value != "USD" || !m.AmountMinor.ok || !m.Exponent.ok || exponent < 0 || exponent > maxMoneyExponent {
		return -1
	}
	return m.AmountMinor.value / math.Pow10(exponent)
}

// newSpend cleans the values of a spend limit. When one of the two amounts is
// not plausible, both are dropped.
func newSpend(percent, usedUSD, limitUSD float64) Spend {
	s := Spend{UsedPercentage: clampPercent(percent)}
	if usedUSD >= 0 && usedUSD < maxSpendUSD && limitUSD >= minSpendLimitUSD && limitUSD < maxSpendUSD {
		s.UsedUSD, s.LimitUSD = usedUSD, limitUSD
	}
	return s
}

func newWindow(percent float64, resetsAt int64) Window {
	return Window{UsedPercentage: clampPercent(percent), ResetsAt: max(resetsAt, 0)}
}

func clampPercent(percent float64) float64 {
	return min(max(percent, 0), 100)
}

// parseReset accepts an RFC 3339 string or unix seconds. Anything else,
// null included, is 0: unknown.
func parseReset(raw json.RawMessage) int64 {
	if raw == nil {
		return 0
	}
	var number lenient[float64]
	if _ = number.UnmarshalJSON(raw); number.ok {
		if number.value <= 0 || number.value >= maxResetSeconds {
			return 0
		}
		return int64(number.value)
	}
	var text lenient[string]
	_ = text.UnmarshalJSON(raw)
	at, err := time.Parse(time.RFC3339, text.value)
	if err != nil {
		return 0
	}
	return max(at.Unix(), 0)
}

// cleanScoped sanitizes labels and percentages, drops items without a usable
// label, folds duplicates into the first position with the highest
// percentage, and keeps the first maxScopedLimits labels.
func cleanScoped(items []ScopedLimit) []ScopedLimit {
	var out []ScopedLimit
	position := map[string]int{}
	for _, item := range items {
		label := sanitizeLabel(item.Label)
		if label == "" {
			continue
		}
		clean := ScopedLimit{Label: label, Window: newWindow(item.UsedPercentage, item.ResetsAt)}
		i, seen := position[label]
		switch {
		case !seen:
			position[label] = len(out)
			out = append(out, clean)
		case clean.UsedPercentage > out[i].UsedPercentage:
			out[i] = clean
		}
	}
	if len(out) > maxScopedLimits {
		out = out[:maxScopedLimits]
	}
	return out
}

// sanitizeLabel reduces a label to at most 16 characters of a-z, 0-9, '.',
// '_' and '-', so it cannot carry escape sequences or invisible characters
// to the terminal. It returns "" when nothing is left or when the label
// would pass for one of the fixed ones.
func sanitizeLabel(label string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return r - 'A' + 'a'
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		case unicode.IsSpace(r):
			return '-'
		}
		return -1
	}, label)
	const edges = "._-"
	cleaned = strings.Trim(cleaned, edges)
	if len(cleaned) > maxLabelLength {
		cleaned = strings.TrimRight(cleaned[:maxLabelLength], edges)
	}
	switch cleaned {
	case "5h", "7d", "spend":
		return ""
	}
	return cleaned
}
