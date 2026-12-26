// Package canvas is a thin, typed HTTP client for the Canvas LMS REST API (as
// Instructure-hosted or self-hosted). It knows how to authenticate
// with a personal access token, follow Canvas's Link-header pagination, and back
// off on rate limiting. It holds no business logic and performs no mapping into
// Fortis domain types — callers get DTOs that mirror the Canvas JSON, and the
// lms module turns those into academia documents.
package canvas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors let callers distinguish auth problems (fatal — bad token)
// from rate limiting (transient) from everything else.
var (
	ErrUnauthorized = errors.New("canvas: unauthorized (bad or expired token)")
	ErrRateLimited  = errors.New("canvas: rate limited")
	ErrCanvas       = errors.New("canvas: request failed")
)

// defaultBaseURL is the public Canvas host.
const defaultBaseURL = "https://canvas.instructure.com"

// rateLimitRetries is how many times do() retries a rate-limited request before
// giving up with ErrRateLimited.
const rateLimitRetries = 3

// Client talks to one Canvas instance with one personal access token.
type Client struct {
	baseURL  string
	baseHost string // host of baseURL; every request (incl. followed Link pages) must match it
	token    string
	http     *http.Client
	// sleep and now are injectable so tests can drive the rate-limit backoff
	// without real wall-clock delays.
	sleep func(time.Duration)
}

// Option customises a Client.
type Option func(*Client)

// WithHTTPClient overrides the underlying *http.Client (e.g. an httptest one).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithSleeper overrides the backoff sleeper (tests pass a no-op recorder).
func WithSleeper(s func(time.Duration)) Option { return func(c *Client) { c.sleep = s } }

// New builds a Client. An empty baseURL falls back to canvas.instructure.com. The token
// is the operator's Canvas personal access token.
func New(baseURL, token string, opts ...Option) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}
	baseHost := ""
	if u, err := url.Parse(baseURL); err == nil {
		baseHost = u.Host
	}
	c := &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		baseHost: baseHost,
		token:    token,
		http:     &http.Client{Timeout: 30 * time.Second},
		sleep:    time.Sleep,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// do issues one request against path (which already includes /api/v1/…) with
// the given query, retrying on rate limiting. It returns the response for the
// caller to drain, or a sentinel error. The caller must Close the body.
func (c *Client) do(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	full := c.baseURL + path
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	return c.doURL(ctx, full)
}

// doURL issues a request to an absolute URL (used for both first requests and
// Link-header "next" pages, which Canvas returns as fully-formed URLs).
func (c *Client) doURL(ctx context.Context, fullURL string) (*http.Response, error) {
	// SSRF / token-leak guard: we attach the Bearer token to this request, and
	// paginated URLs come from Canvas's own Link header. A malicious or MITM'd
	// response could point rel="next" at an attacker/metadata host; refuse to
	// send the token anywhere but the configured Canvas host, over http(s) only.
	if u, err := url.Parse(fullURL); err != nil {
		return nil, fmt.Errorf("%w: bad url", ErrCanvas)
	} else if s := strings.ToLower(u.Scheme); s != "http" && s != "https" {
		return nil, fmt.Errorf("%w: refusing non-http(s) url", ErrCanvas)
	} else if c.baseHost != "" && u.Host != c.baseHost {
		return nil, fmt.Errorf("%w: refusing cross-host request to %q", ErrCanvas, u.Host)
	}

	var lastErr error
	for attempt := 0; attempt <= rateLimitRetries; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return nil, fmt.Errorf("%w: build request: %v", ErrCanvas, err)
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")

		resp, err := c.http.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrCanvas, err)
		}

		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			drain(resp)
			return nil, ErrUnauthorized
		case resp.StatusCode == http.StatusForbidden && isRateLimit(resp), resp.StatusCode == http.StatusTooManyRequests:
			drain(resp)
			lastErr = ErrRateLimited
			// Exponential-ish backoff: 1s, 2s, 4s.
			c.sleep(time.Duration(1<<attempt) * time.Second)
			continue
		case resp.StatusCode >= 400:
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			resp.Body.Close()
			return nil, fmt.Errorf("%w: status %d: %s", ErrCanvas, resp.StatusCode, strings.TrimSpace(string(body)))
		}

		// Proactive backoff: if the remaining bucket is nearly empty, slow down
		// before the next call so we don't trip the 403 above.
		if rem, ok := remainingBucket(resp); ok && rem < 50 {
			c.sleep(500 * time.Millisecond)
		}
		return resp, nil
	}
	if lastErr == nil {
		lastErr = ErrRateLimited
	}
	return nil, lastErr
}

// isRateLimit reports whether a 403 is Canvas's "Rate Limit Exceeded" (vs. a
// genuine permission denial, which should surface as ErrCanvas).
func isRateLimit(resp *http.Response) bool {
	// Canvas sets X-Rate-Limit-Remaining on throttle responses and the body is
	// the literal string "403 Forbidden (Rate Limit Exceeded)".
	if _, ok := remainingBucket(resp); ok {
		return true
	}
	return false
}

// remainingBucket reads the X-Rate-Limit-Remaining header if present.
func remainingBucket(resp *http.Response) (float64, bool) {
	h := resp.Header.Get("X-Rate-Limit-Remaining")
	if h == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(h, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	resp.Body.Close()
}

// getOne fetches a single JSON object into dest.
func getOne[T any](ctx context.Context, c *Client, path string, query url.Values) (T, error) {
	var dest T
	resp, err := c.do(ctx, path, query)
	if err != nil {
		return dest, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&dest); err != nil {
		return dest, fmt.Errorf("%w: decode: %v", ErrCanvas, err)
	}
	return dest, nil
}
