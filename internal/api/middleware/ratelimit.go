package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"
)

type visitor struct {
	tokens   int
	lastSeen time.Time
}

type RateLimiter struct {
	mu          sync.Mutex
	visitors    map[string]*visitor
	rate        int           // tokens per interval
	burst       int           // max tokens
	interval    time.Duration // refill interval
	maxVisitors int
	stop        chan struct{}
	stopped     bool
	children    []*RateLimiter
}

func NewRateLimiter(rate, burst int, interval time.Duration) *RateLimiter {
	rl := &RateLimiter{
		visitors:    make(map[string]*visitor),
		rate:        rate,
		burst:       burst,
		interval:    interval,
		maxVisitors: 10000,
		stop:        make(chan struct{}),
	}
	go rl.cleanup()
	return rl
}

// AlsoStop ties another limiter's lifetime to this one, so the single Stop
// call on shutdown covers every limiter the router created.
func (rl *RateLimiter) AlsoStop(child *RateLimiter) {
	rl.mu.Lock()
	rl.children = append(rl.children, child)
	rl.mu.Unlock()
}

// Stop halts the background cleanup goroutine. Call on server shutdown to
// avoid leaking a goroutine on every restart.
func (rl *RateLimiter) Stop() {
	rl.mu.Lock()
	if rl.stopped {
		rl.mu.Unlock()
		return
	}
	rl.stopped = true
	close(rl.stop)
	children := rl.children
	rl.children = nil
	rl.mu.Unlock()
	for _, c := range children {
		c.Stop()
	}
}

func (rl *RateLimiter) cleanup() {
	for {
		select {
		case <-rl.stop:
			return
		case <-time.After(10 * time.Minute):
		}
		rl.mu.Lock()
		stale := make([]string, 0)
		for ip, v := range rl.visitors {
			if time.Since(v.lastSeen) > 10*time.Minute {
				stale = append(stale, ip)
			}
		}
		rl.mu.Unlock()
		if len(stale) > 0 {
			rl.mu.Lock()
			for _, ip := range stale {
				delete(rl.visitors, ip)
			}
			rl.mu.Unlock()
		}
	}
}

func (rl *RateLimiter) allow(ip string) bool {
	return rl.allowN(ip, 1)
}

// allowN spends n tokens from the key's bucket. n > burst is clamped to the
// burst so an expensive call can never lock the key out forever.
func (rl *RateLimiter) allowN(key string, n int) bool {
	if n < 1 {
		n = 1
	}
	rl.mu.Lock()
	defer rl.mu.Unlock()

	v, exists := rl.visitors[key]
	now := time.Now()

	if !exists {
		if len(rl.visitors) >= rl.maxVisitors {
			var oldestIP string
			var oldest time.Time
			first := true
			for k, v := range rl.visitors {
				if first || v.lastSeen.Before(oldest) {
					oldestIP = k
					oldest = v.lastSeen
					first = false
				}
			}
			if oldestIP != "" {
				delete(rl.visitors, oldestIP)
			}
		}
		tokens := rl.burst - n
		if tokens < 0 {
			tokens = 0
		}
		rl.visitors[key] = &visitor{tokens: tokens, lastSeen: now}
		return true
	}

	elapsed := now.Sub(v.lastSeen)
	refill := int(elapsed / rl.interval)
	if refill > 0 {
		v.tokens += refill * rl.rate
		if v.tokens > rl.burst {
			v.tokens = rl.burst
		}
		v.lastSeen = now
	}

	if v.tokens >= n {
		v.tokens -= n
		return true
	}
	return false
}

// Middleware limits every request by client IP.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return rl.MiddlewareBy(nil)(next)
}

// MiddlewareBy limits by the key derive returns for a request (the
// authenticated user ID on account routes, so one user cannot spend another's
// budget and a shared NAT IP is not one bucket). A nil derive, or an empty
// key, falls back to the client IP exactly as Middleware did.
func (rl *RateLimiter) MiddlewareBy(derive func(*http.Request) string) func(http.Handler) http.Handler {
	return rl.MiddlewareByCost(derive, 1)
}

// MiddlewareByCost is MiddlewareBy where each request spends cost tokens, for
// expensive operations (import/export/sync) that should exhaust a user's
// budget faster than a cheap read.
func (rl *RateLimiter) MiddlewareByCost(derive func(*http.Request) string, cost int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := ""
			if derive != nil {
				key = derive(r)
			}
			if key == "" {
				host, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil {
					host = r.RemoteAddr
				}
				key = host
			}
			if !rl.allowN(key, cost) {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
