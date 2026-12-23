package streaming

import (
	"context"
	"fmt"
	"strings"

	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

// Provider registration lives here and nowhere else. One record per family
// carries every fact the manager needs: the stable ID, the cute/display
// aliases clients send, the hentai policy, fan-out participation, fallback
// participation, explicit-request availability and playback priority.
//
// Before this table the same facts were spread over four switches (alias
// normalization, the hentai reject list, explicit dispatch, the fan-out entry
// literal) plus a hand-written fallback chain and a priority map. Adding an
// alias used to mean editing four of them and getting the fifth wrong.
//
// NewManager validates the table and panics on a malformed one. A provider
// that cannot be registered must fail at startup, not vanish from production
// with a half-wired entry.

type collectFunc func(*Manager, context.Context, string, int, string) []core.Server
type tryFunc func(*Manager, context.Context, int, int, string, string, string) (*core.StreamResult, error)

// providerContractVersion is the version of the internal provider contract:
// the providerPolicy record shape plus the collectFunc/tryFunc signatures.
// Bump it only for a breaking change; every record declares the version it
// was written against, so a stale entry fails at startup instead of silently
// running against changed fields or a changed resolver signature.
//
// Version history:
//
//	1 — registry table, per-family hentai flags, PlayOrder, no runtime plugins
const providerContractVersion = 1

// providerPolicy is one registered family.
type providerPolicy struct {
	// ContractVersion is the contract version this record was written against.
	ContractVersion int
	// ID is the stable family id: lowercase, no spaces, unique.
	ID string
	// Aliases are the alternate names clients and server lists use. They
	// must not collide with any ID or with each other.
	Aliases []string

	// SFWOnlyExplicit rejects explicit requests for hentai titles before any
	// upstream call. SFWOnlyFanout keeps the family out of the hentai fan-out
	// and fallback chain. They differ on purpose: Miruro, AniPM and Kaa serve
	// adult titles when asked directly but are never probed for them.
	SFWOnlyExplicit bool
	SFWOnlyFanout   bool

	// Collect joins the /servers fan-out; CollectEnabled is the runtime switch
	// (a disabled collector is not launched at all).
	Collect        collectFunc
	CollectEnabled func() bool

	// Try resolves an explicit request. Fallback adds the family to the
	// automatic chain, gated by FallbackOn when set. Unavailable refuses
	// explicit requests with a reason instead of calling upstream.
	Try         tryFunc
	Fallback    bool
	FallbackOn  func() bool
	Unavailable func() string
	// NoSources is the label used in "no sources" errors. Defaults to ID;
	// Supaplay keeps "nin" for compatibility with its original wording.
	NoSources string

	// PlayOrder is the playback-sort priority, higher first. 0 = unranked.
	PlayOrder int

	// Content lists the content kinds the family serves: anime, donghua,
	// movie, ova. Empty means anime, every family predates this field, so
	// existing records boot unchanged. It is a declared capability, used as
	// an ordering hint only; it never filters a provider out of a request.
	Content []string
	// SourceKind is how the adapter reaches upstream: "api" for JSON or
	// playlist endpoints, "html" for parsed pages. Empty means api.
	SourceKind string
}

// providerContentKinds is the closed vocabulary for providerPolicy.Content.
var providerContentKinds = []string{"anime", "donghua", "movie", "ova"}

// providerSourceKinds is the closed vocabulary for providerPolicy.SourceKind.
var providerSourceKinds = []string{"api", "html"}

// oneOf reports whether v is in list.
func oneOf(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// contentOf projects Content with its backward-compatible default.
func contentOf(p providerPolicy) []string {
	if len(p.Content) == 0 {
		return []string{"anime"}
	}
	return append([]string(nil), p.Content...)
}

// sourceKindOf projects SourceKind with its backward-compatible default.
func sourceKindOf(p providerPolicy) string {
	if p.SourceKind == "" {
		return "api"
	}
	return p.SourceKind
}

func alwaysEnabled() bool { return true }

// noSlug adapts a resolver without the slug parameter to tryFunc.
func noSlug(fn func(*Manager, context.Context, int, int, string, string) (*core.StreamResult, error)) tryFunc {
	return func(m *Manager, ctx context.Context, animeID, episode int, lang, quality, _ string) (*core.StreamResult, error) {
		return fn(m, ctx, animeID, episode, lang, quality)
	}
}

// providerPolicies is ordered: it is the fan-out and fallback order AND the
// playback priority (miruro first). Keep the three in agreement; the table
// exists so they cannot drift.
var providerPolicies = []providerPolicy{
	{
		ContractVersion: providerContractVersion, ID: "miruro", SFWOnlyFanout: true, PlayOrder: 110,
		Collect: (*Manager).collectMiruroServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryMiruro), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "anipm", Aliases: []string{"yui", "mochi", "daifuku"}, SFWOnlyFanout: true, PlayOrder: 100,
		Collect: (*Manager).collectAniPMServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryAniPM), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "kaa", SFWOnlyFanout: true, PlayOrder: 90,
		Collect: (*Manager).collectKaaServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryKaa), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "flixcloud", PlayOrder: 80,
		Collect: (*Manager).collectFlixServers, CollectEnabled: alwaysEnabled,
		Try: (*Manager).tryFlixCloudWithSlug, Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "zoko", Aliases: []string{"zokoanime", "dango"}, PlayOrder: 70,
		Collect: (*Manager).collectZokoServers, CollectEnabled: func() bool { return !zokoPaused },
		Try:         noSlug((*Manager).tryZoko),
		Fallback:    true,
		FallbackOn:  func() bool { return !zokoPaused },
		Unavailable: zokoUnavailable,
	},
	{
		ContractVersion: providerContractVersion, ID: "animex", Aliases: []string{"yuki", "neko", "zuna", "sora"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 60,
		Collect: (*Manager).collectAnimeXServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryAnimeX), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "anv", Aliases: []string{"mikan", "nashi", "bana", "senbei"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 50,
		Collect: (*Manager).collectAnvServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryAnv), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "anixo", Aliases: []string{"kohaku", "kompeito"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 40,
		Collect: (*Manager).collectAnixoServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryAnixo), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "novuscloud", Aliases: []string{"novus", "matcha", "azuki", "kinako", "kuri"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 30,
		Collect: (*Manager).collectNovuscloudServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryNovuscloud), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "megavid", Aliases: []string{"vidy", "dorayaki"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 20,
		Collect: (*Manager).collectMegaVidServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryMegaVid), Fallback: true,
	},
	{
		ContractVersion: providerContractVersion, ID: "anikoto", Aliases: []string{"ichigo", "anko"}, SFWOnlyExplicit: true, SFWOnlyFanout: true, PlayOrder: 10,
		Collect: (*Manager).collectAnikotoServers, CollectEnabled: alwaysEnabled,
		Try: noSlug((*Manager).tryAnikoto), Fallback: true,
	},
	{
		// Registered and resolvable, never collected: the collector hung for
		// 6s and returned nothing (2026-12-03, operator).
		ContractVersion: providerContractVersion, ID: "supaplay", Aliases: []string{"nin", "ramune"}, SFWOnlyExplicit: true, SFWOnlyFanout: true,
		NoSources: "nin",
		Collect:   (*Manager).collectNiNServers, CollectEnabled: func() bool { return false },
		Try: noSlug((*Manager).tryNiN),
	},
	{
		// Removed from the lineup under the no-embed policy (2026-12-01).
		// Tests flip animeggEnabled to exercise the fan-out and last-good
		// paths; production stays off.
		ContractVersion: providerContractVersion, ID: "animegg", Aliases: []string{"sunny", "yolky", "eggy", "taiyaki"}, SFWOnlyExplicit: true, SFWOnlyFanout: true,
		Collect: (*Manager).collectAnimeGGServers, CollectEnabled: func() bool { return animeggEnabled },
		Try:         noSlug((*Manager).tryAnimeGG),
		Fallback:    true,
		FallbackOn:  func() bool { return animeggEnabled },
		Unavailable: animeggUnavailable,
	},
	{
		// Disabled (2026-11-05, operator): edges hung to the collector budget.
		ContractVersion: providerContractVersion, ID: "aniwaves", Aliases: []string{"nami", "purin", "pudding", "custard", "flan", "coral", "pearl", "wavy", "bubbles", "shelly"},
		SFWOnlyExplicit: true, SFWOnlyFanout: true,
		Unavailable: func() string { return "aniwaves is temporarily unavailable" },
	},
	{
		// Explicit-only: dropped from the fan-out and fallback chain
		// (2026-12-12) because megadown CF-blocks every server-side client
		// class; Megavid covers the same library. Explicit requests still work.
		ContractVersion: providerContractVersion, ID: "zenbu", Aliases: []string{"zen-bu", "zenzai"}, SFWOnlyExplicit: true, SFWOnlyFanout: true,
		Try: noSlug((*Manager).tryZenbu),
	},
}

