package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

type tolerantInt64 int64

func (t *tolerantInt64) UnmarshalJSON(b []byte) error {
	*t = 0
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}

	var i int64
	if err := json.Unmarshal(b, &i); err == nil {
		*t = tolerantInt64(i)
		return nil
	}

	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		*t = tolerantInt64(int64(f))
		return nil
	}

	return nil
}

// TolerantString decodes a JSON string. A null or any non-string JSON value
// decodes to the empty string instead of failing the whole payload.
type TolerantString string

func (s *TolerantString) UnmarshalJSON(b []byte) error {
	*s = ""
	var v string
	if err := json.Unmarshal(b, &v); err == nil {
		*s = TolerantString(v)
	}
	return nil
}

type OptionalBool struct {
	Value   bool
	Present bool
}

func (o *OptionalBool) UnmarshalJSON(b []byte) error {
	*o = OptionalBool{}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}

	var v bool
	if err := json.Unmarshal(b, &v); err != nil {
		return nil
	}

	o.Value = v
	o.Present = true
	return nil
}

type Effort struct {
	Level string
}

func (e *Effort) UnmarshalJSON(b []byte) error {
	*e = Effort{}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}

	var raw struct {
		Level string `json:"level"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil
	}

	e.Level = raw.Level
	return nil
}

type Thinking struct {
	Enabled OptionalBool
}

func (t *Thinking) UnmarshalJSON(b []byte) error {
	*t = Thinking{}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}

	var raw struct {
		Enabled OptionalBool `json:"enabled"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil
	}

	t.Enabled = raw.Enabled
	return nil
}

type ContextWindow struct {
	UsedPercentage    float64 `json:"used_percentage"`
	ContextWindowSize int64   `json:"context_window_size"`
	CurrentUsage      *CurrentUsage
}

type CurrentUsage struct {
	InputTokens              int64
	OutputTokens             int64
	CacheCreationInputTokens int64
	CacheReadInputTokens     int64
}

func (u *CurrentUsage) UnmarshalJSON(b []byte) error {
	*u = CurrentUsage{}
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return nil
	}

	var raw struct {
		InputTokens              tolerantInt64 `json:"input_tokens"`
		OutputTokens             tolerantInt64 `json:"output_tokens"`
		CacheCreationInputTokens tolerantInt64 `json:"cache_creation_input_tokens"`
		CacheReadInputTokens     tolerantInt64 `json:"cache_read_input_tokens"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil
	}

	u.InputTokens = int64(raw.InputTokens)
	u.OutputTokens = int64(raw.OutputTokens)
	u.CacheCreationInputTokens = int64(raw.CacheCreationInputTokens)
	u.CacheReadInputTokens = int64(raw.CacheReadInputTokens)
	return nil
}

func (c *ContextWindow) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		*c = ContextWindow{}
		return nil
	}

	var raw struct {
		UsedPercentage    float64       `json:"used_percentage"`
		ContextWindowSize tolerantInt64 `json:"context_window_size"`
		CurrentUsage      *CurrentUsage `json:"current_usage"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	c.UsedPercentage = raw.UsedPercentage
	c.ContextWindowSize = int64(raw.ContextWindowSize)
	c.CurrentUsage = raw.CurrentUsage
	return nil
}

type Cost struct {
	TotalCostUSD      float64 `json:"total_cost_usd"`
	TotalLinesAdded   int     `json:"total_lines_added"`
	TotalLinesRemoved int     `json:"total_lines_removed"`
	TotalDurationMs   int64   `json:"total_duration_ms"`
}

func (c *Cost) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		*c = Cost{}
		return nil
	}

	var raw struct {
		TotalCostUSD      float64       `json:"total_cost_usd"`
		TotalLinesAdded   int           `json:"total_lines_added"`
		TotalLinesRemoved int           `json:"total_lines_removed"`
		TotalDurationMs   tolerantInt64 `json:"total_duration_ms"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	c.TotalCostUSD = raw.TotalCostUSD
	c.TotalLinesAdded = raw.TotalLinesAdded
	c.TotalLinesRemoved = raw.TotalLinesRemoved
	c.TotalDurationMs = int64(raw.TotalDurationMs)
	return nil
}

// RateLimit represents a single rate limit entry.
// Present is true only when the JSON field was explicitly included.
// ResetsAt is 0 when the field is absent.
type RateLimit struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64
	Present        bool `json:"-"`
}

func (r *RateLimit) UnmarshalJSON(b []byte) error {
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		*r = RateLimit{}
		return nil
	}

	var raw struct {
		UsedPercentage float64       `json:"used_percentage"`
		ResetsAt       tolerantInt64 `json:"resets_at"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}

	r.UsedPercentage = raw.UsedPercentage
	r.ResetsAt = int64(raw.ResetsAt)
	r.Present = true
	return nil
}

// RateLimits holds the optional 5-hour and 7-day rate limit values.
type RateLimits struct {
	FiveHour RateLimit `json:"five_hour"`
	SevenDay RateLimit `json:"seven_day"`
}

// Payload is the top-level Claude Code statusLine JSON payload.
type Payload struct {
	// SessionID is the Claude Code session id; empty when absent or malformed.
	SessionID TolerantString `json:"session_id"`

	// TranscriptPath is the path of the session transcript; empty when absent
	// or malformed.
	TranscriptPath TolerantString `json:"transcript_path"`

	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`

	Effort   *Effort      `json:"effort"`
	Thinking *Thinking    `json:"thinking"`
	FastMode OptionalBool `json:"fast_mode"`

	ContextWindow ContextWindow `json:"context_window"`

	Cost Cost `json:"cost"`

	Workspace struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`

	Worktree struct {
		Branch string `json:"branch"`
		Name   string `json:"name"`
		Path   string `json:"path"`
	} `json:"worktree"`

	Agent struct {
		Name string `json:"name"`
	} `json:"agent"`

	RateLimits RateLimits `json:"rate_limits"`

	ExceedsTokens200k bool `json:"exceeds_200k_tokens"`
}

// ParsePayload reads and parses a Claude Code JSON payload from r.
// Returns an error if the input is empty or contains invalid JSON.
func ParsePayload(r io.Reader) (*Payload, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty input")
	}

	var p Payload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse JSON: %w", err)
	}

	return &p, nil
}
