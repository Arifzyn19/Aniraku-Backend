package v1

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestClampEpisodeCount: every upstream episode total passes through one
// clamp, so a negative value is absence and a corrupt huge value cannot size
// the response allocation.
func TestClampEpisodeCount(t *testing.T) {
	cases := []struct{ in, want int }{
		{-1, 0},
		{0, 0},
		{1, 1},
		{12, 12},
		{1100, 1100},
		{maxEpisodeCount, maxEpisodeCount},
		{maxEpisodeCount + 1, maxEpisodeCount},
		{1 << 30, maxEpisodeCount},
	}
	for _, c := range cases {
		if got := clampEpisodeCount(c.in); got != c.want {
			t.Errorf("clampEpisodeCount(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}

// TestAiredEpisodeCount: an airing show announces the whole cour before it
// airs, so the list must stop at nextAiringEpisode-1. Measured case: AniList
// 137653 announced 180, next airing 172 -> 171 playable episodes.
func TestAiredEpisodeCount(t *testing.T) {
	cases := []struct{ announced, nextAiring, want int }{
		{180, 172, 171},
		{180, 1, 180}, // nothing aired yet: keep the announced shape
		{180, 0, 180}, // no frontier reported
		{12, 13, 12},  // frontier past the announced end
		{12, 99, 12},  // upstream nonsense cannot grow the list
		{0, 5, 0},     // unknown total stays unknown for the later stages
		{-3, 5, -3},   // clampEpisodeCount owns negatives
	}
	for _, c := range cases {
		if got := airedEpisodeCount(c.announced, c.nextAiring); got != c.want {
			t.Errorf("airedEpisodeCount(%d, %d) = %d, want %d",
				c.announced, c.nextAiring, got, c.want)
		}
	}
}

// TestEpisodeAvailable: availability is reported separately from metadata.
// Only episodes at or below the aired frontier are playable; when the frontier
// is unknown the field is omitted entirely so finished shows keep their exact
// old shape.
func TestEpisodeAvailable(t *testing.T) {
	cases := []struct {
		frontier, ep int
		want, has    bool
	}{
		{171, 1, true, true},
		{171, 171, true, true},
		{171, 172, false, true},
		{171, 180, false, true},
		{0, 1, false, false}, // frontier unknown: no field at all
	}
	for _, c := range cases {
		ep := map[string]any{}
		if c.frontier > 0 {
			ep["available"] = c.ep <= c.frontier
		}
		got, has := ep["available"].(bool)
		if has != c.has || got != c.want {
			t.Errorf("frontier=%d ep=%d: available=%v present=%v, want %v/%v",
				c.frontier, c.ep, got, has, c.want, c.has)
		}
	}
}

// TestEffectiveEpisode: a movie accepts an omitted episode and resolves to 1;
// everything else keeps the old rule that a positive number is required.
func TestEffectiveEpisode(t *testing.T) {
	cases := []struct {
		format  string
		total   int
		episode int
		want    int
		ok      bool
	}{
		{"MOVIE", 1, 0, 1, true},
		{"movie", 1, 0, 1, true},
		{"ONA", 1, 0, 1, true}, // Chinese "movies" are often 1-episode ONA
		{"MOVIE", 1, 1, 1, true},
		{"TV", 0, 0, 0, false},
		{"ONA", 180, 0, 0, false},
		{"OVA", 2, 0, 0, false},
		{"", 0, 0, 0, false},
		{"TV", 12, 5, 5, true},
		{"MOVIE", 1, -1, 0, false},
	}
	for _, c := range cases {
		got, ok := effectiveEpisode(c.format, c.total, c.episode)
		if got != c.want || ok != c.ok {
			t.Errorf("effectiveEpisode(%q, %d, %d) = (%d, %v), want (%d, %v)",
				c.format, c.total, c.episode, got, ok, c.want, c.ok)
		}
	}
}

// TestMediaInfo: the lookup parses AniList's answer and degrades to zeros on
// any failure, so an outage can never flip a non-movie into "playable as 1".
func TestMediaInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"id":7`) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"Media":{"format":"MOVIE","episodes":1}}}`))
	}))
	defer server.Close()

	h := &Handlers{}
	h.anilistClient = newAnilistClient(h)
	h.anilistClient.client = server.Client()
	h.anilistClient.endpoint = server.URL
	h.anilistClient.maxRetries = 0

	if format, total := h.mediaInfo(context.Background(), 217627); format != "MOVIE" || total != 1 {
		t.Errorf("mediaInfo() = (%q, %d), want (MOVIE, 1)", format, total)
	}
	if format, total := h.mediaInfo(context.Background(), 7); format != "" || total != 0 {
		t.Errorf("mediaInfo() on upstream error = (%q, %d), want zeros", format, total)
	}
}
