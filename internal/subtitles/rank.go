package subtitles

import (
	"sort"
	"strconv"
	"strings"
)

// Preference biases ranking. Zero value is the product default: Indonesian, no
// hearing-impaired or forced subtitle unless nothing else exists.
type Preference struct {
	Language        string
	HearingImpaired bool
	Forced          bool
}

// maxScore is the sum of every positive signal, used to map a score onto a
// 0..100 confidence. Kept next to the weights so the two cannot drift.
const maxScore = 1000 + 400 + 50 + 40 + 20 + 20 + 15

// Rank orders candidates best-first and annotates each one with a confidence
// and the reasons for it. The output is deterministic: the same input always
// produces the same order, ties broken by provider then external id.
//
// The weights encode one opinion, stated here so it is reviewable: an exact
// hash match beats popularity, which beats everything else. Popularity is a
// weak signal — it says a file is not broken, not that it fits this rip.
func Rank(cands []Candidate, pref Preference) []Candidate {
	lang := strings.ToLower(strings.TrimSpace(pref.Language))
	if lang == "" {
		lang = AutoLanguage
	}
	type scored struct {
		c     Candidate
		score int
	}
	ranked := make([]scored, len(cands))
	for i, c := range cands {
		s, notes := evaluate(c, lang, pref)
		c.Confidence = clampPercent(s * 100 / maxScore)
		c.Notes = notes
		ranked[i] = scored{c: c, score: s}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].c.Provider != ranked[j].c.Provider {
			return ranked[i].c.Provider < ranked[j].c.Provider
		}
		return ranked[i].c.ExternalID < ranked[j].c.ExternalID
	})
	out := make([]Candidate, len(ranked))
	for i := range ranked {
		out[i] = ranked[i].c
	}
	return out
}

// Best returns the top candidate, or false when the provider had nothing.
func Best(cands []Candidate, pref Preference) (Candidate, bool) {
	if len(cands) == 0 {
		return Candidate{}, false
	}
	return Rank(cands, pref)[0], true
}

// evaluate scores one candidate and explains the score. The notes are stable
// codes, not prose: the client localises them, and a test can assert on them.
func evaluate(c Candidate, lang string, pref Preference) (int, []string) {
	s := 0
	notes := make([]string, 0, 5)
	if strings.EqualFold(c.Language, lang) {
		s += 1000
		notes = append(notes, "language:"+strings.ToLower(c.Language))
	}
	if c.HashMatch {
		s += 400
		notes = append(notes, "hash_match")
	}
	if c.Release != "" {
		s += 50
		notes = append(notes, "release_named")
	}
	switch c.Format {
	case "srt", "vtt":
		s += 40
		notes = append(notes, "format:"+c.Format)
	case "ass":
		s += 30
		notes = append(notes, "format:ass")
	case "sub":
		s += 10
	}
	// Match the caller's explicit request; otherwise prefer the plain file.
	if c.HearingImpaired == pref.HearingImpaired {
		s += 20
	}
	if c.Forced == pref.Forced {
		s += 20
		if c.Forced {
			notes = append(notes, "forced")
		}
	}
	switch {
	case c.DownloadCount >= 1000:
		s += 15
		notes = append(notes, "downloads:1k+")
	case c.DownloadCount >= 100:
		s += 10
		notes = append(notes, "downloads:100+")
	case c.DownloadCount > 0:
		s += 5
		notes = append(notes, "downloads:"+strconv.Itoa(c.DownloadCount))
	}
	if c.Size <= 0 {
		s--
	}
	return s, notes
}

func clampPercent(v int) int {
	switch {
	case v < 0:
		return 0
	case v > 100:
		return 100
	default:
		return v
	}
}
