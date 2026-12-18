package subtitles

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Transport is the shared plumbing every adapter uses: bounded timeout,
// retry with exponential backoff, a per-provider token bucket, a circuit
// breaker, and a body cap. It exists so an adapter only describes the wire
// format, and so the failure behaviour is identical for every provider.

const (
	breakerThreshold = 5
	breakerOpenFor   = 60 * time.Second
)

type transportConfig struct {
	provider      string
	baseURL       string // no trailing slash
	headers       map[string]string
	timeout       time.Duration
	attempts      int
	backoff       time.Duration
	maxBackoff    time.Duration
	bodyLimit     int64
	downloadHosts []string
	client        *http.Client
	now           func() time.Time
	ratePerSec    float64
	burst         int
}

type transport struct {
	cfg     transportConfig
	http    *http.Client
	limiter *bucket
	breaker *breaker
}

func newTransport(cfg transportConfig) *transport {
	if cfg.timeout <= 0 {
		cfg.timeout = 10 * time.Second
	}
	if cfg.attempts <= 0 {
		cfg.attempts = 3
	}
	if cfg.backoff <= 0 {
		cfg.backoff = 300 * time.Millisecond
	}
	if cfg.maxBackoff <= 0 {
		cfg.maxBackoff = 4 * time.Second
	}
	if cfg.bodyLimit <= 0 {
		cfg.bodyLimit = MaxSearchBytes
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.ratePerSec <= 0 {
		cfg.ratePerSec = 1
	}
	if cfg.burst <= 0 {
		cfg.burst = 2
	}
	client := cfg.client
	if client == nil {
		client = &http.Client{
			Timeout: cfg.timeout,
			// Redirects are resolved by the caller-selected allowlist only.
			// A provider answering 302 to an unvetted host must not be
			// followed, so the default client refuses redirects outright.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &transport{
		cfg:     cfg,
		http:    client,
		limiter: newBucket(cfg.ratePerSec, float64(cfg.burst)),
		breaker: &breaker{},
	}
}

// getJSON performs a GET and decodes a bounded JSON body into out.
func (t *transport) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	u := t.cfg.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return t.doJSON(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		return t.withHeaders(req), nil
	}, out)
}

// postJSON performs a POST with a JSON body and decodes a bounded JSON answer.
func (t *transport) postJSON(ctx context.Context, path string, payload, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("subtitles: encode %s request: %w", t.cfg.provider, err)
	}
	u := t.cfg.baseURL + path
	return t.doJSON(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return t.withHeaders(req), nil
	}, out)
}

// postJSONAuth is postJSON plus a bearer token, for providers that gate
// downloads behind a session.
func (t *transport) postJSONAuth(ctx context.Context, path string, payload any, token string, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("subtitles: encode %s request: %w", t.cfg.provider, err)
	}
	u := t.cfg.baseURL + path
	return t.doJSON(ctx, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		return t.withHeaders(req), nil
	}, out)
}

func (t *transport) doJSON(ctx context.Context, build func() (*http.Request, error), out any) error {
	if !t.breaker.allow(t.cfg.now()) {
		return t.el("request", 0, "breaker_open")
	}
	for attempt := 0; attempt < t.cfg.attempts; attempt++ {
		if err := t.limiter.wait(ctx); err != nil {
			return t.el("request", 0, "canceled")
		}
		req, err := build()
		if err != nil {
			return t.el("request", 0, "request")
		}
		resp, err := t.http.Do(req)
		if err != nil {
			t.breaker.failure(t.cfg.now())
			if attempt+1 < t.cfg.attempts {
				if !t.sleep(ctx, attempt, 0) {
					return t.el("request", 0, "canceled")
				}
				continue
			}
			return t.el("request", 0, "transport:"+redactError(err))
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if !retryable && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
			resp.Body.Close()
			return t.el("request", resp.StatusCode, codeForStatus(resp.StatusCode))
		}
		if retryable {
			retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
			resp.Body.Close()
			t.breaker.failure(t.cfg.now())
			if attempt+1 < t.cfg.attempts {
				if !t.sleep(ctx, attempt, retryAfter) {
					return t.el("request", resp.StatusCode, "canceled")
				}
				continue
			}
			return t.el("request", resp.StatusCode, codeForStatus(resp.StatusCode))
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, t.cfg.bodyLimit)).Decode(out)
		resp.Body.Close()
		if err != nil {
			t.breaker.failure(t.cfg.now())
			return t.el("decode", resp.StatusCode, "malformed_response")
		}
		t.breaker.success()
		return nil
	}
	return t.el("request", 0, "exhausted")
}

