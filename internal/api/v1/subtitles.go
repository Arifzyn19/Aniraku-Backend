package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Aniraku/Aniraku-Backend/internal/auth"
	"github.com/Aniraku/Aniraku-Backend/internal/config"
	"github.com/Aniraku/Aniraku-Backend/internal/subtitles"
)

// Subtitle discovery is deliberately two routes and no persistence yet:
//
//	GET  /api/v1/subtitles/search   ranked candidates for an episode
//	POST /api/v1/subtitles/file     the chosen candidate, as WebVTT
//
// There is no table and no bucket behind them, so a deployment with no provider
// keys answers 503 instead of pretending nothing exists. When a client asks, it
// passes the identity it already has (tmdb/anilist id + season/episode); the
// server never accepts a provider URL.

// newSubtitleEngine wires the adapters that have credentials. An adapter whose
// key is missing is simply absent, so one provider can be enabled alone.
func newSubtitleEngine(cfg *config.Config, client *http.Client) *subtitles.Engine {
	c := cfg.Subtitles
	var providers []subtitles.Provider
	if c.OpenSubtitlesAPIKey != "" {
		userAgent := strings.TrimSpace(c.OpenSubtitlesUserAgent)
		if userAgent == "" {
			// The API rejects requests without a User-Agent that names the
			// application; a generic one gets rate limited harder.
			userAgent = "Aoyami/" + Version
		}
		if ad, err := subtitles.NewOpenSubtitles(subtitles.OpenSubtitlesConfig{
			APIKey:    c.OpenSubtitlesAPIKey,
			UserAgent: userAgent,
			Username:  c.OpenSubtitlesUsername,
			Password:  c.OpenSubtitlesPassword,
			Client:    client,
		}); err == nil {
			providers = append(providers, ad)
		}
	}
	if c.SubDLAPIKey != "" {
		if ad, err := subtitles.NewSubDL(subtitles.SubDLConfig{
			APIKey: c.SubDLAPIKey,
			Client: client,
		}); err == nil {
			providers = append(providers, ad)
		}
	}
	if len(providers) == 0 {
		return nil
	}
	return subtitles.NewEngine(providers...)
}

// SearchSubtitles answers GET /api/v1/subtitles/search.
func (h *Handlers) SearchSubtitles(w http.ResponseWriter, r *http.Request) {
	if h.subtitles == nil {
		h.respondError(w, http.StatusServiceUnavailable, "subtitle providers are not configured")
		return
	}
	q, ok := subtitleQueryFromRequest(r)
	if !ok {
		h.respondError(w, http.StatusBadRequest, "anilist_id, tmdb_id, imdb_id or title is required")
		return
	}
	res, err := h.subtitles.Search(r.Context(), q)
	if err != nil {
		h.respondError(w, http.StatusGatewayTimeout, "subtitle search was canceled")
		return
	}
	if res.Candidates == nil {
		res.Candidates = []subtitles.Candidate{}
	}
	if res.Failed == nil {
		res.Failed = []subtitles.ProviderFailure{}
	}
	h.respondJSON(w, http.StatusOK, res)
}

// subtitleFetchRequest identifies one already-chosen candidate. The client
// echoes back identity plus the provider/external id from a search result; it
// cannot supply a URL, and the server re-resolves the candidate by searching
// again, so nothing provider-signed reaches the client.
type subtitleFetchRequest struct {
	Provider   string `json:"provider"`
	ExternalID string `json:"external_id"`
	Language   string `json:"language"`

	AniListID int      `json:"anilist_id"`
	TMDBID    int      `json:"tmdb_id"`
	IMDbID    string   `json:"imdb_id"`
	Season    int      `json:"season"`
	Episode   int      `json:"episode"`
	Release   string   `json:"release"`
	Titles    []string `json:"titles"`
}

