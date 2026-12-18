package v1

import (
	"sync"
	"time"
)

// subtitleQuota bounds how many subtitle downloads one account can trigger.
// The provider quota is per provider account, not per user, so without this a
// single client can burn the whole day's allowance for everyone.
//
// Fixed window, not sliding: a user gets N downloads per window, reset at the
// window boundary. Crude, but it is one integer per user and it cannot be
// gamed into unbounded memory.
type subtitleQuota struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]quotaEntry
}

type quotaEntry struct {
	used    int
	resetAt time.Time
}

// maxQuotaEntries caps the map so a flood of distinct user ids cannot grow it.
// Expired entries are swept first; only then does the oldest get dropped.
const maxQuotaEntries = 4096

func newSubtitleQuota(limit int, window time.Duration) *subtitleQuota {
	if limit <= 0 {
		limit = 30
	}
	if window <= 0 {
		window = time.Hour
	}
	return &subtitleQuota{limit: limit, window: window, entries: make(map[string]quotaEntry)}
}

// allow consumes one download for key and reports whether it was permitted,
// along with the time until the window resets.
func (q *subtitleQuota) allow(key string, now time.Time) (bool, time.Duration) {
	if q == nil {
		return true, 0
	}
	if key == "" {
		key = "anonymous"
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	e, ok := q.entries[key]
	if !ok || !now.Before(e.resetAt) {
		if len(q.entries) >= maxQuotaEntries {
			q.sweepLocked(now)
			if len(q.entries) >= maxQuotaEntries {
				// Still full: drop one arbitrary entry. Bounded memory
				// matters more than perfect fairness for a stranger we
				// have never granted a download.
				for k := range q.entries {
					delete(q.entries, k)
					break
				}
			}
		}
		e = quotaEntry{resetAt: now.Add(q.window)}
	}
	if e.used >= q.limit {
		q.entries[key] = e
		return false, e.resetAt.Sub(now)
	}
	e.used++
	q.entries[key] = e
	return true, e.resetAt.Sub(now)
}

// sweep drops expired entries. Called from the handler janitor.
func (q *subtitleQuota) sweep(now time.Time) {
	if q == nil {
		return
	}
	q.mu.Lock()
	q.sweepLocked(now)
	q.mu.Unlock()
}

func (q *subtitleQuota) sweepLocked(now time.Time) {
	for k, e := range q.entries {
		if !now.Before(e.resetAt) {
			delete(q.entries, k)
		}
	}
}
