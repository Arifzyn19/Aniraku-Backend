package subtitles

import (
	"sort"
	"strings"
)

// Preference biases ranking. Zero value is the product default: Indonesian,
// no hearing-impaired or forced subtitle unless nothing else exists.
type Preference struct {
	Language        string
	HearingImpaired bool
	Forced          bool
}

// Rank orders candidates best-first and is deterministic: the same input always
// produces the same output, ties broken by provider then external id.
//
// The weights encode one opinion, stated here so it is reviewable: an exact
// release/hash match beats popularity, which beats everything else. Popularity
// is a weak signal — it says a file is not broken, not that it fits this rip.
func Rank(cands []Candidate, pref Preference) []Candidate {
	lang := strings.ToLower(strings.TrimSpace(pref.Language))
	if lang == "" {
		lang = AutoLanguage
	}
	out := make([]Candidate, len(cands))
	copy(out, cands)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := score(out[i], lang, pref), score(out[j], lang, pref)
		if a != b {
			return a > b
		}
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].ExternalID < out[j].ExternalID
	})
	return out
}

func score(c Candidate, lang string, pref Preference) int {
	s := 0
	if strings.EqualFold(c.Language, lang) {
		s += 1000
	}
	if c.HashMatch {
		s += 400
	}
	if c.Release != "" {
		s += 50
	}
	switch c.Format {
	case "srt", "vtt":
		s += 40 // directly convertible
	case "ass":
		s += 30
	case "sub":
		s += 10
	}
	// Match the caller's explicit request; otherwise prefer the plain file.
	if c.HearingImpaired == pref.HearingImpaired {
		s += 20
	}
	if c.Forced == pref.Forced {
		s += 20
	}
	// Log-ish scaling keeps a 100k-download file from drowning a hash match.
	switch {
	case c.DownloadCount >= 1000:
		s += 15
	case c.DownloadCount >= 100:
		s += 10
	case c.DownloadCount > 0:
		s += 5
	}
	if c.Size <= 0 {
		s-- // unknown size is slightly worse than a known-good small file
	}
	return s
}

// Best returns the top candidate, or false when the provider had nothing.
func Best(cands []Candidate, pref Preference) (Candidate, bool) {
	if len(cands) == 0 {
		return Candidate{}, false
	}
	return Rank(cands, pref)[0], true
}
