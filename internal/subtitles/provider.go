// Package subtitles searches external subtitle providers and fetches the
// chosen file. It owns no storage and no database: an adapter answers
// "candidates for this episode" and "the bytes for this candidate", and the
// caller decides what to persist.
//
// Language policy lives here as a constant, not as a convention: Indonesian is
// the only automatic target. A provider that has no Indonesian result returns
// nothing rather than substituting English.
package subtitles

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// AutoLanguage is the only language the product may select without the user
// asking for it. Fallback to English is a user preference, never automatic.
const AutoLanguage = "id"

const (
	// MaxFileBytes caps one downloaded subtitle. Real sidecars are tens of
	// KiB; 2 MiB already accommodates styled ASS with fonts inline.
	MaxFileBytes = 2 << 20
	// MaxSearchBytes caps a search response. A page of 30 results is small;
	// anything larger is a broken or hostile answer.
	MaxSearchBytes = 512 << 10
)

// Query is the provider-neutral search input. Fields are optional: an adapter
// uses the strongest identity it is given and falls back to titles. A missing
// tmdb/imdb id is normal here, because some donghua releases have neither.
type Query struct {
	AniListID int
	MALID     int
	TMDBID    int
	IMDbID    string // without the "tt" prefix, as both providers expect

	Season  int
	Episode int

	// Titles carry the canonical title first, then alternatives. Adapters
	// try them in order and stop at the first non-empty result.
	Titles []string
	// Release is a provider release name when the caller already knows it.
	Release string

	// Languages are ISO 639-1 codes. Empty means []string{AutoLanguage}.
	Languages []string
}

// LanguagesOrDefault returns the requested languages, defaulting to Indonesian.
func (q Query) LanguagesOrDefault() []string {
	if len(q.Languages) == 0 {
		return []string{AutoLanguage}
	}
	out := make([]string, 0, len(q.Languages))
	for _, l := range q.Languages {
		l = strings.ToLower(strings.TrimSpace(l))
		if l != "" {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return []string{AutoLanguage}
	}
	return out
}

// Candidate is one provider result, before any download. It carries no URL a
// client could use: ref is provider-private and only Download consumes it.
type Candidate struct {
	Provider   string `json:"provider"`
	ExternalID string `json:"external_id"`
	Language   string `json:"language"`
	Release    string `json:"release,omitempty"`
	Format     string `json:"format,omitempty"`
	Size       int64  `json:"size,omitempty"`
	FPS        string `json:"fps,omitempty"`

	Season          int  `json:"season,omitempty"`
	Episode         int  `json:"episode,omitempty"`
	HearingImpaired bool `json:"hearing_impaired,omitempty"`
	Forced          bool `json:"forced,omitempty"`
	HashMatch       bool `json:"hash_match,omitempty"`
	DownloadCount   int  `json:"download_count,omitempty"`

	// Confidence (0..100) and Notes are filled by Rank, never by an adapter:
	// they describe our judgement about the candidate, not the provider's
	// data. Notes are stable codes, not prose.
	Confidence int      `json:"confidence"`
	Notes      []string `json:"notes,omitempty"`

	// ref is the provider's download handle (a file id, or a relative path).
	// It is unexported so a handler cannot accidentally serialise it; the
	// provider's own Download resolves it.
	ref string
}

// File is a downloaded, still unprocessed subtitle. Content is the provider's
// bytes; validation, encoding normalisation and WebVTT conversion happen
// outside this package.
type File struct {
	Content    []byte
	FileName   string
	Format     string // provider-declared, unverified
	Language   string
	Provider   string
	Release    string
	ExternalID string
	HashMatch  bool
}

// Health is a snapshot for the admin surface. It deliberately exposes counts
// and timestamps only: no credentials, no provider bodies, no URLs.
type Health struct {
	Provider            string
	Open                bool
	ConsecutiveFailures int
	OpenUntil           time.Time
	LastErrorAt         time.Time
}

// Provider is the adapter contract. Every method must honour ctx and must
// return an *Error (never a raw transport error) so the caller can classify a
// failure without parsing prose.
type Provider interface {
	Name() string
	Search(ctx context.Context, q Query) ([]Candidate, error)
	Download(ctx context.Context, c Candidate) (File, error)
	Health() Health
}

// Error is a provider failure that is safe to log and safe to map onto a
// public reason code. It never carries a credential, a signed URL or a
// response body.
type Error struct {
	Provider string
	Op       string
	Status   int
	Code     string
}

func (e *Error) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("subtitles: %s %s failed (status %d, %s)", e.Provider, e.Op, e.Status, e.Code)
	}
	return fmt.Sprintf("subtitles: %s %s failed (%s)", e.Provider, e.Op, e.Code)
}

// IsNotFound reports whether a candidate or the provider's copy is gone, so a
// caller can invalidate a cached match instead of retrying forever.
func IsNotFound(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Status == 404
}
