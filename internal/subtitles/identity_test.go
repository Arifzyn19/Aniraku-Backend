package subtitles

import "testing"

// Real release names taken from OpenSubtitles and SubDL for TMDB 223911.
func TestEpisodeFromRelease(t *testing.T) {
	cases := map[string]int{
		"Renegade Immortal (Xian Ni) Ep 33":                         33,
		"Renegade Immortal (Xian Ni) Ep 08":                         8,
		"Renegade Immortal - S1E1<br />Leaving Home":                1,
		"[Ge_Mini]-Renegade.Immortal.-.106.-.TBA.WEBDL-2160p.id":    106,
		"Renegade.Immortal.-.97.-.TBA.WEBDL-2160p-[Ge_Mini]..idass": 97,
		"Renegade.Immortal.E158":                                    158,
		"Renegade.Immortal.S01E108.CR.WEB-DL.English.EN":            108,
		"Show.2023.1080p.WEB-DL.x264-GROUP":                         0,
		"Show.2160p.HEVC.10bit-GROUP":                               0,
		"Show.S02.2160p.WEB-DL.DDP5.1.Atmos.H.264-FLUX":             0,
		"": 0,
	}
	for rel, want := range cases {
		if got := episodeFromRelease(rel); got != want {
			t.Errorf("episodeFromRelease(%q) = %d, want %d", rel, got, want)
		}
	}
}

func TestTitleMatches(t *testing.T) {
	titles := []string{"Renegade Immortal"}
	keep := []string{
		"Renegade Immortal (Xian Ni) Ep 01",
		"Renegade.Immortal.-.106.-.TBA.WEBDL-2160p-[Ge_Mini].id",
		"Renegade.Immortal.S01E108.CR.WEB-DL.English.EN",
	}
	drop := []string{
		"Immortals.S01E02.Episode.2.720p.NF.WEB-DL.DDP2.0.x264-NTG",
		"El.inmortal.S01E01.The.Golden.Fist.1080p.HMAX.WEB-DL.DD5.1.H.264-playWEB",
		"Immortal Samsara (2022) - S01E11",
		"CXRX.2022.EP04.HD1080P.X264.AAC.Mandarin.CHS.BDYS",
	}
	for _, rel := range keep {
		if !titleMatches(titles, rel) {
			t.Errorf("dropped a real candidate: %q", rel)
		}
	}
	for _, rel := range drop {
		if titleMatches(titles, rel) {
			t.Errorf("kept a wrong-show candidate: %q", rel)
		}
	}
}

// A title search returns every episode; the episode filter has to work without
// the provider's episode field, which is null for these files.
func TestEngineDropsWrongEpisodeAndWrongShow(t *testing.T) {
	eng := NewEngine(&fakeProvider{
		name: "fake",
		cands: []Candidate{
			{Provider: "fake", ExternalID: "a", Language: "en", Release: "Renegade Immortal (Xian Ni) Ep 01"},
			{Provider: "fake", ExternalID: "b", Language: "en", Release: "Renegade.Immortal.S01E108.CR.WEB-DL.English.EN"},
			{Provider: "fake", ExternalID: "c", Language: "en", Release: "Immortals.S01E01.WEBRip.Netflix"},
		},
	})
	res, err := eng.Search(t.Context(), Query{
		TMDBID: 223911, Season: 1, Episode: 1,
		Languages: []string{"en"},
		Titles:    []string{"Renegade Immortal"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Candidates) != 1 || res.Candidates[0].ExternalID != "a" {
		t.Fatalf("candidates = %+v, want only the ep 1 file", res.Candidates)
	}
	if res.Candidates[0].Episode != 1 {
		t.Fatalf("episode = %d, want the parsed 1", res.Candidates[0].Episode)
	}
}

// SubDL reports "Renegade.Immortal.S01E108..." as season 1 episode 1. The
// release marker has to win, or an episode-1 request gets episode 108.
func TestReconcileTrustsReleaseOverProviderField(t *testing.T) {
	c := Candidate{Provider: "subdl", ExternalID: "x", Language: "en",
		Release: "Renegade.Immortal.S01E108.CR.WEB-DL.English.EN", Season: 1, Episode: 1}
	if reconcile(Query{TMDBID: 223911, Season: 1, Episode: 1}, &c) {
		t.Fatalf("served episode 108 for an episode 1 request")
	}
	c = Candidate{Provider: "subdl", ExternalID: "y", Language: "en",
		Release: "Renegade Immortal.S01E01.en", Season: 1, Episode: 1}
	if !reconcile(Query{TMDBID: 223911, Season: 1, Episode: 1}, &c) {
		t.Fatalf("dropped the real episode 1 file")
	}
}
