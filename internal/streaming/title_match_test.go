package streaming

import (
	"strings"
	"testing"

	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

// TestNormTitleKeyCJK: full-width forms and CJK punctuation fold away, so a
// site title and an AniList title of the same show key equal.
func TestNormTitleKeyCJK(t *testing.T) {
	cases := []struct{ in, want string }{
		{"仙逆", "仙逆"},
		{"Ｘｉａｎ　Ｎｉ", "xianni"},
		{"進撃の巨人・完結編", "進撃の巨人完結編"},
		{"Mob Psycho 100", "mobpsycho100"},
		{"mob-psycho100", "mobpsycho100"},
	}
	for _, c := range cases {
		if got := normTitleKey(c.in); got != c.want {
			t.Errorf("normTitleKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestPickProviderTitleCJK: a CJK title only matches exactly. Containment
// would let "仙逆" claim "仙逆之凡尘" (a different show sharing a prefix).
func TestPickProviderTitleCJK(t *testing.T) {
	results := []SearchResult{
		{ID: "wrong", Title: "仙逆之凡尘"},
		{ID: "right", Title: "仙逆"},
	}
	got, ok := pickProviderTitle(results, []string{"仙逆"})
	if !ok || got.ID != "right" {
		t.Fatalf("picked %q ok=%v, want the exact CJK title", got.ID, ok)
	}

	// Exact match absent: CJK containment must not rescue a wrong show.
	if got, ok := pickProviderTitle([]SearchResult{{ID: "wrong", Title: "仙逆之凡尘"}}, []string{"仙逆"}); ok {
		t.Fatalf("containment matched %q for a CJK title", got.ID)
	}
}

// TestPickProviderTitleLatinContainmentStays: the Latin rules are unchanged
// (exact wins over a longer sibling; a short site title never claims a longer
// show).
func TestPickProviderTitleLatinContainmentStays(t *testing.T) {
	results := []SearchResult{
		{ID: "heroines", Title: "One Piece Heroines"},
		{ID: "main", Title: "One Piece"},
	}
	got, ok := pickProviderTitle(results, []string{"One Piece"})
	if !ok || got.ID != "main" {
		t.Fatalf("picked %q ok=%v, want the exact match", got.ID, ok)
	}
	if got, ok := pickProviderTitle([]SearchResult{{ID: "short", Title: "Naruto"}}, []string{"Naruto Shippuden"}); ok {
		t.Fatalf("short site title %q claimed a longer show", got.ID)
	}
}

// TestServerConfidence: the score is a pure function of the server, never
// above 100, deterministic, and the evidence codes are the closed vocabulary
// (no URL, host or token can appear in them).
func TestServerConfidence(t *testing.T) {
	allowed := map[string]bool{}
	total := 0
	for code, w := range confidenceWeights {
		allowed[code] = true
		total += w
	}
	if total != 100 {
		t.Fatalf("weights sum to %d, want 100", total)
	}

	best := core.Server{
		Provider: "miruro", Name: "Anmitsu", Lang: "sub",
		Sources: []core.Source{
			{URL: "https://cdn.example/a.m3u8", Type: "hls", Verification: "proxy"},
			{URL: "https://cdn.example/b.m3u8", Type: "hls", Verification: "direct"},
		},
	}
	score, evidence := serverConfidence(best)
	if score != 100 {
		t.Fatalf("fully verified server scored %d, want 100 (%v)", score, evidence)
	}
	for _, e := range evidence {
		if !allowed[e] {
			t.Fatalf("unknown evidence code %q", e)
		}
		if strings.ContainsAny(e, "/:") {
			t.Fatalf("evidence %q looks like a URL fragment", e)
		}
	}

	again, _ := serverConfidence(best)
	if again != score {
		t.Fatalf("not deterministic: %d then %d", score, again)
	}

	weak := core.Server{Provider: "zenbu", Name: "Zenzai", Lang: "sub",
		Sources: []core.Source{{Type: "hls", Verification: "dead"}}}
	if weakScore, _ := serverConfidence(weak); weakScore >= score {
		t.Fatalf("dead single source scored %d >= verified %d", weakScore, score)
	}
}
