package streaming

import "testing"

// TestSubtitleStructuredFlags: the label keeps its display decoration and
// Lang keeps its distinguishing suffix (existing clients match on both), while
// format/forced/SDH become structured fields a player can filter on.
func TestSubtitleStructuredFlags(t *testing.T) {
	cases := []struct {
		name     string
		url      string
		lang     string
		label    string
		wantFmt  string
		wantLang string
		forced   bool
		sdh      bool
	}{
		{"plain english vtt", "https://cdn.example/sub/en.vtt", "en", "English", "vtt", "en", false, false},
		{"query string is not a format", "https://cdn.example/sub/en?token=.srt", "en", "English", "", "en", false, false},
		{"sdh decorated", "https://cdn.example/sub/en-2.vtt", "", "English (SDH)", "vtt", "en (SDH)", false, true},
		{"forced track", "https://cdn.example/sub/signs.ass", "en", "English - Forced", "ass", "en - Forced", true, false},
		{"hearing impaired", "https://cdn.example/x.srt", "", "English (Hearing Impaired)", "srt", "en (Hearing Impaired)", false, true},
		{"uppercase extension", "https://cdn.example/x.VTT", "en", "English", "vtt", "en", false, false},
		{"fragment", "https://cdn.example/x.ttml#t=1", "en", "English", "ttml", "en", false, false},
		{"no extension", "https://cdn.example/subtitle", "en", "English", "", "en", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := buildSubtitle(c.url, c.lang, c.label, "")
			if got.Format != c.wantFmt {
				t.Errorf("format = %q, want %q", got.Format, c.wantFmt)
			}
			if got.Lang != c.wantLang {
				t.Errorf("lang = %q, want %q", got.Lang, c.wantLang)
			}
			if got.Forced != c.forced {
				t.Errorf("forced = %v, want %v", got.Forced, c.forced)
			}
			if got.SDH != c.sdh {
				t.Errorf("sdh = %v, want %v", got.SDH, c.sdh)
			}
			if got.Label != c.label {
				t.Errorf("label = %q, want the provider label %q unchanged", got.Label, c.label)
			}
		})
	}
}
