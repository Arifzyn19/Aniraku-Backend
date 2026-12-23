package streaming

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

func TestProviderHealthStatesAndRecovery(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	snapshot := func() ProviderHealth {
		t.Helper()
		for _, h := range ProviderHealthSnapshot() {
			if h.Provider == "miruro" {
				return h
			}
		}
		t.Fatal("miruro missing from the snapshot")
		return ProviderHealth{}
	}

	if got := snapshot().State; got != "idle" {
		t.Fatalf("fresh provider state = %q, want idle", got)
	}

	// Three consecutive errors: degraded, then failing, and the ladder is
	// what drives the state, not the sample count.
	recordProviderResult("miruro", 0, errors.New("boom"), 10*time.Millisecond)
	if got := snapshot().State; got != "degraded" {
		t.Fatalf("after one error = %q, want degraded", got)
	}
	recordProviderResult("miruro", 0, context.DeadlineExceeded, 20*time.Millisecond)
	recordProviderResult("miruro", 0, errors.New("boom"), 20*time.Millisecond)
	h := snapshot()
	if h.State != "failing" || h.ConsecutiveFailures != 3 || h.Errors != 2 || h.Timeouts != 1 {
		t.Fatalf("after three failures = %+v", h)
	}

	// One success clears the failure streak and the state, but keeps the
	// history counters: recovery must be visible, not amnesiac.
	recordProviderResult("miruro", 2, nil, 5*time.Millisecond)
	h = snapshot()
	if h.State != "ready" || h.ConsecutiveFailures != 0 || h.Successes != 1 || h.Errors != 2 {
		t.Fatalf("after recovery = %+v", h)
	}
	if h.LastSuccess == "" || h.LastFailure == "" {
		t.Fatalf("timestamps not recorded: %+v", h)
	}
}

// TestEmptyAnswerDoesNotLookBroken: a narrow catalog answers "not here" with
// zero sources and no error. That must never trip the failure ladder, or a
// provider that simply lacks the title would be reported as dead.
func TestEmptyAnswerDoesNotLookBroken(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	for i := 0; i < 5; i++ {
		recordProviderResult("kaa", 0, nil, time.Millisecond)
	}
	for _, h := range ProviderHealthSnapshot() {
		if h.Provider != "kaa" {
			continue
		}
		if h.State != "ready" || h.ConsecutiveFailures != 0 || h.Empties != 5 {
			t.Fatalf("empty answers changed state: %+v", h)
		}
		if h.Errors != 0 || h.Timeouts != 0 {
			t.Fatalf("empty answers counted as failures: %+v", h)
		}
	}
}

// TestHealthSnapshotStaysBoundedToRegistry: unknown provider names in a
// record request must not be able to grow the map, and the snapshot always
// lists every registered family once, in registry order.
func TestHealthSnapshotStaysBoundedToRegistry(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	for i := 0; i < 100; i++ {
		recordProviderResult("bogus", 0, errors.New("boom"), time.Millisecond)
	}
	if n := len(providerHealthState.records); n != 1 {
		t.Fatalf("map holds %d records, want 1", n)
	}

	snap := ProviderHealthSnapshot()
	if len(snap) != len(providerPolicies) {
		t.Fatalf("snapshot has %d entries, want %d", len(snap), len(providerPolicies))
	}
	for i, p := range providerPolicies {
		if snap[i].Provider != p.ID {
			t.Fatalf("snapshot[%d] = %s, want %s", i, snap[i].Provider, p.ID)
		}
	}
}

// TestHealthHintNeverTouchesRankedProviders pins the promise that health is a
// tiebreak for unranked families only: a flapping ranked provider keeps its
// operator priority and can never be pushed below a lower-priority one.
func TestHealthHintNeverTouchesRankedProviders(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	healthy := core.Server{Provider: "miruro"}
	for i := 0; i < 5; i++ {
		recordProviderResult("miruro", 0, errors.New("boom"), time.Millisecond)
	}
	if got, want := serverVerdictRank(core.Server{Provider: "miruro"}), serverVerdictRank(healthy); got != want {
		t.Fatalf("ranked provider rank changed by health: %d, want %d", got, want)
	}

	// Unranked families still move among themselves.
	recordProviderResult("supaplay", 0, errors.New("boom"), time.Millisecond)
	if serverVerdictRank(core.Server{Provider: "supaplay"}) >= serverVerdictRank(core.Server{Provider: "zenbu"}) {
		t.Fatal("degraded unranked provider did not sort after a healthy one")
	}
}

// TestHealthRecordsExplicitResolves covers the dispatch path: an explicit
// provider request feeds the same numbers as the fan-out.
func TestHealthRecordsExplicitResolves(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	m := &Manager{log: zerolog.Nop()}
	policy := providerPolicy{
		ID: "fake",
		Try: func(*Manager, context.Context, int, int, string, string, string) (*core.StreamResult, error) {
			return nil, context.DeadlineExceeded
		},
	}
	if _, err := m.resolveWithHealth(context.Background(), policy, 1, 1, "sub", "", ""); err == nil {
		t.Fatal("expected the resolver error to propagate")
	}
	for _, h := range ProviderHealthSnapshot() {
		if h.Provider == "fake" {
			t.Fatal("test provider should not be registered")
		}
	}
	rec := providerHealthState.records["fake"]
	if rec.timeouts != 1 || rec.consecutiveFailures != 1 {
		t.Fatalf("explicit resolve not recorded: %+v", rec)
	}
}
