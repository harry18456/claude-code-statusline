package usage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// testNow is the clock of every test that does not need another one.
var testNow = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

const testToken = "sentinel-token-4f1d2c"

// credFields returns a usable claudeAiOauth object.
func credFields() map[string]any {
	return map[string]any{
		"accessToken":      testToken,
		"refreshToken":     "sentinel-refresh",
		"expiresAt":        testNow.Add(48 * time.Hour).UnixMilli(),
		"scopes":           []string{"user:inference", "user:profile"},
		"subscriptionType": "max",
		"rateLimitTier":    "tier-a",
		"organizationUuid": "org-uuid-1",
		"accountUuid":      "account-uuid-1",
	}
}

// credJSON renders a credentials file; edit may change the oauth object.
func credJSON(t *testing.T, edit func(map[string]any)) []byte {
	t.Helper()
	fields := credFields()
	if edit != nil {
		edit(fields)
	}
	data, err := json.Marshal(map[string]any{"claudeAiOauth": fields})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseCredentialsRejects(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{"empty file", ""},
		{"half-written file", `{"claudeAiOauth":{"accessToken":"x"`},
		{"array", `[]`},
		{"string", `"text"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := parseCredentials([]byte(tt.data)); ok {
				t.Fatal("parseCredentials() accepted unusable content")
			}
		})
	}
}

// A valid file without a token means that nobody is logged in. It must not
// pass for any account, not even for the one whose ids are still in the file.
func TestParseCredentialsWithoutLogin(t *testing.T) {
	account, ok := parseCredentials([]byte(`{"claudeAiOauth":{"accessToken":"t"}}`))
	if !ok {
		t.Fatal("parseCredentials() rejected a file with only a token")
	}
	tests := []struct {
		name string
		data string
	}{
		{"null", `null`},
		{"empty object", `{}`},
		{"only MCP tokens", `{"mcpOAuth":{"server":{"accessToken":"other"}}}`},
		{"oauth null", `{"claudeAiOauth":null}`},
		{"oauth of another type", `{"claudeAiOauth":"text"}`},
		{"ids but no token", `{"claudeAiOauth":{"organizationUuid":"o","accountUuid":"a"}}`},
		{"empty token", `{"claudeAiOauth":{"accessToken":""}}`},
		{"token of another type", `{"claudeAiOauth":{"accessToken":42}}`},
	}
	first := ""
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseCredentials([]byte(tt.data))
			if !ok || got.token != "" || got.usable(testNow) {
				t.Fatalf("parseCredentials() ok = %v, token empty = %v, usable = %v; want an unusable login",
					ok, got.token == "", got.usable(testNow))
			}
			if first == "" {
				first = got.identity
			}
			if !validIdentity(got.identity) || got.identity != first || got.identity == account.identity {
				t.Fatalf("identity = %q, want one fixed value that no account has", got.identity)
			}
		})
	}
}

func TestCredentialsUsable(t *testing.T) {
	set := func(key string, value any) func(map[string]any) {
		return func(m map[string]any) { m[key] = value }
	}
	drop := func(key string) func(map[string]any) {
		return func(m map[string]any) { delete(m, key) }
	}
	tests := []struct {
		name string
		edit func(map[string]any)
		want bool
	}{
		{"complete", nil, true},
		{"token with a space", set("accessToken", "a b"), false},
		{"token with a control byte", set("accessToken", "a\nb"), false},
		{"token with DEL", set("accessToken", "a\x7fb"), false},
		{"token with a non-ASCII letter", set("accessToken", "aéb"), false},
		{"token at both ends of the byte range", set("accessToken", "!~"), true},
		{"token of 4096 bytes", set("accessToken", strings.Repeat("a", 4096)), true},
		{"token of 4097 bytes", set("accessToken", strings.Repeat("a", 4097)), false},
		{"expired", set("expiresAt", testNow.Add(-time.Second).UnixMilli()), false},
		{"expires now", set("expiresAt", testNow.UnixMilli()), false},
		{"expiresAt missing", drop("expiresAt"), true},
		{"expiresAt zero", set("expiresAt", 0), true},
		{"expiresAt null", set("expiresAt", nil), true},
		{"expiresAt in seconds, later", set("expiresAt", testNow.Add(time.Hour).Unix()), true},
		{"expiresAt in seconds, past", set("expiresAt", testNow.Add(-time.Hour).Unix()), false},
		{"expiresAt is text", set("expiresAt", "soon"), true},
		{"scopes missing", drop("scopes"), true},
		{"scopes is text", set("scopes", "user:inference"), true},
		{"scopes empty", set("scopes", []string{}), true},
		{"scopes without user:profile", set("scopes", []string{"user:inference"}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cred, ok := parseCredentials(credJSON(t, tt.edit))
			if !ok {
				t.Fatal("parseCredentials() failed")
			}
			if got := cred.usable(testNow); got != tt.want {
				t.Fatalf("usable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseCredentialsWithLargeMCPObject(t *testing.T) {
	servers := map[string]any{}
	for i := 0; i < 60; i++ {
		servers[strings.Repeat("s", i+1)] = map[string]string{"accessToken": strings.Repeat("m", 500)}
	}
	data, err := json.Marshal(map[string]any{"mcpOAuth": servers, "claudeAiOauth": credFields()})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 30_000 {
		t.Fatalf("test file is only %d bytes", len(data))
	}
	cred, ok := parseCredentials(data)
	if !ok || cred.token != testToken || !cred.usable(testNow) {
		t.Fatal("a large credentials file was not usable")
	}
}

func TestCredentialsIdentity(t *testing.T) {
	parse := func(edit func(map[string]any)) credentials {
		cred, ok := parseCredentials(credJSON(t, edit))
		if !ok {
			t.Fatal("parseCredentials() failed")
		}
		return cred
	}
	base := parse(nil)
	if !validIdentity(base.identity) {
		t.Fatalf("identity %q is not 32 hex digits", base.identity)
	}
	if strings.Contains(base.identity, "uuid") {
		t.Fatal("identity holds a raw id")
	}
	refreshed := parse(func(m map[string]any) { m["accessToken"] = "new"; m["expiresAt"] = 1; m["scopes"] = nil })
	if refreshed.identity != base.identity {
		t.Fatal("a token refresh changed the identity")
	}
	for _, field := range []string{"organizationUuid", "accountUuid", "subscriptionType", "rateLimitTier"} {
		if parse(func(m map[string]any) { m[field] = "other" }).identity == base.identity {
			t.Errorf("changing %s kept the identity", field)
		}
	}
	// Moving text across a field border must not collide.
	a := parse(func(m map[string]any) { m["organizationUuid"] = "ab"; m["accountUuid"] = "c" })
	b := parse(func(m map[string]any) { m["organizationUuid"] = "a"; m["accountUuid"] = "bc" })
	if a.identity == b.identity {
		t.Error("identity ignores field borders")
	}
}
