package tmdb

import "testing"

// TestMergeEpisodePrecedence pins the field-level precedence between the two
// metadata sources, including the conflicting and missing cases: a value is
// only taken when it passes the source's own validity contract, and the
// fallback order never silently promotes a placeholder.
func TestMergeEpisodePrecedence(t *testing.T) {
	thumb := func(s string) *string { return &s }

	cases := []struct {
		name      string
		anizipTtl string
		anizipImg string
		tmdb      *EpisodeMetadata
		wantTtl   string
		wantImg   string
	}{
		{
			name:      "tmdb wins over anizip",
			anizipTtl: "AniZip Title",
			anizipImg: "https://cdn.anizip.example/1.jpg",
			tmdb:      &EpisodeMetadata{Title: "TMDB Title", Thumbnail: thumb("https://image.tmdb.org/t/p/w500/abc.jpg")},
			wantTtl:   "TMDB Title",
			wantImg:   "https://image.tmdb.org/t/p/w500/abc.jpg",
		},
		{
			name:      "generic tmdb title falls back to anizip",
			anizipTtl: "The Real Title",
			anizipImg: "https://cdn.anizip.example/1.jpg",
			tmdb:      &EpisodeMetadata{Title: "Episode 1"},
			wantTtl:   "The Real Title",
			wantImg:   "https://cdn.anizip.example/1.jpg",
		},
		{
			name:      "both placeholders leave no title",
			anizipTtl: "TBA",
			anizipImg: "https://cdn.anizip.example/1.jpg",
			tmdb:      &EpisodeMetadata{Title: "Ep 3"},
			wantTtl:   "",
			wantImg:   "https://cdn.anizip.example/1.jpg",
		},
		{
			name:      "non-tmdb thumbnail is not trusted",
			anizipTtl: "Title",
			anizipImg: "https://cdn.anizip.example/1.jpg",
			tmdb:      &EpisodeMetadata{Title: "Title", Thumbnail: thumb("https://evil.example/abc.jpg")},
			wantTtl:   "Title",
			wantImg:   "https://cdn.anizip.example/1.jpg",
		},
		{
			name:      "plain-http thumbnail rejected on both sides",
			anizipTtl: "Title",
			anizipImg: "http://cdn.anizip.example/1.jpg",
			tmdb:      &EpisodeMetadata{Title: "Title", Thumbnail: thumb("http://image.tmdb.org/t/p/w500/abc.jpg")},
			wantTtl:   "Title",
			wantImg:   "",
		},
		{
			name:      "anizip only",
			anizipTtl: "AniZip Title",
			anizipImg: "https://cdn.anizip.example/2.jpg",
			wantTtl:   "AniZip Title",
			wantImg:   "https://cdn.anizip.example/2.jpg",
		},
		{
			name:    "nothing available",
			wantTtl: "",
			wantImg: "",
		},
		{
			name:      "tmdb present but empty",
			anizipTtl: "AniZip Title",
			anizipImg: "https://cdn.anizip.example/3.jpg",
			tmdb:      &EpisodeMetadata{},
			wantTtl:   "AniZip Title",
			wantImg:   "https://cdn.anizip.example/3.jpg",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTtl, gotImg := MergeEpisode(1, 1, tc.anizipTtl, tc.anizipImg, tc.tmdb)
			if gotTtl != tc.wantTtl {
				t.Errorf("title = %q, want %q", gotTtl, tc.wantTtl)
			}
			if gotImg != tc.wantImg {
				t.Errorf("thumbnail = %q, want %q", gotImg, tc.wantImg)
			}
		})
	}
}

// TestMergeEpisodeIsDeterministic: the same inputs always produce the same
// answer, whatever order the caller happened to fetch them in.
func TestMergeEpisodeIsDeterministic(t *testing.T) {
	img := "https://image.tmdb.org/t/p/w500/x.jpg"
	tmdbMeta := &EpisodeMetadata{Title: "TMDB Title", Thumbnail: &img}
	firstT, firstI := MergeEpisode(7, 2, "AniZip", "https://cdn.example/a.jpg", tmdbMeta)
	for i := 0; i < 5; i++ {
		gotT, gotI := MergeEpisode(7, 2, "AniZip", "https://cdn.example/a.jpg", tmdbMeta)
		if gotT != firstT || gotI != firstI {
			t.Fatalf("run %d drifted: %q/%q vs %q/%q", i, gotT, gotI, firstT, firstI)
		}
	}
}