// fetch downloads one file from an allowlisted download host. It is separate
// from doJSON because the response is bytes, not JSON, and because the URL is
// provider-supplied: this is the SSRF boundary for subtitle downloads.
func (t *transport) fetch(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, t.el("download", 0, "unsafe_url")
	}
	if !hostAllowed(u, t.cfg.downloadHosts) {
		return nil, t.el("download", 0, "host_not_allowed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, t.el("download", 0, "request")
	}
	resp, err := t.http.Do(req)
	if err != nil {
		t.breaker.failure(t.cfg.now())
		return nil, t.el("download", 0, "transport:"+redactError(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, t.el("download", resp.StatusCode, "not_found")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, t.el("download", resp.StatusCode, codeForStatus(resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		t.breaker.failure(t.cfg.now())
		return nil, t.el("download", 0, "transport:"+redactError(err))
	}
	if int64(len(body)) > limit {
		return nil, t.el("download", 0, "body_too_large")
	}
	if len(body) == 0 {
		return nil, t.el("download", 0, "empty_body")
	}
	return body, nil
}

func (t *transport) withHeaders(req *http.Request) *http.Request {
	for k, v := range t.cfg.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	return req
}

func (t *transport) sleep(ctx context.Context, attempt int, retryAfter time.Duration) bool {
	d := retryAfter
	if d <= 0 {
		d = t.cfg.backoff << attempt
	}
	if d > t.cfg.maxBackoff {
		d = t.cfg.maxBackoff
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (t *transport) el(op string, status int, code string) *Error {
	if status == http.StatusNotFound {
		return &Error{Provider: t.cfg.provider, Op: op, Status: status, Code: "not_found"}
	}
	return &Error{Provider: t.cfg.provider, Op: op, Status: status, Code: code}
}

func (t *transport) Health() Health {
	h := t.breaker.snapshot()
	h.Provider = t.cfg.provider
	return h
}

func codeForStatus(status int) string {
	switch {
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		return "credentials_rejected"
	case status == http.StatusTooManyRequests:
		return "rate_limited"
	case status == http.StatusNotFound:
		return "not_found"
	case status >= 500:
		return "provider_unavailable"
	default:
		return "request_rejected"
	}
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := time.ParseDuration(v + "s"); err == nil && secs > 0 {
		return secs
	}
	if at, err := http.ParseTime(v); err == nil {
		if d := time.Until(at); d > 0 {
			return d
		}
	}
	return 0
}

// redactError strips the request URL from a transport error. http.Client
// embeds the full URL (including any query string, and therefore an API key
// or signature) in its error, and that string must not reach a log.
func redactError(err error) string {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err.Error()
	}
	return err.Error()
}

func hostAllowed(u *url.URL, allowed []string) bool {
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		if strings.EqualFold(u.Host, a) || strings.EqualFold(u.Hostname(), a) {
			return true
		}
	}
	return false
}

// bucket is a token bucket. It bounds how fast we hit a provider, which is a
// quota question as much as a politeness one: SubDL gives 2,000 requests per
// day, OpenSubtitles counts downloads.
type bucket struct {
	mu     sync.Mutex
	tokens float64
	burst  float64
	perSec float64
	last   time.Time
}

func newBucket(perSec, burst float64) *bucket {
	return &bucket{tokens: burst, burst: burst, perSec: perSec, last: time.Now()}
}

func (b *bucket) wait(ctx context.Context) error {
	for {
		b.mu.Lock()
		now := time.Now()
		elapsed := now.Sub(b.last).Seconds()
		b.last = now
		b.tokens = math.Min(b.burst, b.tokens+elapsed*b.perSec)
		if b.tokens >= 1 {
			b.tokens--
			b.mu.Unlock()
			return nil
		}
		need := time.Duration((1 - b.tokens) / b.perSec * float64(time.Second))
		b.mu.Unlock()
		timer := time.NewTimer(need)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// breaker stops hammering a provider that is down. After breakerThreshold
// consecutive failures it refuses calls for breakerOpenFor, then lets traffic
// through again; the next failure re-opens it.
type breaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
	lastErrAt time.Time
}

func (b *breaker) allow(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.openUntil.IsZero() || !now.Before(b.openUntil)
}

func (b *breaker) failure(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures++
	b.lastErrAt = now
	if b.failures >= breakerThreshold {
		b.openUntil = now.Add(breakerOpenFor)
		b.failures = 0
	}
}

func (b *breaker) success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = 0
	b.openUntil = time.Time{}
}

func (b *breaker) snapshot() Health {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Health{
		Open:                time.Now().Before(b.openUntil),
		ConsecutiveFailures: b.failures,
		OpenUntil:           b.openUntil,
		LastErrorAt:         b.lastErrAt,
	}
}
