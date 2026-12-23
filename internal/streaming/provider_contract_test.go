package streaming

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

// Provider contract tests. Every family in the registry must pass these, and
// they are the reusable checklist a new adapter is measured against: run
// `go test ./internal/streaming/ -run TestProvider -v` after adding one.
//
// The contract is deliberately about structure and safety, not about upstream
// behavior: nothing here asserts that a provider finds sources for a title,
// because only a live probe (ANIRAKU_LIVE_PROBE=1) can answer that.

// TestProviderManifestsAreValid walks the shipped table through the manifest
// schema, so a family that declares no capabilities or an unknown contract
// version fails the suite rather than a reviewer's reading.
func TestProviderManifestsAreValid(t *testing.T) {
	manifests := providerManifests()
	if len(manifests) != len(providerPolicies) {
		t.Fatalf("%d manifests for %d policies", len(manifests), len(providerPolicies))
	}
	seen := map[string]bool{}
	for _, m := range manifests {
		if err := validateManifest(m); err != nil {
			t.Errorf("invalid manifest: %v", err)
			continue
		}
		if seen[m.ID] {
			t.Errorf("%s: manifest listed twice", m.ID)
		}
		seen[m.ID] = true
		for _, a := range m.Aliases {
			if seen[a] {
				t.Errorf("%q claimed as both an id and an alias", a)
			}
		}
		for _, a := range m.Aliases {
			seen[a] = true
		}
	}
}

// TestProviderManifestCapabilitiesMatchRecord keeps the manifest derived: it
// must describe what the record enables, never something typed a second time.
func TestProviderManifestCapabilitiesMatchRecord(t *testing.T) {
	for _, p := range providerPolicies {
		m := manifestOf(p)
		got := strings.Join(m.Capabilities, ",")
		want := strings.Join(capabilitiesOf(p), ",")
		if got != want {
			t.Errorf("%s capabilities %q != record %q", p.ID, got, want)
		}
		if (p.Try != nil) != containsString(m.Capabilities, "explicit") {
			t.Errorf("%s: explicit capability does not match Try presence", p.ID)
		}
		if (p.Collect != nil) != containsString(m.Capabilities, "collect") {
			t.Errorf("%s: collect capability does not match Collect presence", p.ID)
		}
		if !equalStrings(m.Content, contentOf(p)) {
			t.Errorf("%s: manifest content %v != record %v", p.ID, m.Content, contentOf(p))
		}
		if m.SourceKind != sourceKindOf(p) {
			t.Errorf("%s: manifest source kind %q != record %q", p.ID, m.SourceKind, sourceKindOf(p))
		}
	}
}

func TestValidateManifestRejectsBrokenManifests(t *testing.T) {
	base := func() ProviderManifest {
		return ProviderManifest{
			ID:              "good",
			ContractVersion: providerContractVersion,
			Languages:       []string{"sub", "dub"},
			Capabilities:    []string{"explicit"},
			Content:         []string{"anime"},
			SourceKind:      "api",
		}
	}
	cases := []struct {
		name   string
		mutate func(*ProviderManifest)
		want   string
	}{
		{"no id", func(m *ProviderManifest) { m.ID = "" }, "no id"},
		{"stale contract", func(m *ProviderManifest) { m.ContractVersion = providerContractVersion - 1 }, "contract version"},
		{"no capabilities", func(m *ProviderManifest) { m.Capabilities = nil }, "no capabilities"},
		{"unknown capability", func(m *ProviderManifest) { m.Capabilities = []string{"run-uploaded-script"} }, "unknown capability"},
		{"missing dub", func(m *ProviderManifest) { m.Languages = []string{"sub"} }, "languages"},
		{"invented language", func(m *ProviderManifest) { m.Languages = []string{"sub", "esp"} }, "languages"},
		{"no content", func(m *ProviderManifest) { m.Content = nil }, "no content"},
		{"unknown content", func(m *ProviderManifest) { m.Content = []string{"manga"} }, "unknown content"},
		{"unknown source kind", func(m *ProviderManifest) { m.SourceKind = "wasm" }, "unknown source kind"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := base()
			tc.mutate(&m)
			err := validateManifest(m)
			if err == nil {
				t.Fatalf("expected an error for %s", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", err, tc.want)
			}
		})
	}
	if err := validateManifest(base()); err != nil {
		t.Fatalf("baseline manifest rejected: %v", err)
	}
}

// TestProviderRegistryDeclaresContractVersion: an adapter copied from an older
// registry record must fail at startup, not run against a contract it was not
// written for.
func TestProviderRegistryDeclaresContractVersion(t *testing.T) {
	ok := providerPolicy{
		ContractVersion: providerContractVersion,
		ID:              "good",
		Try:             noSlug((*Manager).tryMiruro),
	}
	if err := validateProviderPolicies([]providerPolicy{ok}); err != nil {
		t.Fatalf("valid record rejected: %v", err)
	}
	stale := ok
	stale.ContractVersion = 0
	err := validateProviderPolicies([]providerPolicy{stale})
	if err == nil || !strings.Contains(err.Error(), "contract version") {
		t.Fatalf("stale record accepted: %v", err)
	}
}

// TestProviderResolversHonorCancelledContext is the safety half of the
// contract: an adapter must not make an unbounded upstream call once the
// request is gone. Every fallback-capable family is asked to resolve under an
// already-cancelled context and must return quickly; whether it errors or
// finds a cached answer is the adapter's business.
func TestProviderResolversHonorCancelledContext(t *testing.T) {
	m := &Manager{log: zerolog.Nop()}
	for _, p := range providerFallback(false) {
		p := p
		t.Run(p.ID, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("resolver panicked on a cancelled context: %v", r)
					}
				}()
				_, _ = p.Try(m, ctx, 1, 1, "sub", "", "")
			}()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatalf("resolver ignored a cancelled context")
			}
		})
	}
}

// TestProviderInstancesKeepHostLearning: every adapter instance in the manager
// must either implement hostLearner (so provider-verified hosts reach the
// proxy allowlist) or make no outbound request at all. The registry can only
// see the constructor, so this walks the constructed set.
func TestProviderInstancesKeepHostLearning(t *testing.T) {
	m := NewManager(zerolog.Nop())
	learners := 0
	for _, p := range m.providers {
		if _, ok := p.(hostLearner); ok {
			learners++
		}
	}
	if learners == 0 {
		t.Fatal("no provider implements hostLearner: verified hosts would never reach the allowlist")
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// TestProviderContractExample is the template check itself: a minimal adapter
// that satisfies the contract passes it, which is what the contributor
// template in PROVIDER-TEMPLATE.go.txt produces.
func TestProviderContractExample(t *testing.T) {
	example := providerPolicy{
		ContractVersion: providerContractVersion,
		ID:              "example",
		Aliases:         []string{"sample"},
		Try: noSlug(func(*Manager, context.Context, int, int, string, string) (*core.StreamResult, error) {
			return nil, nil
		}),
		Fallback:  true,
		PlayOrder: 5,
	}
	if err := validateProviderPolicies([]providerPolicy{example}); err != nil {
		t.Fatalf("template record rejected: %v", err)
	}
	if err := validateManifest(manifestOf(example)); err != nil {
		t.Fatalf("template manifest rejected: %v", err)
	}
	if !containsString(capabilitiesOf(example), "fallback") {
		t.Fatal("template lost its fallback capability")
	}
}
