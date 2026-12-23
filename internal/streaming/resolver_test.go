package streaming

import (
	"sort"
	"testing"

	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

func srv(provider, name, lang string, sources ...core.Source) core.Server {
	return core.Server{Provider: provider, Name: name, Lang: lang, Sources: sources}
}

// TestDedupeIdentityIgnoresURLs: proxy URLs carry a per-request nonce, so a
// dedupe key that included the URL would never match and one that logged the
// URL would leak it. Identity is provider + label + language only.
func TestDedupeIdentityIgnoresURLs(t *testing.T) {
	a := srv("zoko", "Dango", "sub", core.Source{URL: "https://cdn/a.m3u8?nonce=1", Type: "hls"})
	b := srv("zoko", "Dango", "sub", core.Source{URL: "https://cdn/a.m3u8?nonce=2", Type: "hls"})

	out, merged := dedupeServers([]core.Server{a, b})
	if merged != 1 || len(out) != 1 {
		t.Fatalf("merged=%d len=%d, want 1/1", merged, len(out))
	}
	if out[0].Sources[0].URL != a.Sources[0].URL {
		t.Fatalf("kept %q, want the first mirror %q", out[0].Sources[0].URL, a.Sources[0].URL)
	}
}

// TestDedupeIsDeterministic: the same input in the same order always yields
// the same list, and the merge path's order (higher priority first) decides
// which metadata wins.
func TestDedupeIsDeterministic(t *testing.T) {
	input := func() []core.Server {
		return []core.Server{
			srv("miruro", "Anmitsu", "sub", core.Source{URL: "https://a/1.m3u8", Type: "hls", Quality: "1080p", Verification: "proxy"}),
			srv("zoko", "Dango", "sub", core.Source{URL: "https://b/1.m3u8", Type: "hls", Quality: "1080p"}),
			srv("miruro", "Anmitsu", "sub", core.Source{URL: "https://a/2.m3u8", Type: "hls", Quality: "720p"}),
		}
	}
	first, merged := dedupeServers(input())
	if merged != 1 {
		t.Fatalf("merged=%d, want 1", merged)
	}
	for i := 0; i < 5; i++ {
		again, _ := dedupeServers(input())
		if len(again) != len(first) {
			t.Fatalf("run %d length %d != %d", i, len(again), len(first))
		}
		for j := range first {
			if again[j].Name != first[j].Name || len(again[j].Sources) != len(first[j].Sources) {
				t.Fatalf("run %d drifted at %d: %+v vs %+v", i, j, again[j], first[j])
			}
			for k := range first[j].Sources {
				if again[j].Sources[k].URL != first[j].Sources[k].URL {
					t.Fatalf("run %d source order drifted at %d/%d", i, j, k)
				}
			}
		}
	}
}

// TestDedupeUnionsPlayableOffers: a duplicate must not swallow the second
// server's extra quality mirror, but an exact repeat is dropped.
func TestDedupeUnionsPlayableOffers(t *testing.T) {
	a := srv("kaa", "Kashi", "sub",
		core.Source{URL: "https://a/1080.m3u8", Type: "hls", Quality: "1080p"})
	b := srv("kaa", "Kashi", "sub",
		core.Source{URL: "https://a/1080-copy.m3u8", Type: "hls", Quality: "1080p"},
		core.Source{URL: "https://a/720.m3u8", Type: "hls", Quality: "720p"})

	out, merged := dedupeServers([]core.Server{a, b})
	if merged != 1 || len(out) != 1 {
		t.Fatalf("merged=%d len=%d", merged, len(out))
	}
	if got := len(out[0].Sources); got != 2 {
		t.Fatalf("sources = %d, want 2 (1080p kept once, 720p added): %+v", got, out[0].Sources)
	}
	if out[0].Sources[1].Quality != "720p" {
		t.Fatalf("extra offer not appended: %+v", out[0].Sources)
	}
}

func TestDedupeKeepsDifferentLanguagesApart(t *testing.T) {
	sub := srv("zoko", "Dango", "sub", core.Source{URL: "https://a/s.m3u8", Type: "hls"})
	dub := srv("zoko", "Dango", "dub", core.Source{URL: "https://a/d.m3u8", Type: "hls"})
	out, merged := dedupeServers([]core.Server{sub, dub})
	if merged != 0 || len(out) != 2 {
		t.Fatalf("sub/dub collapsed: merged=%d len=%d", merged, len(out))
	}
}

// TestRankWeightsKeepTiersSeparated pins the invariant the formula depends
// on: one priority tier is wider than the whole intra-tier spread. Without
// it, a healthy lower-priority provider could outrank a flapping higher one.
func TestRankWeightsKeepTiersSeparated(t *testing.T) {
	w := streamRankWeights
	intraTierMax := 3*w.VerdictStep + w.HanaBonus
	if w.ProviderSpacing <= intraTierMax {
		t.Fatalf("provider spacing %d must exceed the intra-tier spread %d", w.ProviderSpacing, intraTierMax)
	}
}

// TestRankIsDeterministicUnderPermutation: identical servers always produce
// one order, whatever the fan-out completion order was, and equal ranks keep
// the merge order (stable sort) instead of flapping.
func TestRankIsDeterministicUnderPermutation(t *testing.T) {
	servers := []core.Server{
		srv("miruro", "Anmitsu", "sub", core.Source{Verification: "embed"}),
		srv("anipm", "Mochi", "sub", core.Source{Verification: "proxy"}),
		srv("anikoto", "Anko", "sub", core.Source{Verification: "dead"}),
		srv("supaplay", "Ramune", "sub", core.Source{Verification: "direct"}),
	}
	ranked := append([]core.Server(nil), servers...)
	sort.SliceStable(ranked, func(i, j int) bool {
		return serverVerdictRank(ranked[i]) > serverVerdictRank(ranked[j])
	})
	want := []string{"Anmitsu", "Mochi", "Anko", "Ramune"}
	for i, name := range want {
		if ranked[i].Name != name {
			t.Fatalf("order[%d] = %s, want %s", i, ranked[i].Name, name)
		}
	}

	// Reverse input: same verdicts, still the same order because priority is
	// the primary key, not arrival.
	reversed := append([]core.Server(nil), servers...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	sort.SliceStable(reversed, func(i, j int) bool {
		return serverVerdictRank(reversed[i]) > serverVerdictRank(reversed[j])
	})
	for i, name := range want {
		if reversed[i].Name != name {
			t.Fatalf("reversed order[%d] = %s, want %s", i, reversed[i].Name, name)
		}
	}
}

// TestRankedServerBeatsUnrankedHealth: a ranked provider at its worst verdict
// still outranks an unranked provider whose health hint is perfect.
func TestRankedServerBeatsUnrankedHealth(t *testing.T) {
	resetProviderHealth()
	t.Cleanup(resetProviderHealth)

	worst := srv("anikoto", "Anko", "sub", core.Source{Verification: "dead"})
	best := srv("zenbu", "Zenzai", "sub", core.Source{Verification: "proxy"})
	if serverVerdictRank(worst) <= serverVerdictRank(best) {
		t.Fatalf("deprioritized ranked provider lost to an unranked one: %d <= %d",
			serverVerdictRank(worst), serverVerdictRank(best))
	}
}
