package streaming

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Per-provider health signals: what actually happened, aggregated, bounded by
// the registry itself (one record per family, no per-request keys). No URLs,
// titles, tokens or user identifiers are stored, so the snapshot is safe to
// expose to admins and to logs.
//
// Health is an ordering hint and a diagnostic. It never filters a provider
// out: one flapping collector cannot hide a working source, and the operator
// order still wins for every ranked family.

type healthOutcome int

const (
	outcomeSuccess healthOutcome = iota
	outcomeEmpty                 // answered, nothing playable
	outcomeTimeout               // hit its deadline
	outcomeError                 // transport/upstream error
)

type providerHealthRecord struct {
	samples             int
	successes           int
	empties             int
	timeouts            int
	errors              int
	consecutiveFailures int // timeouts + errors, reset by a success
	lastSuccess         time.Time
	lastFailure         time.Time
	latencyEWMAms       int
}

// providerHealthRegistry is keyed by provider family ID, so it cannot grow
// with traffic. Guarded by a mutex: recording is two map lookups and a few
// ints, far below the cost of the upstream call it describes.
type providerHealthRegistry struct {
	mu      sync.Mutex
	records map[string]providerHealthRecord
}

var providerHealthState = &providerHealthRegistry{records: map[string]providerHealthRecord{}}

// degradedAfter is the consecutive-failure count where a provider is reported
// degraded, and failingAfter where it is called failing. Same ladder the
// collector-level outage breakers use.
const (
	degradedAfter = 1
	failingAfter  = 3
)

// latencyEWMAAlpha weights the newest sample. 0.2 keeps one slow burst from
// dominating the number while still showing a real trend.
const latencyEWMAAlpha = 0.2

func (r *providerHealthRegistry) record(provider string, outcome healthOutcome, latency time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec := r.records[provider]
	rec.samples++
	ms := int(latency.Milliseconds())
	if rec.latencyEWMAms == 0 {
		rec.latencyEWMAms = ms
	} else {
		rec.latencyEWMAms = int(float64(rec.latencyEWMAms)*(1-latencyEWMAAlpha) + float64(ms)*latencyEWMAAlpha)
	}
	switch outcome {
	case outcomeSuccess:
		rec.successes++
		rec.consecutiveFailures = 0
		rec.lastSuccess = time.Now()
	case outcomeEmpty:
		// An empty answer says "not here", not "broken": it must not trip the
		// failure ladder or a provider with a narrow catalog would look dead.
		rec.empties++
	case outcomeTimeout:
		rec.timeouts++
		rec.consecutiveFailures++
		rec.lastFailure = time.Now()
	case outcomeError:
		rec.errors++
		rec.consecutiveFailures++
		rec.lastFailure = time.Now()
	}
	r.records[provider] = rec
}

// recordProviderResult is the one entry point used by collectors and explicit
// resolution so both feed the same numbers.
func recordProviderResult(provider string, resultLen int, err error, latency time.Duration) {
	switch {
	case err != nil:
		if errors.Is(err, context.DeadlineExceeded) {
			providerHealthState.record(provider, outcomeTimeout, latency)
			return
		}
		providerHealthState.record(provider, outcomeError, latency)
	case resultLen == 0:
		providerHealthState.record(provider, outcomeEmpty, latency)
	default:
		providerHealthState.record(provider, outcomeSuccess, latency)
	}
}

// ProviderHealth is the safe, aggregate view of one provider.
type ProviderHealth struct {
	Provider            string `json:"provider"`
	State               string `json:"state"` // idle | ready | degraded | failing
	Samples             int    `json:"samples"`
	Successes           int    `json:"successes"`
	Empties             int    `json:"empties"`
	Timeouts            int    `json:"timeouts"`
	Errors              int    `json:"errors"`
	ConsecutiveFailures int    `json:"consecutive_failures"`
	LatencyMS           int    `json:"latency_ms"`
	LastSuccess         string `json:"last_success,omitempty"`
	LastFailure         string `json:"last_failure,omitempty"`
}

func healthState(rec providerHealthRecord) string {
	switch {
	case rec.samples == 0:
		return "idle"
	case rec.consecutiveFailures >= failingAfter:
		return "failing"
	case rec.consecutiveFailures >= degradedAfter:
		return "degraded"
	default:
		return "ready"
	}
}

// ProviderHealthSnapshot returns one entry per registered provider, in
// registry order, whether or not it has been exercised yet.
func ProviderHealthSnapshot() []ProviderHealth {
	providerHealthState.mu.Lock()
	defer providerHealthState.mu.Unlock()
	out := make([]ProviderHealth, 0, len(providerPolicies))
	for _, p := range providerPolicies {
		rec := providerHealthState.records[p.ID]
		h := ProviderHealth{
			Provider:            p.ID,
			State:               healthState(rec),
			Samples:             rec.samples,
			Successes:           rec.successes,
			Empties:             rec.empties,
			Timeouts:            rec.timeouts,
			Errors:              rec.errors,
			ConsecutiveFailures: rec.consecutiveFailures,
			LatencyMS:           rec.latencyEWMAms,
		}
		if !rec.lastSuccess.IsZero() {
			h.LastSuccess = rec.lastSuccess.UTC().Format(time.RFC3339)
		}
		if !rec.lastFailure.IsZero() {
			h.LastFailure = rec.lastFailure.UTC().Format(time.RFC3339)
		}
		out = append(out, h)
	}
	return out
}

// resetProviderHealth clears the registry. Tests only.
func resetProviderHealth() {
	providerHealthState.mu.Lock()
	providerHealthState.records = map[string]providerHealthRecord{}
	providerHealthState.mu.Unlock()
}

// healthHint is the ordering tiebreak for providers that carry no operator
// priority: 0 while ready, -1/-2/-3 when degraded. It only ever reorders
// unranked families among themselves (see serverVerdictRank), so a flapping
// provider can never be pushed below a ranked one, and a healthy provider is
// never hidden.
func healthHint(provider string) int {
	providerHealthState.mu.Lock()
	defer providerHealthState.mu.Unlock()
	rec, ok := providerHealthState.records[provider]
	if !ok || rec.consecutiveFailures == 0 {
		return 0
	}
	if rec.consecutiveFailures > 3 {
		return -3
	}
	return -rec.consecutiveFailures
}
