package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SubDL is the adapter for api.subdl.com. Free keys are limited to 2,000
// requests per day and anonymous downloads to 300 per day per IP, so the
// search call is the scarce resource: one query per episode, never one per
// title variant.
//
// SubDL returns its download URL as a relative path into a zip archive. The
// adapter unpacks the first subtitle file inside it, because a zip is not a
// subtitle and the caller must not have to know that.

const (
	subdlAPI      = "https://api.subdl.com"
	subdlDownload = "dl.subdl.com"
)

type SubDLConfig struct {
	APIKey string

	// BaseURL, DownloadHost and Client exist for tests only.
	BaseURL      string
	DownloadHost string
	Client       *http.Client
}

type SubDL struct {
	t    *transport
	cfg  SubDLConfig
	host string
}

func NewSubDL(cfg SubDLConfig) (*SubDL, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, &Error{Provider: "subdl", Op: "config", Code: "missing_api_key"}
	}
	base := cfg.BaseURL
	if base == "" {
		base = subdlAPI
	}
	hosts := []string{subdlDownload, "subdl.com"}
	if cfg.DownloadHost != "" {
		hosts = append(hosts, cfg.DownloadHost)
	}
	t := newTransport(transportConfig{
		provider:      "subdl",
		baseURL:       strings.TrimRight(base, "/"),
		timeout:       10 * time.Second,
		ratePerSec:    1,
		burst:         2,
		downloadHosts: hosts,
		client:        cfg.Client,
	})
	host := subdlDownload
	if cfg.DownloadHost != "" {
		host = cfg.DownloadHost
	}
	return &SubDL{t: t, cfg: cfg, host: host}, nil
}

func (s *SubDL) Name() string { return "subdl" }

func (s *SubDL) Health() Health { return s.t.Health() }

func (s *SubDL) Search(ctx context.Context, q Query) ([]Candidate, error) {
	cands, err := s.search(ctx, q, false)
	if err != nil {
		return nil, err
	}
	if len(cands) > 0 {
		return cands, nil
	}
	// Donghua and long-running anime often have no TMDB/IMDb mapping on
	// SubDL, or the mapping exists without episodes. One title retry is
	// cheap (the free key allows 2,000 searches a day) and is the
	// difference between "nothing" and the actual file.
	if q.TMDBID > 0 || q.IMDbID != "" {
		if name := firstNonEmpty(q.Titles, []string{q.Release}); name != "" {
			return s.search(ctx, q, true)
		}
	}
	return cands, nil
}

func (s *SubDL) search(ctx context.Context, q Query, byTitle bool) ([]Candidate, error) {
	params := url.Values{}
	params.Set("api_key", s.cfg.APIKey)
	params.Set("languages", strings.ToUpper(strings.Join(q.LanguagesOrDefault(), ",")))
	if byTitle {
		params.Set("film_name", firstNonEmpty(q.Titles, []string{q.Release}))
	} else if q.TMDBID > 0 {
		params.Set("tmdb_id", strconv.Itoa(q.TMDBID))
	} else if q.IMDbID != "" {
		params.Set("imdb_id", strings.TrimPrefix(q.IMDbID, "tt"))
	} else {
		name := firstNonEmpty(q.Titles, []string{q.Release})
		if name == "" {
			return nil, nil
		}
		params.Set("film_name", name)
	}
	if q.Season > 0 && q.Episode > 0 {
		params.Set("season_number", strconv.Itoa(q.Season))
		params.Set("episode_number", strconv.Itoa(q.Episode))
		params.Set("type", "tv")
	}

	var out subdlResponse
	if err := s.t.getJSON(ctx, "/api/v1/subtitles", params, &out); err != nil {
		return nil, err
	}
	if !out.Status {
		return nil, s.t.el("search", 0, "rejected")
	}
	langs := q.LanguagesOrDefault()
	cands := make([]Candidate, 0, len(out.Subtitles))
	for _, r := range out.Subtitles {
		lang := strings.ToLower(strings.TrimSpace(r.Language))
		if !languageWanted(lang, langs) {
			continue
		}
		if q.Season > 0 && r.Season > 0 && r.Season != q.Season {
			continue
		}
		if q.Episode > 0 && r.Episode > 0 && r.Episode != q.Episode {
			continue
		}
		if r.URL == "" {
			continue
		}
		release := strings.TrimSuffix(r.Name, formatExt(r.Name))
		cands = append(cands, Candidate{
			Provider:   "subdl",
			ExternalID: publicRef(r.URL),
			Language:   lang,
			Release:    release,
			Format:     formatFromName(r.Name),
			Season:     r.Season,
			Episode:    r.Episode,
			Forced:     r.Forced,
			// SubDL has no download counter we can rank on.
			ref: r.URL,
		})
	}
	return cands, nil
}

