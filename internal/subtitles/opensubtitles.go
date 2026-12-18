package subtitles

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OpenSubtitles is the adapter for the REST API at api.opensubtitles.com.
// The legacy XML-RPC endpoint is deliberately not implemented.
//
// Quotas that shape this file (opensubtitles.com/docs/api): login allows 1/s,
// 10/min, 30/h; downloads are metered per account; the API answers 406 (quota
// spent), 429 (too many requests) and 410 (file gone). Search is cheap,
// downloads are not, so Download is only called for an already-ranked
// candidate.

const (
	opensubtitlesAPI = "https://api.opensubtitles.com"
)

// OpenSubtitlesConfig configures the adapter. APIKey and UserAgent are
// mandatory (the API rejects requests without a User-Agent). Username/Password
// are optional: search works anonymously, downloads then bill the IP.
type OpenSubtitlesConfig struct {
	APIKey    string
	UserAgent string
	Username  string
	Password  string

	// BaseURL and Client exist for tests only. Client must not follow
	// redirects.
	BaseURL string
	Client  *http.Client
}

type OpenSubtitles struct {
	t   *transport
	cfg OpenSubtitlesConfig

	mu    sync.Mutex
	token string
}

func NewOpenSubtitles(cfg OpenSubtitlesConfig) (*OpenSubtitles, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, &Error{Provider: "opensubtitles", Op: "config", Code: "missing_api_key"}
	}
	if strings.TrimSpace(cfg.UserAgent) == "" {
		return nil, &Error{Provider: "opensubtitles", Op: "config", Code: "missing_user_agent"}
	}
	base := cfg.BaseURL
	hosts := []string{"dl.opensubtitles.com", "opensubtitles.com", "dl.opensubtitles.org"}
	if base == "" {
		base = opensubtitlesAPI
	} else if u, err := url.Parse(base); err == nil {
		// Test hook: a fake API plausibly serves its own download links.
		hosts = append(hosts, u.Host)
	}
	t := newTransport(transportConfig{
		provider: "opensubtitles",
		baseURL:  strings.TrimRight(base, "/"),
		headers: map[string]string{
			"Api-Key":    cfg.APIKey,
			"User-Agent": cfg.UserAgent,
		},
		// One token serves the whole process, so a slow bucket is free.
		ratePerSec:    1,
		burst:         1,
		timeout:       15 * time.Second,
		downloadHosts: hosts,
		client:        cfg.Client,
	})
	return &OpenSubtitles{t: t, cfg: cfg}, nil
}

func (o *OpenSubtitles) Name() string { return "opensubtitles" }

func (o *OpenSubtitles) Health() Health { return o.t.Health() }

func (o *OpenSubtitles) Search(ctx context.Context, q Query) ([]Candidate, error) {
	cands, err := o.search(ctx, q, false)
	if err != nil || len(cands) > 0 {
		return cands, err
	}
	// A donghua with a TMDB id but no subtitle keyed to it still has a
	// title; one retry is the difference between "nothing" and the file.
	if q.TMDBID > 0 || q.IMDbID != "" {
		if name := firstNonEmpty(q.Titles, []string{q.Release}); name != "" {
			return o.search(ctx, q, true)
		}
	}
	return cands, nil
}

func (o *OpenSubtitles) search(ctx context.Context, q Query, byTitle bool) ([]Candidate, error) {
	langs := q.LanguagesOrDefault()
	params := url.Values{}
	params.Set("languages", strings.Join(langs, ","))
	params.Set("order_by", "download_count")
	params.Set("order_direction", "desc")

	switch {
	case byTitle:
		params.Set("query", osQuery(firstNonEmpty(q.Titles, []string{q.Release})))
	case q.TMDBID > 0:
		params.Set("tmdb_id", strconv.Itoa(q.TMDBID))
		if q.Season > 0 {
			params.Set("season_number", strconv.Itoa(q.Season))
		}
		if q.Episode > 0 {
			params.Set("episode_number", strconv.Itoa(q.Episode))
		}
	case q.IMDbID != "":
		params.Set("imdb_id", strings.TrimPrefix(q.IMDbID, "tt"))
	case q.Season > 0:
		// Series without external ids still need the season filter.
		params.Set("season_number", strconv.Itoa(q.Season))
		if q.Episode > 0 {
			params.Set("episode_number", strconv.Itoa(q.Episode))
		}
		params.Set("query", osQuery(firstNonEmpty(q.Titles, []string{q.Release})))
	default:
		params.Set("query", osQuery(firstNonEmpty(q.Titles, []string{q.Release})))
	}

	var out osSearchResponse
	if err := o.t.getJSON(ctx, "/api/v1/subtitles", params, &out); err != nil {
		return nil, err
	}
	cands := make([]Candidate, 0, len(out.Data))
	for _, d := range out.Data {
		a := d.Attributes
		lang := strings.ToLower(strings.TrimSpace(a.Language))
		if !languageWanted(lang, langs) {
			continue
		}
		if q.Season > 0 && a.SeasonNumber > 0 && a.SeasonNumber != q.Season {
			continue
		}
		if q.Episode > 0 && a.EpisodeNumber > 0 && a.EpisodeNumber != q.Episode {
			continue
		}
		for _, f := range a.Files {
			if f.FileID <= 0 {
				continue
			}
			cands = append(cands, Candidate{
				Provider:        "opensubtitles",
				ExternalID:      strconv.Itoa(f.FileID),
				Language:        lang,
				Release:         a.Release,
				Format:          formatFromName(f.FileName),
				Season:          a.SeasonNumber,
				Episode:         a.EpisodeNumber,
				HearingImpaired: a.HearingImpaired,
				Forced:          a.ForeignPartsOnly,
				DownloadCount:   a.DownloadCount,
				Size:            a.FileSize,
				ref:             strconv.Itoa(f.FileID),
			})
		}
	}
	return cands, nil
}

