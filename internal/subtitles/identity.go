package subtitles

import (
	"strconv"
	"strings"
	"unicode"
)

// reconcile decides whether a provider candidate can be shown for this query,
// and fills gaps the provider left. Two filters, both aimed at the same real
// failure: a title search returns "Immortals" and "El inmortal" for "Renegade
// Immortal", and a title search returns S01E108 for an episode-1 query because
// the provider's episode field is null.
//
// ponytail: title matching is token presence, not fuzzy scoring, and the
// episode is only parsed when the provider left it empty. Replace with a real
// similarity score if wrong-show candidates survive it.
func reconcile(q Query, c *Candidate) bool {
	if q.Episode > 0 && c.Episode > 0 && c.Episode != q.Episode {
		return false
	}
	if len(q.Titles) > 0 && !titleMatches(q.Titles, c.Release) {
		return false
	}
	if q.Episode == 0 {
		return true
	}
	// An explicit marker in the release beats the provider's own field: SubDL
	// lists "Renegade.Immortal.S01E108..." as season 1 episode 1, so the field
	// alone would serve episode 108 for an episode 1 request.
	if ep := explicitEpisode(c.Release); ep > 0 {
		if ep != q.Episode {
			return false
		}
		c.Episode = ep
		return true
	}
	if c.Episode == 0 {
		ep := episodeFromRelease(c.Release)
		if ep > 0 {
			if ep != q.Episode {
				return false
			}
			c.Episode = ep
		}
	}
	return true
}

// titleMatches reports whether the release text carries a distinctive token of
// one of the known titles. Requiring only one token keeps romanisation and
// subtitle-group noise from rejecting a good file, while "Immortals" no longer
// passes for "Renegade Immortal" because "immortal" is not in it.
func titleMatches(titles []string, release string) bool {
	have := tokenSet(release)
	if len(have) == 0 {
		return true
	}
	for _, t := range titles {
		// Every distinctive word of at least one known title has to appear.
		// "Immortal Samsara" shares one word with "Renegade Immortal" and is a
		// different show; "Kimetsu no Yaiba" is why we do not require all of
		// the English title, only all of one title.
		missing := false
		distinctive := 0
		for tok := range tokenSet(t) {
			if len(tok) < 4 || subtitleStopwords[tok] {
				continue
			}
			distinctive++
			if !have[tok] {
				missing = true
				break
			}
		}
		if distinctive > 0 && !missing {
			return true
		}
	}
	return false
}

// subtitleStopwords are words that appear in almost any release name, so a
// match on them proves nothing about identity.
var subtitleStopwords = map[string]bool{
	"episode": true, "season": true, "ep": true, "part": true,
	"the": true, "and": true, "web": true, "webdl": true, "webrip": true,
	"bluray": true, "brrip": true, "hdrip": true, "x264": true, "x265": true,
	"hevc": true, "aac": true, "ddp": true, "dl": true,
	"sub": true, "subs": true, "forced": true, "complete": true,
}

func tokenSet(s string) map[string]bool {
	out := make(map[string]bool, 8)
	for _, t := range releaseTokens(s) {
		out[t] = true
	}
	return out
}

func releaseTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// episodeFromRelease reads the episode number out of the release name, which is
// where it lives when the provider's own field is null: "Ep 33", "S01E108",
// "E158", "- 106 -". Returns 0 when nothing unambiguous is there.
func episodeFromRelease(release string) int {
	if n := explicitEpisode(release); n > 0 {
		return n
	}
	toks := releaseTokens(release)
	// A bare number only counts when it is not resolution, bit depth, a year or
	// the channel count from "DDP5.1". That is what makes "- 106 -" readable
	// without inventing numbers out of "2160p" or "2023".
	for i, t := range toks {
		n, ok := atoi(t)
		if !ok || !plausibleEpisode(n) {
			continue
		}
		if i > 0 {
			prev := toks[i-1]
			// "ddp5.1" and "aac2.0" arrive as two tokens.
			if prev[len(prev)-1] >= '0' && prev[len(prev)-1] <= '9' {
				continue
			}
			if prev == "h" || prev == "x" || prev == "p" {
				continue
			}
		}
		if i+1 < len(toks) && toks[i+1] == "p" {
			continue
		}
		return n
	}
	return 0
}

// explicitEpisode reads only markers an uploader wrote deliberately: "S01E108",
// "Ep 33", "Episode 08", "E158". A bare number is never returned, because
// nothing distinguishes it from a resolution or a year.
func explicitEpisode(release string) int {
	toks := releaseTokens(release)
	for i, t := range toks {
		if n, ok := parseSeasonEpisode(t); ok {
			return n
		}
		if t == "ep" || t == "episode" || t == "e" {
			if i+1 < len(toks) {
				if n, ok := atoi(toks[i+1]); ok && plausibleEpisode(n) {
					return n
				}
			}
			continue
		}
		if len(t) > 1 && t[0] == 'e' {
			if n, ok := atoi(t[1:]); ok && plausibleEpisode(n) {
				return n
			}
		}
	}
	return 0
}

func parseSeasonEpisode(t string) (int, bool) {
	if len(t) < 4 || t[0] != 's' {
		return 0, false
	}
	i := strings.IndexByte(t, 'e')
	if i < 2 || i == len(t)-1 {
		return 0, false
	}
	if _, ok := atoi(t[1:i]); !ok {
		return 0, false
	}
	n, ok := atoi(t[i+1:])
	if !ok || !plausibleEpisode(n) {
		return 0, false
	}
	return n, true
}

func atoi(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// plausibleEpisode rejects numbers that are obviously a resolution, a bit depth
// or a year rather than an episode.
func plausibleEpisode(n int) bool {
	switch n {
	case 264, 265, 480, 576, 720, 1080, 2160, 4320:
		return false
	}
	if n >= 1900 && n <= 2100 {
		return false
	}
	return n > 0 && n <= 1500
}
