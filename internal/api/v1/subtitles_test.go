package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Aniraku/Aniraku-Backend/internal/subtitles"
)

// bareProvider is the smallest Provider that can serve a handler test. Its
// Download ignores the candidate ref, which is exactly what the handler needs:
// the ref never leaves the package.
type bareProvider struct{}

func (bareProvider) Name() string { return "bare" }
func (bareProvider) Health() subtitles.Health {
	return subtitles.Health{Provider: "bare"}
}
func (bareProvider) Search(context.Context, subtitles.Query) ([]subtitles.Candidate, error) {
	return []subtitles.Candidate{{
		Provider:   "bare",
		ExternalID: "42",
		Language:   "id",
		Release:    "Show.S01E03",
		Format:     "srt",
		Season:     1,
		Episode:    3,
	}}, nil
}
func (bareProvider) Download(context.Context, subtitles.Candidate) (subtitles.File, error) {
	return subtitles.File{
		Content:  []byte("1\n00:00:01,000 --> 00:00:02,000\nHalo dunia\n"),
		FileName: "Show.S01E03.id.srt",
		Format:   "srt",
		Language: "id",
		Provider: "bare",
	}, nil
}

func subtitleTestHandlers() *Handlers {
	return &Handlers{subtitles: subtitles.NewEngine(bareProvider{})}
}

func TestSearchSubtitles(t *testing.T) {
	h := subtitleTestHandlers()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/subtitles/search?tmdb_id=1&season=1&episode=3", nil)
	h.SearchSubtitles(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Candidates []subtitles.Candidate `json:"candidates"`
		Failed     []any                 `json:"failed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Candidates) != 1 || body.Candidates[0].ExternalID != "42" {
		t.Fatalf("unexpected body: %s", rec.Body)
	}
	if body.Candidates[0].Confidence == 0 {
		t.Fatal("ranking metadata should be present")
	}
	if strings.Contains(rec.Body.String(), "ref") {
		t.Fatalf("response leaks provider ref: %s", rec.Body)
	}
}

func TestSearchSubtitlesRequiresIdentity(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/subtitles/search", nil)
	subtitleTestHandlers().SearchSubtitles(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestSearchSubtitlesDisabled(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/subtitles/search?tmdb_id=1", nil)
	(&Handlers{}).SearchSubtitles(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestFetchSubtitleReturnsWebVTT(t *testing.T) {
	body := `{"provider":"bare","external_id":"42","language":"id","tmdb_id":1,"season":1,"episode":3}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subtitles/file", strings.NewReader(body))
	subtitleTestHandlers().FetchSubtitle(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/vtt") {
		t.Fatalf("content type = %q", ct)
	}
	if !strings.HasPrefix(rec.Body.String(), "WEBVTT\n") {
		t.Fatalf("body is not WebVTT: %q", rec.Body)
	}
	if rec.Header().Get("X-Subtitle-Provider") != "bare" {
		t.Fatal("missing attribution header")
	}
}

func TestFetchSubtitleRejectsUnknownCandidate(t *testing.T) {
	body := `{"provider":"bare","external_id":"9999","tmdb_id":1}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subtitles/file", strings.NewReader(body))
	subtitleTestHandlers().FetchSubtitle(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if rec.Header().Get("X-Subtitle-Reason") != "candidate_gone" {
		t.Fatalf("reason = %q", rec.Header().Get("X-Subtitle-Reason"))
	}
}

func TestFetchSubtitleRejectsUnknownProvider(t *testing.T) {
	body := `{"provider":"nope","external_id":"42"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subtitles/file", strings.NewReader(body))
	subtitleTestHandlers().FetchSubtitle(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// postSubtitleFile drives the fetch handler the way the router does.
func postSubtitleFile(h *Handlers, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/subtitles/file", strings.NewReader(body))
	h.FetchSubtitle(rec, req)
	return rec
}
