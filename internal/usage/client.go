package usage

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	usageEndpoint   = "https://api.anthropic.com/api/oauth/usage"
	oauthBeta       = "oauth-2025-04-20"
	requestTimeout  = 2 * time.Second
	maxResponseSize = 256 << 10

	attemptInterval = 5 * time.Minute
	minRateBackoff  = 15 * time.Minute
	maxRateBackoff  = 60 * time.Minute

	// How long after saving a long backoff to check that it is still there.
	settleDelay = 100 * time.Millisecond
)

// newHTTPClient returns a client that keeps the token on one host and out of
// debug output: it follows no redirect and speaks only HTTP/1.1. With
// GODEBUG=http2debug, Go's HTTP/2 code prints request headers to stderr.
func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DisableKeepAlives: true,
			TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
		},
	}
}

// fetchResult is the outcome of one request.
type fetchResult struct {
	limits  limits
	problem string        // "" on success, otherwise a fixed warning class
	backoff time.Duration // time until the next attempt
}

// fetch sends one request. Errors are reduced to fixed classes here, so no
// error text, which could quote a header or a URL, gets any further.
func (c *Client) fetch(token string, now time.Time) fetchResult {
	failed := func(problem string) fetchResult {
		return fetchResult{problem: problem, backoff: attemptInterval}
	}
	req, err := http.NewRequest(http.MethodGet, c.endpoint, nil)
	if err != nil {
		return failed("network error")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", oauthBeta)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return failed(transportProblem(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		result := failed(fmt.Sprintf("HTTP %d", resp.StatusCode))
		if resp.StatusCode == http.StatusTooManyRequests {
			result.backoff = rateBackoff(resp.Header.Get("Retry-After"), now)
		}
		return result
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize+1))
	if err != nil {
		return failed(transportProblem(err))
	}
	if len(body) > maxResponseSize {
		return failed("bad response")
	}
	parsed, ok := parseResponse(body)
	if !ok {
		return failed("bad response")
	}
	return fetchResult{limits: parsed, backoff: attemptInterval}
}

func transportProblem(err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	return "network error"
}

// rateBackoff turns a Retry-After value, in seconds or as an HTTP date, into
// a wait between minRateBackoff and maxRateBackoff.
func rateBackoff(retryAfter string, now time.Time) time.Duration {
	wait := minRateBackoff
	if seconds, err := strconv.ParseInt(strings.TrimSpace(retryAfter), 10, 64); err == nil {
		// Bound the seconds first: a large value would overflow a Duration.
		wait = time.Duration(min(max(seconds, 0), int64(maxRateBackoff/time.Second))) * time.Second
	} else if at, err := http.ParseTime(retryAfter); err == nil {
		wait = at.Sub(now)
	}
	return min(max(wait, minRateBackoff), maxRateBackoff)
}