func zokoUnavailable() string {
	if zokoPaused {
		return "zoko is temporarily paused while reliability recovers"
	}
	return ""
}

func animeggUnavailable() string {
	if !animeggEnabled {
		return "animegg is not available"
	}
	return ""
}

// canonicalProviders maps every ID and alias to its family ID.
var canonicalProviders = buildCanonicalIndex(providerPolicies)

func buildCanonicalIndex(policies []providerPolicy) map[string]string {
	index := make(map[string]string, len(policies)*3)
	for _, p := range policies {
		index[p.ID] = p.ID
		for _, a := range p.Aliases {
			index[a] = p.ID
		}
	}
	return index
}

// canonicalProvider normalizes a client-supplied provider name (case
// insensitive cute names included) to its family ID. Unknown names are
// returned unchanged, including their original case, so error messages stay
// faithful to the request.
func canonicalProvider(name string) string {
	if id, ok := canonicalProviders[strings.ToLower(name)]; ok {
		return id
	}
	return name
}

func lookupProviderPolicy(id string) (providerPolicy, bool) {
	for _, p := range providerPolicies {
		if p.ID == id {
			return p, true
		}
	}
	return providerPolicy{}, false
}

// fanoutEntry is one /servers collector.
type fanoutEntry struct {
	name string
	fn   func(context.Context, string, int, string) []core.Server
}

