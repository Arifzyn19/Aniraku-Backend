// Command subtitle-probe answers one question with real provider traffic:
// does this episode have an Indonesian subtitle, and which provider has it?
//
// It is a probe, not a tool: no database, no storage, no output file. Keys come
// from the environment and are never printed, and the output is one line per
// candidate so it can be pasted into a decision log.
//
//	ANIRAKU_OPENSUBTITLES_API_KEY=... ANIRAKU_SUBDL_API_KEY=... \
//	  go run ./cmd/subtitle-probe -tmdb 95479 -season 1 -episode 1
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Aniraku/Aniraku-Backend/internal/subtitles"
)

func main() {
	tmdb := flag.Int("tmdb", 0, "TMDB id (TV)")
	imdb := flag.String("imdb", "", "IMDb id, with or without tt prefix")
	anilist := flag.Int("anilist", 0, "AniList id (search only, no episode filter)")
	season := flag.Int("season", 1, "season number")
	episode := flag.Int("episode", 1, "episode number")
	lang := flag.String("lang", subtitles.AutoLanguage, "ISO 639-1 language")
	titleFlag := flag.String("title", "", "comma-separated titles when no external id is known")
	timeout := flag.Duration("timeout", 90*time.Second, "overall deadline")
	flag.Parse()

	if *tmdb == 0 && *imdb == "" && *anilist == 0 && *titleFlag == "" {
		fmt.Fprintln(os.Stderr, "need -tmdb, -imdb, -anilist or -title")
		os.Exit(2)
	}

	engine := buildEngine()
	if engine == nil {
		fmt.Fprintln(os.Stderr, "no provider key set: ANIRAKU_OPENSUBTITLES_API_KEY and/or ANIRAKU_SUBDL_API_KEY")
		os.Exit(2)
	}

	q := subtitles.Query{
		AniListID: *anilist,
		TMDBID:    *tmdb,
		IMDbID:    strings.TrimPrefix(*imdb, "tt"),
		Season:    *season,
		Episode:   *episode,
		Languages: []string{*lang},
	}
	for _, t := range strings.Split(*titleFlag, ",") {
		if t = strings.TrimSpace(t); t != "" {
			q.Titles = append(q.Titles, t)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	res, err := engine.Search(ctx, q)
	if err != nil {
		fmt.Fprintf(os.Stderr, "search failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("query tmdb=%d s=%d e=%d lang=%s\n", *tmdb, *season, *episode, *lang)
	fmt.Printf("candidates=%d failed=%d cached=%v\n", len(res.Candidates), len(res.Failed), res.Cached)
	for _, f := range res.Failed {
		fmt.Printf("  provider %s failed: %s\n", f.Provider, f.Code)
	}
	for _, c := range res.Candidates {
		fmt.Printf("  %-14s %-8s conf=%3d cues-unknown format=%-4s release=%q id=%s\n",
			c.Provider, c.Language, c.Confidence, c.Format, c.Release, c.ExternalID)
	}
	for _, h := range engine.Health() {
		fmt.Printf("health %s open=%v failures=%d\n", h.Provider, h.Open, h.ConsecutiveFailures)
	}
	if len(res.Candidates) == 0 {
		// Non-zero so a script can tell "nothing found" from "worked".
		os.Exit(3)
	}
}

// buildEngine wires whichever adapters have credentials. A missing key is not
// an error; a deployment may run one provider only.
func buildEngine() *subtitles.Engine {
	var providers []subtitles.Provider
	if key := os.Getenv("ANIRAKU_OPENSUBTITLES_API_KEY"); key != "" {
		ua := os.Getenv("ANIRAKU_OPENSUBTITLES_USER_AGENT")
		if ua == "" {
			ua = "Aoyami-subtitle-probe"
		}
		ad, err := subtitles.NewOpenSubtitles(subtitles.OpenSubtitlesConfig{
			APIKey:    key,
			UserAgent: ua,
			Username:  os.Getenv("ANIRAKU_OPENSUBTITLES_USERNAME"),
			Password:  os.Getenv("ANIRAKU_OPENSUBTITLES_PASSWORD"),
		})
		if err == nil {
			providers = append(providers, ad)
		}
	}
	if key := os.Getenv("ANIRAKU_SUBDL_API_KEY"); key != "" {
		if ad, err := subtitles.NewSubDL(subtitles.SubDLConfig{APIKey: key}); err == nil {
			providers = append(providers, ad)
		}
	}
	if len(providers) == 0 {
		return nil
	}
	return subtitles.NewEngine(providers...)
}