func (s *SubDL) Download(ctx context.Context, c Candidate) (File, error) {
	if c.Provider != "subdl" {
		return File{}, s.t.el("download", 0, "wrong_provider")
	}
	if !strings.HasPrefix(c.ref, "/") {
		return File{}, s.t.el("download", 0, "missing_ref")
	}
	link := "https://" + s.host + c.ref
	body, err := s.t.fetch(ctx, link, MaxFileBytes)
	if err != nil {
		return File{}, err
	}
	// A zip is the normal answer; a bare .srt is also possible.
	content, name := body, c.Release
	if isZip(body) {
		content, name, err = firstSubtitleInZip(body)
		if err != nil {
			return File{}, err
		}
	}
	format := formatFromName(name)
	if format == "" {
		format = formatByNameOrContent(name, content)
	}
	return File{
		Content:    content,
		FileName:   name,
		Format:     format,
		Language:   c.Language,
		Provider:   "subdl",
		Release:    c.Release,
		ExternalID: c.ExternalID,
		HashMatch:  c.HashMatch,
	}, nil
}

type subdlResponse struct {
	Status    bool `json:"status"`
	Subtitles []struct {
		Name     string `json:"name"`
		Language string `json:"language"`
		URL      string `json:"url"`
		Season   int    `json:"season"`
		Episode  int    `json:"episode"`
		Forced   bool   `json:"forced"`
	} `json:"subtitles"`
}

// publicRef strips a query or fragment a provider may embed in a download
// path: SubDL returns "/subtitle/x.zip?api_key=...", and that key is ours. The
// value reaches clients as external_id, so it must never carry credentials.
func publicRef(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		return raw[:i]
	}
	return raw
}

func isZip(b []byte) bool {
	return len(b) > 3 && b[0] == 'P' && b[1] == 'K' && b[2] == 3 && b[3] == 4
}

// firstSubtitleInZip returns the first subtitle file in the archive. Entries
// are read, never extracted, so a zip-slip path is harmless; the entry name is
// still reduced to its base to keep it out of logs and filenames.
func firstSubtitleInZip(data []byte) ([]byte, string, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", &Error{Provider: "subdl", Op: "download", Code: "malformed_archive"}
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := baseName(f.Name)
		if formatFromName(name) == "" {
			continue
		}
		if f.UncompressedSize64 > MaxFileBytes {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, "", &Error{Provider: "subdl", Op: "download", Code: "malformed_archive"}
		}
		body, err := io.ReadAll(io.LimitReader(rc, MaxFileBytes+1))
		rc.Close()
		if err != nil || len(body) == 0 {
			continue
		}
		if len(body) > MaxFileBytes {
			return nil, "", &Error{Provider: "subdl", Op: "download", Code: "body_too_large"}
		}
		return body, name, nil
	}
	return nil, "", &Error{Provider: "subdl", Op: "download", Code: "no_subtitle_in_archive"}
}

func baseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	return p
}

func formatExt(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return ""
	}
	return name[i:]
}

// formatByNameOrContent sniffs the format when the archive gave no extension.
func formatByNameOrContent(name string, content []byte) string {
	if f := formatFromName(name); f != "" {
		return f
	}
	head := strings.ToLower(string(content[:min(len(content), 512)]))
	switch {
	case strings.Contains(head, "[script info]"):
		return "ass"
	case strings.HasPrefix(head, "webvtt"):
		return "vtt"
	case strings.Contains(head, "-->"):
		return "srt"
	default:
		return ""
	}
}
