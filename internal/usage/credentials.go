package usage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

const (
	maxCredentialsSize = 1 << 20
	maxTokenLength     = 4096
	requiredScope      = "user:profile"
	// Smaller expiresAt values are seconds, larger ones are milliseconds.
	minMillisecondTime = 1e11
)

// credentials is the part of .credentials.json that a lookup needs.
// It must never be printed or stored: it holds the token.
type credentials struct {
	token     string  // "" when nobody is logged in
	expiresAt float64 // as found in the file; 0 when unknown
	scopes    []string
	identity  string // fingerprint of the account, safe to store
}

// oauthFields lists every field this package uses. All other content of the
// file, such as the tokens of MCP servers, is dropped by the decoder.
type oauthFields struct {
	AccessToken      lenient[string]   `json:"accessToken"`
	ExpiresAt        lenient[float64]  `json:"expiresAt"`
	Scopes           lenient[[]string] `json:"scopes"`
	SubscriptionType lenient[string]   `json:"subscriptionType"`
	RateLimitTier    lenient[string]   `json:"rateLimitTier"`
	OrganizationUUID lenient[string]   `json:"organizationUuid"`
	AccountUUID      lenient[string]   `json:"accountUuid"`
}

// notLoggedIn is the identity of a valid file without a token. It differs
// from the fingerprint of every account, so logging out drops the old
// account's numbers and logging in counts as an account change.
var notLoggedIn = shortHash("not logged in")

// parseCredentials decodes a credentials file. It reports false when the
// content is not a JSON object: Claude Code may be writing the file just now.
func parseCredentials(data []byte) (credentials, bool) {
	var file struct {
		OAuth lenient[oauthFields] `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return credentials{}, false
	}
	o := file.OAuth.value
	if o.AccessToken.value == "" {
		return credentials{identity: notLoggedIn}, true
	}
	return credentials{
		token:     o.AccessToken.value,
		expiresAt: o.ExpiresAt.value,
		scopes:    o.Scopes.value,
		identity: fingerprint(o.OrganizationUUID.value, o.AccountUUID.value,
			o.SubscriptionType.value, o.RateLimitTier.value),
	}, true
}

// fingerprint hashes the parts with a separator, so text cannot move from
// one part to the next without changing the result.
func fingerprint(parts ...string) string {
	return shortHash(strings.Join(parts, "\x00"))
}

// shortHash returns the first 16 bytes of the SHA-256 of s in hex.
func shortHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

// validIdentity reports whether s looks like a fingerprint.
func validIdentity(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 16
}

// usable reports whether the token may be sent at the given time.
func (c credentials) usable(now time.Time) bool {
	if c.token == "" || len(c.token) > maxTokenLength {
		return false
	}
	for i := 0; i < len(c.token); i++ {
		if c.token[i] < 0x21 || c.token[i] > 0x7e {
			return false
		}
	}
	if c.expired(now) {
		return false
	}
	return len(c.scopes) == 0 || slices.Contains(c.scopes, requiredScope)
}

func (c credentials) expired(now time.Time) bool {
	if c.expiresAt == 0 {
		return false
	}
	ms := c.expiresAt
	if ms < minMillisecondTime {
		ms *= 1000
	}
	return ms <= float64(now.UnixMilli())
}