func (o *OpenSubtitles) Download(ctx context.Context, c Candidate) (File, error) {
	if c.Provider != "opensubtitles" {
		return File{}, o.t.el("download", 0, "wrong_provider")
	}
	fileID, err := strconv.Atoi(c.ref)
	if err != nil || fileID <= 0 {
		return File{}, o.t.el("download", 0, "missing_ref")
	}
	var out osDownloadResponse
	if err := o.authorized(ctx, "/api/v1/download", map[string]any{"file_id": fileID}, &out); err != nil {
		return File{}, err
	}
	if out.Link == "" {
		return File{}, o.t.el("download", 0, "missing_link")
	}
	body, err := o.t.fetch(ctx, out.Link, MaxFileBytes)
	if err != nil {
		return File{}, err
	}
	return File{
		Content:    body,
		FileName:   out.FileName,
		Format:     formatFromName(out.FileName),
		Language:   c.Language,
		Provider:   "opensubtitles",
		Release:    c.Release,
		ExternalID: c.ExternalID,
		HashMatch:  c.HashMatch,
	}, nil
}

// authorized performs a token-bearing POST, logging in once and retrying once
// after a rejected token. Bounded so broken credentials cannot loop.
func (o *OpenSubtitles) authorized(ctx context.Context, path string, payload, out any) error {
	tok, err := o.ensureToken(ctx)
	if err != nil {
		return err
	}
	err = o.t.postJSONAuth(ctx, path, payload, tok, out)
	if e, ok := err.(*Error); ok && e.Status == http.StatusUnauthorized {
		o.clearToken()
		if tok, err = o.ensureToken(ctx); err != nil {
			return err
		}
		return o.t.postJSONAuth(ctx, path, payload, tok, out)
	}
	return err
}

func (o *OpenSubtitles) ensureToken(ctx context.Context) (string, error) {
	o.mu.Lock()
	tok := o.token
	o.mu.Unlock()
	if tok != "" {
		return tok, nil
	}
	if o.cfg.Username == "" || o.cfg.Password == "" {
		return "", &Error{Provider: "opensubtitles", Op: "login", Code: "missing_credentials"}
	}
	var out osLoginResponse
	payload := map[string]string{"username": o.cfg.Username, "password": o.cfg.Password}
	if err := o.t.postJSON(ctx, "/api/v1/login", payload, &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", o.t.el("login", 0, "missing_token")
	}
	o.mu.Lock()
	o.token = out.Token
	o.mu.Unlock()
	return out.Token, nil
}

func (o *OpenSubtitles) clearToken() {
	o.mu.Lock()
	o.token = ""
	o.mu.Unlock()
}

type osSearchResponse struct {
	TotalCount int `json:"total_count"`
	Data       []struct {
		Attributes struct {
			Language         string `json:"language"`
			DownloadCount    int    `json:"download_count"`
			HearingImpaired  bool   `json:"hearing_impaired"`
			ForeignPartsOnly bool   `json:"foreign_parts_only"`
			Release          string `json:"release"`
			SeasonNumber     int    `json:"season_number"`
			EpisodeNumber    int    `json:"episode_number"`
			FileSize         int64  `json:"filesize"`
			Files            []struct {
				FileID   int    `json:"file_id"`
				FileName string `json:"file_name"`
			} `json:"files"`
		} `json:"attributes"`
	} `json:"data"`
}

type osLoginResponse struct {
	Token string `json:"token"`
}

type osDownloadResponse struct {
	Link     string `json:"link"`
	FileName string `json:"file_name"`
}

func firstNonEmpty(lists ...[]string) string {
	for _, l := range lists {
		for _, v := range l {
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		}
	}
	return ""
}

func languageWanted(lang string, wanted []string) bool {
	for _, w := range wanted {
		if strings.EqualFold(w, lang) {
			return true
		}
	}
	return false
}

func formatFromName(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".srt"):
		return "srt"
	case strings.HasSuffix(n, ".vtt"):
		return "vtt"
	case strings.HasSuffix(n, ".ass"), strings.HasSuffix(n, ".ssa"):
		return "ass"
	case strings.HasSuffix(n, ".sub"):
		return "sub"
	default:
		return ""
	}
}

// osQuery lowercases a title. The API answers a mixed-case query with a 301 to
// the lowercased URL, and the guarded client refuses redirects, so the title
// retry would fail on every capitalised show name.
func osQuery(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
