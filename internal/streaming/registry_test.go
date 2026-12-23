package streaming

import (
	"strings"
	"testing"
)

// TestRegistryIsValid guards the shipped table itself: duplicate IDs, a
// double-booked alias or two providers claiming one priority must fail the
// suite, not production.
func TestRegistryIsValid(t *testing.T) {
	if err := validateProviderPolicies(providerPolicies); err != nil {
		t.Fatalf("registry invalid: %v", err)
	}
}

func TestValidateProviderPoliciesRejectsBrokenTables(t *testing.T) {
	ok := providerPolicy{
		ContractVersion: providerContractVersion,
		ID:              "good", Collect: (*Manager).collectMiruroServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryMiruro),
	}
	cases := []struct {
		name     string
		policies []providerPolicy
		want     string
	}{
		{"empty id", []providerPolicy{{}}, "no ID"},
		{"uppercase id", []providerPolicy{{ID: "Good"}}, "lowercase"},
		{"duplicate id", []providerPolicy{ok, ok}, "duplicate provider ID"},
		{"alias collides with id", []providerPolicy{ok, {ID: "other", Aliases: []string{"good"}}}, "registered by both"},
		{"duplicate alias", []providerPolicy{ok, {ID: "other", Aliases: []string{"good"}}}, "registered by both"},
		{"empty alias", []providerPolicy{{ID: "x", Aliases: []string{""}}}, "empty alias"},
		{"duplicate play order", []providerPolicy{
			{ID: "a", PlayOrder: 10}, {ID: "b", PlayOrder: 10},
		}, "share PlayOrder"},
		{"fallback without resolver", []providerPolicy{{ID: "a", Fallback: true}}, "not resolvable"},
		{"collector without switch", []providerPolicy{{ID: "a", Collect: (*Manager).collectMiruroServers}}, "no enable switch"},
		{"switch without collector", []providerPolicy{{ID: "a", CollectEnabled: alwaysEnabled}}, "without a collector"},
		{"unknown content", []providerPolicy{{ID: "a", Content: []string{"manga"}}}, "unknown content"},
		{"duplicate content", []providerPolicy{{ID: "a", Content: []string{"anime", "anime"}}}, "duplicate content"},
		{"unknown source kind", []providerPolicy{{ID: "a", SourceKind: "wasm"}}, "unknown source kind"},
	}
	for _, tc := range cases {
		// Every case is about one broken field; the contract version is set
		// here so it cannot mask the field under test.
		for i := range tc.policies {
			if tc.policies[i].ContractVersion == 0 {
				tc.policies[i].ContractVersion = providerContractVersion
			}
		}
		t.Run(tc.name, func(t *testing.T) {
			err := validateProviderPolicies(tc.policies)
			if err == nil {
				t.Fatalf("expected an error for %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

// TestCanonicalProviderCoversEveryAlias pins the cute-name contract the
// server list and clients depend on.
func TestCanonicalProviderCoversEveryAlias(t *testing.T) {
	for _, p := range providerPolicies {
		if got := canonicalProvider(p.ID); got != p.ID {
			t.Errorf("%s resolves to %s", p.ID, got)
		}
		if got := canonicalProvider(strings.ToUpper(p.ID)); got != p.ID {
			t.Errorf("%s is case sensitive", strings.ToUpper(p.ID))
		}
		for _, a := range p.Aliases {
			if got := canonicalProvider(a); got != p.ID {
				t.Errorf("alias %q resolves to %q, want %q", a, got, p.ID)
			}
			if got := canonicalProvider(strings.ToUpper(a)); got != p.ID {
				t.Errorf("alias %q is case sensitive", a)
			}
		}
	}

	// Unknown names pass through unchanged (case included): the dispatch
	// falls back to the automatic chain and error messages stay faithful.
	for _, unknown := range []string{"notaprovider", "Miruro2", ""} {
		if got := canonicalProvider(unknown); got != unknown {
			t.Errorf("unknown %q rewritten to %q", unknown, got)
		}
	}
}

func fanOutNames(entries []fanoutEntry) []string {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.name
	}
	return names
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestFanOutOrderAndHentaiGate pins the 2026-12-12 lineup and the rule that
// hentai titles reach FlixCloud and Zoko only.
func TestFanOutOrderAndHentaiGate(t *testing.T) {
	m := &Manager{}
	wantSFW := []string{"miruro", "anipm", "kaa", "flixcloud", "zoko", "animex", "anv", "anixo", "novuscloud", "megavid", "anikoto"}
	wantHentai := []string{"flixcloud", "zoko"}

	if got := fanOutNames(m.providerFanOut(false)); !equalStrings(got, wantSFW) {
		t.Errorf("sfw fan-out = %v, want %v", got, wantSFW)
	}
	if got := fanOutNames(m.providerFanOut(true)); !equalStrings(got, wantHentai) {
		t.Errorf("hentai fan-out = %v, want %v", got, wantHentai)
	}
}

// TestAnimeGGFanOutFlagGated covers the operator switch: the collector exists
// but only joins when the flag is on, and never for hentai.
func TestAnimeGGFanOutFlagGated(t *testing.T) {
	prev := animeggEnabled
	animeggEnabled = true
	t.Cleanup(func() { animeggEnabled = prev })

	m := &Manager{}
	names := fanOutNames(m.providerFanOut(false))
	if len(names) == 0 || names[len(names)-1] != "animegg" {
		t.Fatalf("animegg not appended when enabled: %v", names)
	}
	for _, name := range fanOutNames(m.providerFanOut(true)) {
		if name == "animegg" {
			t.Fatalf("hentai fan-out leaked animegg")
		}
	}
	ids := policyIDs(providerFallback(false))
	if len(ids) == 0 || ids[len(ids)-1] != "animegg" {
		t.Fatalf("animegg not appended to the fallback chain when enabled: %v", ids)
	}
}

func policyIDs(policies []providerPolicy) []string {
	ids := make([]string, len(policies))
	for i, p := range policies {
		ids[i] = p.ID
	}
	return ids
}

// TestFallbackChainOrder pins the automatic resolution order and its hentai
// and pause variants.
func TestFallbackChainOrder(t *testing.T) {
	wantSFW := []string{"miruro", "anipm", "kaa", "flixcloud", "zoko", "animex", "anv", "anixo", "novuscloud", "megavid", "anikoto"}

	if got := policyIDs(providerFallback(false)); !equalStrings(got, wantSFW) {
		t.Errorf("sfw chain = %v, want %v", got, wantSFW)
	}
	if got := policyIDs(providerFallback(true)); !equalStrings(got, []string{"flixcloud", "zoko"}) {
		t.Errorf("hentai chain = %v", got)
	}

	// Zoko pauses out of the chain but stays registered for its error message.
	prevPaused := zokoPaused
	zokoPaused = true
	t.Cleanup(func() { zokoPaused = prevPaused })

	if got := policyIDs(providerFallback(false)); !equalStrings(got, []string{"miruro", "anipm", "kaa", "flixcloud", "animex", "anv", "anixo", "novuscloud", "megavid", "anikoto"}) {
		t.Errorf("paused sfw chain = %v", got)
	}
	if got := policyIDs(providerFallback(true)); !equalStrings(got, []string{"flixcloud"}) {
		t.Errorf("paused hentai chain = %v", got)
	}
}

// TestPlayOrderMatchesRegistry keeps the sort weights and the table in step:
// providerPlayOrder is filled from PlayOrder at init.
func TestPlayOrderMatchesRegistry(t *testing.T) {
	ranked := 0
	for _, p := range providerPolicies {
		if p.PlayOrder == 0 {
			if _, ok := providerPlayOrder[p.ID]; ok {
				t.Errorf("%s is unranked but present in providerPlayOrder", p.ID)
			}
			continue
		}
		ranked++
		if got := providerPlayOrder[p.ID]; got != p.PlayOrder {
			t.Errorf("%s play order = %d, want %d", p.ID, got, p.PlayOrder)
		}
	}
	if ranked != len(providerPlayOrder) {
		t.Errorf("providerPlayOrder has %d entries, registry ranks %d", len(providerPlayOrder), ranked)
	}
}

// TestContentAndSourceKindDefaults: every family that predates the capability
// fields boots as anime/api, so adding the vocabulary cannot change today's
// routing.
func TestContentAndSourceKindDefaults(t *testing.T) {
	var legacy providerPolicy
	if got := contentOf(legacy); !equalStrings(got, []string{"anime"}) {
		t.Errorf("default content = %v, want [anime]", got)
	}
	if got := sourceKindOf(legacy); got != "api" {
		t.Errorf("default source kind = %q, want api", got)
	}

	declared := providerPolicy{Content: []string{"donghua", "movie"}, SourceKind: "html"}
	if got := contentOf(declared); !equalStrings(got, []string{"donghua", "movie"}) {
		t.Errorf("declared content = %v", got)
	}
	if got := sourceKindOf(declared); got != "html" {
		t.Errorf("declared source kind = %q, want html", got)
	}

	// The shipped table must validate with the new fields absent.
	if err := validateProviderPolicies(providerPolicies); err != nil {
		t.Fatalf("shipped registry invalid: %v", err)
	}
}