// ProviderManifest is the documented view of one registered provider: enough
// for a contributor, a reviewer or a test to answer "what is this family, how
// does it participate, and under which contract was it written?" without
// reading the adapter.
//
// Capabilities are derived from the record, never restated: a manifest that
// duplicated them could disagree with the table, which is the drift Phase 04
// removed.
type ProviderManifest struct {
	ID              string   `json:"id"`
	Aliases         []string `json:"aliases"`
	ContractVersion int      `json:"contract_version"`
	// Languages is the language parameter set the resolver can ask for. It is
	// the manager contract, not a per-provider claim: whether a given title
	// has a dub is discovered at resolve time and can only be answered by the
	// upstream.
	Languages    []string `json:"languages"`
	Capabilities []string `json:"capabilities"`
	// Content is the content kinds the family serves (anime, donghua,
	// movie, ova), derived from the record. SourceKind is "api" or "html".
	Content    []string `json:"content"`
	SourceKind string   `json:"source_kind"`
	PlayOrder  int      `json:"play_order"`
}

// providerLanguages is the language parameter set the resolver uses.
var providerLanguages = []string{"sub", "dub"}

// capabilitiesOf lists what the record actually enables, in stable order.
func capabilitiesOf(p providerPolicy) []string {
	caps := make([]string, 0, 5)
	if p.Collect != nil {
		caps = append(caps, "collect")
	}
	if p.Try != nil {
		caps = append(caps, "explicit")
	}
	if p.Fallback {
		caps = append(caps, "fallback")
	}
	if p.SFWOnlyExplicit {
		caps = append(caps, "sfw-only-explicit")
	}
	if p.SFWOnlyFanout {
		caps = append(caps, "sfw-only-fanout")
	}
	return caps
}

// manifestOf projects a record onto the documented shape.
func manifestOf(p providerPolicy) ProviderManifest {
	aliases := append([]string(nil), p.Aliases...)
	return ProviderManifest{
		ID:              p.ID,
		Aliases:         aliases,
		ContractVersion: p.ContractVersion,
		Languages:       append([]string(nil), providerLanguages...),
		Capabilities:    capabilitiesOf(p),
		Content:         contentOf(p),
		SourceKind:      sourceKindOf(p),
		PlayOrder:       p.PlayOrder,
	}
}

// providerManifests returns every manifest in registry order.
func providerManifests() []ProviderManifest {
	out := make([]ProviderManifest, 0, len(providerPolicies))
	for _, p := range providerPolicies {
		out = append(out, manifestOf(p))
	}
	return out
}

// validateManifest enforces the manifest schema itself, so a record that
// declares nothing usable cannot reach an author-facing listing.
func validateManifest(m ProviderManifest) error {
	if m.ID == "" {
		return fmt.Errorf("manifest with no id")
	}
	if m.ContractVersion != providerContractVersion {
		return fmt.Errorf("%s: manifest contract version %d, want %d",
			m.ID, m.ContractVersion, providerContractVersion)
	}
	if len(m.Capabilities) == 0 {
		return fmt.Errorf("%s: manifest declares no capabilities", m.ID)
	}
	for _, c := range m.Capabilities {
		switch c {
		case "collect", "explicit", "fallback", "sfw-only-explicit", "sfw-only-fanout":
		default:
			return fmt.Errorf("%s: unknown capability %q", m.ID, c)
		}
	}
	if len(m.Languages) != 2 || m.Languages[0] != "sub" || m.Languages[1] != "dub" {
		return fmt.Errorf("%s: languages must be [sub dub], got %v", m.ID, m.Languages)
	}
	if len(m.Content) == 0 {
		return fmt.Errorf("%s: manifest declares no content", m.ID)
	}
	for _, c := range m.Content {
		if !oneOf(providerContentKinds, c) {
			return fmt.Errorf("%s: unknown content %q", m.ID, c)
		}
	}
	if !oneOf(providerSourceKinds, m.SourceKind) {
		return fmt.Errorf("%s: unknown source kind %q", m.ID, m.SourceKind)
	}
	return nil
}

