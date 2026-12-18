package v1

import (
	"net/url"
	"strings"

	"github.com/Aniraku/Aniraku-Backend/internal/subtitles/vtt"
)

// The conversion and classification logic lives in internal/subtitles/vtt so
// the media gateway and the subtitle pipeline share one implementation. These
// wrappers keep the gateway's call sites and tests unchanged.

const subtitleMaxRead = vtt.MaxRead

// isImageSubtitlePath reports bitmap subtitle formats that cannot be turned
// into WebVTT text. They must not be relabeled text/vtt.
func isImageSubtitlePath(pathLower string) bool { return vtt.IsImagePath(pathLower) }

// playableSubtitle reports whether a subtitle track is worth offering to the
// client. Image-based bitmap tracks (FlixCloud ships a .sup) cannot be
// converted to WebVTT and Android's ExoPlayer does not render them, so the
// API omits them instead of listing a track that always fails. Empty URLs
// are dropped too. Everything else stays: the proxy normalizes ASS/SRT/SSA.
func playableSubtitle(rawURL string) bool {
	if strings.TrimSpace(rawURL) == "" {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	return !isImageSubtitlePath(strings.ToLower(u.Path))
}

// subtitleContentKind classifies a subtitle response by path/content type.
// Returns "" when the response is not a text subtitle we can normalize.
func subtitleContentKind(pathLower, contentType string) string {
	return vtt.Kind(pathLower, contentType)
}

// sniffSubtitleKind detects the format from the body when the URL/content
// type did not identify it (extension-less /captions endpoints).
func sniffSubtitleKind(body []byte) string { return vtt.Sniff(body) }

// subtitleToVTT normalizes SRT, ASS and SSA text to WebVTT. ok is false when
// the body is not a text subtitle we understand; callers then serve it
// unchanged.
func subtitleToVTT(body []byte, kind string) ([]byte, bool) { return vtt.Convert(body, kind) }
