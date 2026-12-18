package subtitles

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Engine fans a query out to every provider, merges the answers, ranks them and
// keeps a bounded short-lived cache. It owns the policy; the adapters own the
// wire format.
//
// Cache policy is deliberately plain: search results only, never downloaded
// files, a fixed TTL and a hard entry cap. A subtitle file is stored in the
// object store (or not at all), never here.

const (
	DefaultCacheTTL = 6 * time.Hour
	DefaultCacheMax = 512
	// maxProviders bounds the fan-out. Two adapters exist; a stale config
	// cannot turn one search into an unbounded burst.
	maxProviders = 6
)

// Result is one aggregated answer. Failed lists providers that errored, with a
// reason code only: a partial answer is normal, and the caller needs to know
// whether "no Indonesian subtitle" means "nothing exists" or "one provider was
// down".
type Result struct {
	Candidates []Candidate
	Failed     []ProviderFailure
	Cached     bool
}

// ProviderFailure is a provider-level failure, safe to log and to surface.
type ProviderFailure struct {
	Provider string
	Code     string
}

type cacheEntry struct {
	result  Result
	expires time.Time
}

type Engine struct {
	providers []Provider

	mu      sync.Mutex
	entries map[string]cacheEntry
	order   []string
	ttl     time.Duration
	max     int

	now func() time.Time
}

// NewEngine builds an engine from the adapters that were actually configured.
// An empty list is allowed and simply returns no candidates; that is how a
// deployment without provider keys behaves.
func NewEngine(providers ...Provider) *Engine {
	if len(providers) > maxProviders {
		providers = providers[:maxProviders]
	}
	return &Engine{
		providers: providers,
		entries:   make(map[string]cacheEntry),
		ttl:       DefaultCacheTTL,
		max:       DefaultCacheMax,
		now:       time.Now,
	}
}

// Providers returns the configured adapters, for the admin health surface.
func (e *Engine) Providers() []Provider { return e.providers }

// Search queries all providers concurrently and returns the merged, ranked
// result. It never fails because one provider failed; check Result.Failed.
// It fails only when the context is done.
func (e *Engine) Search(ctx context.Context, q Query) (Result, error) {
	langs := q.LanguagesOrDefault()
	q.Languages = langs
	key := cacheKey(q, langs)

	if r, ok := e.lookup(key); ok {
		return r, nil
	}

	type providerAnswer struct {
		index int
		cands []Candidate
		err   error
	}
	answers := make([]providerAnswer, len(e.providers))
	var wg sync.WaitGroup
	for i, p := range e.providers {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			cands, err := p.Search(ctx, q)
			answers[i] = providerAnswer{index: i, cands: cands, err: err}
		}(i, p)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	merged := make([]Candidate, 0, 16)
	seen := make(map[string]struct{}, 16)
	res := Result{}
	for _, a := range answers {
		if a.err != nil {
			res.Failed = append(res.Failed, ProviderFailure{
				Provider: e.providers[a.index].Name(),
				Code:     failureCode(a.err),
			})
			continue
		}
		for _, c := range a.cands {
			k := c.Provider + "\x00" + c.ExternalID
			if _, dup := seen[k]; dup {
				continue
			}
			if !reconcile(q, &c) {
				continue
			}
			seen[k] = struct{}{}
			merged = append(merged, c)
		}
	}
	res.Candidates = Rank(merged, Preference{Language: langs[0]})
	e.store(key, res)

	// Returning a cached Result by value is safe only because no caller can
	// mutate our slices through it; callers get their own copy of the header.
	return res, nil
}

// Provider returns a configured adapter by name, so a handler can fetch the
// candidate it just ranked without holding an adapter reference itself.
func (e *Engine) Provider(name string) (Provider, bool) {
	for _, p := range e.providers {
		if p.Name() == name {
			return p, true
		}
	}
	return nil, false
}

// Health reports every adapter's breaker state.
func (e *Engine) Health() []Health {
	out := make([]Health, 0, len(e.providers))
	for _, p := range e.providers {
		out = append(out, p.Health())
	}
	return out
}

// Sweep drops expired cache entries without waiting for the next search. The
// handler janitor calls it so an idle process does not hold stale results.
func (e *Engine) Sweep() {
	now := e.now()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.entries) == 0 {
		return
	}
	for k, ent := range e.entries {
		if now.After(ent.expires) {
			delete(e.entries, k)
		}
	}
	kept := e.order[:0]
	for _, k := range e.order {
		if _, ok := e.entries[k]; ok {
			kept = append(kept, k)
		}
	}
	e.order = kept
}

// Invalidate drops the cached answers for one query, for when the caller knows
// the provider changed.
func (e *Engine) Invalidate(q Query) {
	e.mu.Lock()
	delete(e.entries, cacheKey(q, q.LanguagesOrDefault()))
	e.mu.Unlock()
}

func (e *Engine) lookup(key string) (Result, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ent, ok := e.entries[key]
	if !ok {
		return Result{}, false
	}
	if e.now().After(ent.expires) {
		delete(e.entries, key)
		e.dropOrder(key)
		return Result{}, false
	}
	r := ent.result
	r.Cached = true
	return r, true
}

func (e *Engine) store(key string, r Result) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, exists := e.entries[key]; !exists {
		e.order = append(e.order, key)
	}
	e.entries[key] = cacheEntry{result: r, expires: e.now().Add(e.ttl)}
	// Evict oldest first. Expired entries are cheapest to drop.
	for len(e.entries) > e.max && len(e.order) > 0 {
		oldest := e.order[0]
		e.order = e.order[1:]
		delete(e.entries, oldest)
	}
}

func (e *Engine) dropOrder(key string) {
	for i, k := range e.order {
		if k == key {
			e.order = append(e.order[:i], e.order[i+1:]...)
			return
		}
	}
}

// failureCode maps an adapter error to a stable reason code. Any other error is
// "failed": the message is not copied, because a provider error may embed a URL.
func failureCode(err error) string {
	if e, ok := err.(*Error); ok && e.Code != "" {
		return e.Code
	}
	return "failed"
}

// cacheKey is a canonical, order-independent description of a query. Titles are
// joined with a separator that cannot appear in a title, so two queries cannot
// collide by concatenation.
func cacheKey(q Query, langs []string) string {
	titles := make([]string, len(q.Titles))
	copy(titles, q.Titles)
	sort.Strings(titles)
	parts := []string{
		"a" + strconv.Itoa(q.AniListID),
		"m" + strconv.Itoa(q.MALID),
		"t" + strconv.Itoa(q.TMDBID),
		"i" + q.IMDbID,
		"s" + strconv.Itoa(q.Season),
		"e" + strconv.Itoa(q.Episode),
		"r" + q.Release,
		"l" + strings.Join(langs, ","),
		"n" + strings.Join(titles, "\x1f"),
	}
	return strings.Join(parts, "\x1e")
}
