package streaming

import (
	"github.com/Aniraku/Aniraku-Backend/internal/core"
)

// Ranking and deduplication of already-collected servers. Collection lives
// with the provider adapters, merge rules in manager.go, and the ordering
// formula here, so the answer to "why is this server first?" has exactly one
// place to look.
//
// rankWeights keeps the formula inspectable instead of magic numbers spread
// across the merge path. They are compile-time values on purpose: a mistyped
// runtime knob reorders or demotes every provider on the player screen, and
// there is no operational need to retune them without a deploy.
type rankWeights struct {
	// ProviderSpacing is the width of one PlayOrder tier. It must exceed the
	// whole verdict spread plus the intra-provider bonus, or a healthy
	// lower-priority provider would jump above a flapping higher one.
	ProviderSpacing int
	// VerdictStep is the spacing between playback verdicts
	// (proxy > direct > embed > dead).
	VerdictStep int
	// HanaBonus keeps AnimeX's Hana at the head of its own tier.
	HanaBonus int
}

var streamRankWeights = rankWeights{
	ProviderSpacing: 10,
	VerdictStep:     1,
	HanaBonus:       5,
}

// serverVerdictRank is the total playback order: provider priority first,
// then the playback verdict inside that tier, then the AnimeX/Hana bonus.
// Providers without an operator priority fall back to the verdict and the
// measured health hint, so they still sort sensibly without ever touching a
// ranked tier.
func serverVerdictRank(s core.Server) int {
	return rankServer(streamRankWeights, s)
}

func rankServer(w rankWeights, s core.Server) int {
	verdict := playbackVerdictRank(s) * w.VerdictStep
	if base, ok := providerPlayOrder[s.Provider]; ok {
		rank := base*w.ProviderSpacing + verdict
		if s.Provider == "animex" && s.Name == "Hana" {
			rank += w.HanaBonus
		}
		return rank
	}
	return verdict + healthHint(s.Provider)
}

// playbackVerdictRank ranks a server by how it can reach a player:
// proxy > direct > embed > dead.
func playbackVerdictRank(s core.Server) int {
	best := 0
	for _, src := range s.Sources {
		switch src.Verification {
		case "proxy":
			return 3
		case "direct":
			if best < 2 {
				best = 2
			}
		case "embed":
			if best < 1 {
				best = 1
			}
		}
	}
	return best
}

// serverIdentity is the safe, stable identity of a server: who serves it and
// under which label and language. URLs are deliberately absent — proxy URLs
// carry a per-request nonce, so keying on them would make deduplication
// unstable and would put signed URLs into any log line that counts dupes.
func serverIdentity(s core.Server) string {
	return s.Provider + "\x00" + s.Name + "\x00" + s.Lang
}

// Evidence codes for Server.Confidence. They are a closed vocabulary so a
// client can switch on them: adding one is a contract change, and none may
// ever encode a provider URL, host or token.
const (
	evidenceTitleExact   = "title_exact"
	evidenceLangVerified = "lang_verified"
	evidenceProbePassed  = "probe_passed"
	evidenceMultiSource  = "multi_source"
)

// confidenceWeights keeps the score inspectable. The sum of every weight is
// 100, so a server that satisfies everything scores a full 100 and the number
// stays comparable across providers.
var confidenceWeights = map[string]int{
	evidenceTitleExact:   40, // the provider matched this title, not a neighbor
	evidenceProbePassed:  35, // the playback probe reached the stream
	evidenceLangVerified: 15, // the language of the stream was confirmed
	evidenceMultiSource:  10, // more than one playable mirror
}

// serverConfidence computes the advisory score from data the merge already
// has. It never filters or reorders: callers attach it, then sort by the
// existing verdict rank.
func serverConfidence(s core.Server) (int, []string) {
	evidence := make([]string, 0, len(confidenceWeights))
	// A resolved server exists because the provider matched the title; the
	// per-provider matchers already reject wrong shows before this point.
	evidence = append(evidence, evidenceTitleExact)
	verdict := playbackVerdictRank(s)
	if verdict >= 2 { // direct or proxy: the stream itself answered
		evidence = append(evidence, evidenceProbePassed)
	}
	if s.Lang == "sub" || s.Lang == "dub" {
		evidence = append(evidence, evidenceLangVerified)
	}
	if len(s.Sources) > 1 {
		evidence = append(evidence, evidenceMultiSource)
	}
	score := 0
	for _, e := range evidence {
		score += confidenceWeights[e]
	}
	return score, evidence
}

// sourceIdentity is the stable identity of one playable offer inside a
// server: kind and label. Two mirrors of the same quality are one offer for
// ranking purposes, but the first mirror is kept, never the last, so the
// result does not depend on goroutine completion order.
func sourceIdentity(src core.Source) string {
	return src.Type + "\x00" + src.Quality
}

// dedupeServers removes duplicate servers deterministically and reports how
// many it merged. A duplicate keeps the first server's metadata (the merge
// path is fixed, so "first" means the higher-priority pool) and unions the
// unique playable offers of the later one, so a second mirror is preserved
// while an exact repeat is dropped.
func dedupeServers(servers []core.Server) ([]core.Server, int) {
	if len(servers) == 0 {
		return servers, 0
	}
	index := make(map[string]int, len(servers))
	out := make([]core.Server, 0, len(servers))
	merged := 0
	for _, srv := range servers {
		key := serverIdentity(srv)
		at, seen := index[key]
		if !seen {
			index[key] = len(out)
			out = append(out, srv)
			continue
		}
		merged++
		existing := &out[at]
		have := make(map[string]bool, len(existing.Sources))
		for _, src := range existing.Sources {
			have[sourceIdentity(src)] = true
		}
		for _, src := range srv.Sources {
			if have[sourceIdentity(src)] {
				continue
			}
			have[sourceIdentity(src)] = true
			existing.Sources = append(existing.Sources, src)
		}
		if len(srv.Downloads) > 0 && len(existing.Downloads) == 0 {
			existing.Downloads = srv.Downloads
		}
		if len(existing.Headers) == 0 && len(srv.Headers) > 0 {
			existing.Headers = srv.Headers
		}
	}
	return out, merged
}
