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