// FetchSubtitle answers POST /api/v1/subtitles/file with WebVTT.
func (h *Handlers) FetchSubtitle(w http.ResponseWriter, r *http.Request) {
	if h.subtitles == nil {
		h.respondError(w, http.StatusServiceUnavailable, "subtitle providers are not configured")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req subtitleFetchRequest
	if err := dec.Decode(&req); err != nil {
		h.respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	req.Provider = strings.TrimSpace(req.Provider)
	req.ExternalID = strings.TrimSpace(req.ExternalID)
	if req.Provider == "" || req.ExternalID == "" {
		h.respondError(w, http.StatusBadRequest, "provider and external_id are required")
		return
	}
	if ok, retryAfter := h.subtitleQuota.allow(auth.GetUserID(r.Context()), time.Now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
		w.Header().Set("X-Subtitle-Reason", "user_quota")
		h.respondError(w, http.StatusTooManyRequests, "subtitle download limit reached")
		return
	}

	provider, ok := h.subtitles.Provider(req.Provider)
	if !ok {
		h.respondError(w, http.StatusNotFound, "unknown subtitle provider")
		return
	}

	q, ok := subtitleQueryFromRequest(r)
	if !ok {
		q = subtitles.Query{
			AniListID: req.AniListID,
			TMDBID:    req.TMDBID,
			IMDbID:    strings.TrimPrefix(req.IMDbID, "tt"),
			Season:    req.Season,
			Episode:   req.Episode,
			Release:   req.Release,
			Titles:    req.Titles,
		}
	}
	if lang := strings.TrimSpace(req.Language); lang != "" {
		q.Languages = []string{lang}
	}

	// Re-resolve the candidate: this is what keeps refs server-side and lets
	// a stale id fail cleanly instead of fetching an arbitrary provider path.
	res, err := h.subtitles.Search(r.Context(), q)
	if err != nil {
		h.respondError(w, http.StatusGatewayTimeout, "subtitle search was canceled")
		return
	}
	var chosen *subtitles.Candidate
	for i := range res.Candidates {
		c := &res.Candidates[i]
		if c.Provider == req.Provider && c.ExternalID == req.ExternalID {
			chosen = c
			break
		}
	}
	if chosen == nil {
		w.Header().Set("X-Subtitle-Reason", "candidate_gone")
		h.respondError(w, http.StatusNotFound, "subtitle candidate is no longer available")
		return
	}

	file, err := provider.Download(r.Context(), *chosen)
	if err != nil {
		w.Header().Set("X-Subtitle-Reason", subtitleReason(err))
		h.respondError(w, http.StatusBadGateway, "subtitle provider failed")
		return
	}
	processed, err := subtitles.Process(file)
	if err != nil {
		w.Header().Set("X-Subtitle-Reason", subtitleReason(err))
		h.respondError(w, http.StatusUnprocessableEntity, "subtitle file was rejected")
		return
	}

	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("X-Subtitle-Provider", chosen.Provider)
	w.Header().Set("X-Subtitle-Language", chosen.Language)
	if processed.LanguageSuspect {
		w.Header().Set("X-Subtitle-Suspect", "true")
	}
	w.WriteHeader(http.StatusOK)
	w.Write(processed.Content)
}

// subtitleQueryFromRequest reads the identity a client already knows. The
// language defaults to Indonesian and an explicit `lang` is optional; there is
// no "auto" that silently becomes English.
func subtitleQueryFromRequest(r *http.Request) (subtitles.Query, bool) {
	v := r.URL.Query()
	q := subtitles.Query{
		AniListID: atoiDefault(v.Get("anilist_id")),
		TMDBID:    atoiDefault(v.Get("tmdb_id")),
		IMDbID:    strings.TrimPrefix(strings.TrimSpace(v.Get("imdb_id")), "tt"),
		Season:    atoiDefault(v.Get("season")),
		Episode:   atoiDefault(v.Get("episode")),
		Release:   strings.TrimSpace(v.Get("release")),
	}
	for _, t := range v["title"] {
		if t = strings.TrimSpace(t); t != "" {
			q.Titles = append(q.Titles, t)
		}
	}
	if lang := strings.TrimSpace(v.Get("lang")); lang != "" {
		q.Languages = []string{lang}
	}
	return q, q.AniListID > 0 || q.TMDBID > 0 || q.IMDbID != "" || len(q.Titles) > 0
}

func atoiDefault(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// subtitleReason extracts the reason code for a response header. A provider
// error carries a stable code; anything else is opaque on purpose.
func subtitleReason(err error) string {
	if e, ok := err.(*subtitles.Error); ok && e.Code != "" {
		return e.Code
	}
	return "failed"
}