// providerFanOut returns the collectors to launch for this request, in merge
// order. Hentai titles never reach the SFW-only collectors.
func (m *Manager) providerFanOut(hentai bool) []fanoutEntry {
	out := make([]fanoutEntry, 0, len(providerPolicies))
	for _, p := range providerPolicies {
		if p.Collect == nil || p.CollectEnabled == nil || !p.CollectEnabled() {
			continue
		}
		if hentai && p.SFWOnlyFanout {
			continue
		}
		out = append(out, fanoutEntry{
			name: p.ID,
			fn: func(ctx context.Context, anilistID string, episode int, lang string) []core.Server {
				return p.Collect(m, ctx, anilistID, episode, lang)
			},
		})
	}
	return out
}

// providerFallback returns the automatic resolution chain in priority order.
func providerFallback(hentai bool) []providerPolicy {
	out := make([]providerPolicy, 0, len(providerPolicies))
	for _, p := range providerPolicies {
		if !p.Fallback || p.Try == nil {
			continue
		}
		if p.FallbackOn != nil && !p.FallbackOn() {
			continue
		}
		if hentai && p.SFWOnlyFanout {
			continue
		}
		out = append(out, p)
	}
	return out
}

// validateProviderPolicies enforces the registration invariants. It is split
// from the table so tests can feed it deliberately broken input.
func validateProviderPolicies(policies []providerPolicy) error {
	ids := make(map[string]bool, len(policies))
	names := make(map[string]string, len(policies)*3)
	orders := make(map[int]string, len(policies))

	claim := func(name, owner string) error {
		if name == "" {
			return fmt.Errorf("%s: empty alias", owner)
		}
		if prev, ok := names[name]; ok {
			return fmt.Errorf("%q is registered by both %s and %s", name, prev, owner)
		}
		names[name] = owner
		return nil
	}

	for _, p := range policies {
		if p.ID == "" {
			return fmt.Errorf("provider with no ID")
		}
		if p.ContractVersion != providerContractVersion {
			return fmt.Errorf("%s: declares provider contract version %d, want %d",
				p.ID, p.ContractVersion, providerContractVersion)
		}
		if p.ID != strings.ToLower(p.ID) || strings.ContainsAny(p.ID, " \t") {
			return fmt.Errorf("%q: provider ID must be lowercase without spaces", p.ID)
		}
		if ids[p.ID] {
			return fmt.Errorf("%q: duplicate provider ID", p.ID)
		}
		ids[p.ID] = true
		if err := claim(p.ID, p.ID); err != nil {
			return err
		}
		for _, a := range p.Aliases {
			if err := claim(a, p.ID); err != nil {
				return err
			}
		}
		if p.PlayOrder != 0 {
			if prev, ok := orders[p.PlayOrder]; ok {
				return fmt.Errorf("%s and %s share PlayOrder %d", prev, p.ID, p.PlayOrder)
			}
			orders[p.PlayOrder] = p.ID
		}
		if p.Collect != nil && p.CollectEnabled == nil {
			return fmt.Errorf("%s: collector has no enable switch", p.ID)
		}
		if p.Collect == nil && p.CollectEnabled != nil {
			return fmt.Errorf("%s: enable switch without a collector", p.ID)
		}
		if p.Fallback && p.Try == nil {
			return fmt.Errorf("%s: in the fallback chain but not resolvable", p.ID)
		}
		seenContent := make(map[string]bool, len(p.Content))
		for _, c := range p.Content {
			if !oneOf(providerContentKinds, c) {
				return fmt.Errorf("%s: unknown content %q", p.ID, c)
			}
			if seenContent[c] {
				return fmt.Errorf("%s: duplicate content %q", p.ID, c)
			}
			seenContent[c] = true
		}
		if p.SourceKind != "" && !oneOf(providerSourceKinds, p.SourceKind) {
			return fmt.Errorf("%s: unknown source kind %q", p.ID, p.SourceKind)
		}
	}

	return nil
}

// providerPlayOrder is the playback-sort weight per family, filled from
// PlayOrder at init so the sort weights and the fan-out order cannot
// disagree. Families without an operator priority are absent on purpose:
// they sort by verdict and measured health only (see rankServer).
var providerPlayOrder = map[string]int{}

// init fills the playback-priority map from the policy table.
func init() {
	for _, p := range providerPolicies {
		if p.PlayOrder != 0 {
			providerPlayOrder[p.ID] = p.PlayOrder
		}
	}
}
