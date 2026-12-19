package v1

import "testing"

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
