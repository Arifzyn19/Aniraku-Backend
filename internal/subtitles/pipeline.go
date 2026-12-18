package subtitles

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Aniraku/Aniraku-Backend/internal/subtitles/vtt"
)

// Process turns a downloaded provider file into something we are willing to
// store and serve: valid UTF-8 text, WebVTT, parseable cue timings, and a
// separate opinion about whether the text really is in the language the
// provider claimed.
//
// It never rewrites a language claim. A mismatch is reported as a suspect flag
// so the caller can decide, because guessing wrong and silently serving English
// to an Indonesian viewer is the one failure the product cannot absorb.

const (
	// minDetectTokens is the number of recognised words needed before the
	// detector is allowed to have an opinion. Below that, a 20-word cue
	// list with two stopwords proves nothing.
	minDetectTokens = 12
	// languageMargin is how far ahead the winning language must be.
	languageMargin = 3
)

// Processed is a validated subtitle. Content is always WebVTT.
type Processed struct {
	Content []byte

	// Language is the provider's claim, normalised to a lower-case code.
	Language string
	// Detected is our own guess ("" when the text was too short to judge).
	Detected string
	// LanguageSuspect is set when Detected is confident and differs from
	// Language. It is a warning, not a rejection: the caller stores the file
	// with the flag and can hide it behind a preference.
	LanguageSuspect bool

	Cues     int
	Duration time.Duration
	Warnings []string
}

// Process validates and converts one file. The returned error is always an
// *Error with a reason code, so a caller can store the decision.
func Process(f File) (Processed, error) {
	if len(f.Content) == 0 {
		return Processed{}, reject(f, "empty_body")
	}
	if len(f.Content) > MaxFileBytes {
		return Processed{}, reject(f, "body_too_large")
	}

	text, code := decodeText(f.Content)
	if code != "" {
		return Processed{}, reject(f, code)
	}

	kind := strings.ToLower(strings.TrimSpace(f.Format))
	switch kind {
	case "sub", "sup", "idx", "pgs":
		// Bitmap subtitle: no text to convert. `.sub` is ambiguous
		// (MicroDVD text vs VobSub bitmap), so sniff before rejecting.
		if kind != "sub" {
			return Processed{}, reject(f, "image_subtitle")
		}
		if sniffed := vtt.Sniff([]byte(text)); sniffed != "" {
			kind = sniffed
		} else {
			return Processed{}, reject(f, "image_subtitle")
		}
	case "":
		kind = vtt.Sniff([]byte(text))
	}

	content, ok := vtt.Convert([]byte(text), kind)
	if !ok {
		return Processed{}, reject(f, "unsupported_format")
	}

	cues, duration, code := inspectVTT(string(content))
	if code != "" {
		return Processed{}, reject(f, code)
	}

	out := Processed{
		Content:  content,
		Language: strings.ToLower(strings.TrimSpace(f.Language)),
		Cues:     cues,
		Duration: duration,
	}
	if detected, confident := detectLanguage(text); confident {
		out.Detected = detected
		if out.Language != "" && detected != out.Language {
			out.LanguageSuspect = true
			out.Warnings = append(out.Warnings, "language_suspect:"+detected)
		}
	}
	return out, nil
}

func reject(f File, code string) *Error {
	p := f.Provider
	if p == "" {
		p = "local"
	}
	return &Error{Provider: p, Op: "process", Code: code}
}

// decodeText converts UTF-16 (BOM-marked) to UTF-8 and rejects anything that is
// not text. Subtitle files in the wild are frequently UTF-16LE with no BOM, so
// the NUL-byte shape is also recognised.
func decodeText(b []byte) (string, string) {
	switch {
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return utf16ToString(b[2:], false), ""
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return utf16ToString(b[2:], true), ""
	}
	if looksUTF16(b) {
		// No BOM: alternate NULs mean UTF-16LE.
		return utf16ToString(b, false), ""
	}
	if !utf8.Valid(b) {
		return "", "not_utf8"
	}
	s := strings.TrimPrefix(string(b), "\ufeff")
	if strings.ContainsRune(s, 0) {
		return "", "binary"
	}
	return s, ""
}

func utf16ToString(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return strings.TrimPrefix(string(utf16.Decode(u)), "\ufeff")
}

// looksUTF16 reports the classic no-BOM shape: an ASCII-heavy file where every
// other byte is NUL.
func looksUTF16(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	n := len(b)
	if n%2 != 0 {
		n--
	}
	var evenNul, oddNul int
	for i := 0; i < n; i += 2 {
		if b[i] == 0 {
			evenNul++
		}
		if b[i+1] == 0 {
			oddNul++
		}
	}
	pairs := n / 2
	return (evenNul*2 > pairs && oddNul == 0) || (oddNul*2 > pairs && evenNul == 0)
}

// inspectVTT counts cues and finds the last end timestamp, rejecting a body
// whose timings do not parse or run backwards.
func inspectVTT(text string) (cues int, duration time.Duration, code string) {
	for _, line := range strings.Split(text, "\n") {
		i := strings.Index(line, "-->")
		if i < 0 {
			continue
		}
		startRaw := strings.TrimSpace(line[:i])
		endRaw := strings.TrimSpace(line[i+3:])
		// A VTT timing line may carry cue settings after the end time.
		if sp := strings.IndexByte(endRaw, ' '); sp >= 0 {
			endRaw = endRaw[:sp]
		}
		start, ok := parseVTTTime(startRaw)
		if !ok {
			return 0, 0, "malformed_timing"
		}
		end, ok := parseVTTTime(endRaw)
		if !ok {
			return 0, 0, "malformed_timing"
		}
		if end < start {
			return 0, 0, "invalid_timing_range"
		}
		if end > duration {
			duration = end
		}
		cues++
	}
	if cues == 0 {
		return 0, 0, "no_cues"
	}
	return cues, duration, ""
}

func parseVTTTime(s string) (time.Duration, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var h, m int
	var err error
	rest := parts[len(parts)-1]
	if len(parts) == 3 {
		if h, err = strconv.Atoi(parts[0]); err != nil || h < 0 {
			return 0, false
		}
		parts = parts[1:]
	}
	if m, err = strconv.Atoi(parts[0]); err != nil || m < 0 || m > 59 {
		return 0, false
	}
	dot := strings.IndexByte(rest, '.')
	if dot < 0 {
		return 0, false
	}
	sec, err := strconv.Atoi(rest[:dot])
	if err != nil || sec < 0 || sec > 59 {
		return 0, false
	}
	frac := rest[dot+1:]
	if len(frac) != 3 {
		return 0, false
	}
	ms, err := strconv.Atoi(frac)
	if err != nil || ms < 0 {
		return 0, false
	}
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute +
		time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond, true
}

// Language detection by stopwords. It is intentionally crude and intentionally
// conservative: two languages, a minimum token count and a margin, so it has no
// opinion on short or ambiguous text. A real classifier would be a dependency
// and a model file, which is not worth it to answer "is this English?".
var (
	indonesianWords = map[string]struct{}{
		"dan": {}, "yang": {}, "dengan": {}, "tidak": {}, "untuk": {}, "ini": {},
		"itu": {}, "dari": {}, "akan": {}, "kita": {}, "kamu": {}, "saya": {},
		"adalah": {}, "bisa": {}, "sudah": {}, "ada": {}, "tapi": {}, "juga": {},
		"lebih": {}, "saat": {}, "mereka": {}, "karena": {}, "kalau": {}, "aku": {},
		"apa": {}, "saja": {}, "harus": {}, "masih": {}, "hanya": {}, "jangan": {},
	}
	englishWords = map[string]struct{}{
		"the": {}, "and": {}, "you": {}, "that": {}, "with": {}, "this": {},
		"have": {}, "not": {}, "are": {}, "but": {}, "for": {}, "was": {},
		"what": {}, "your": {}, "they": {}, "from": {}, "will": {}, "just": {},
		"can": {}, "there": {}, "about": {}, "would": {}, "know": {}, "right": {},
		"it's": {}, "don't": {}, "i'm": {}, "we're": {}, "let's": {}, "okay": {},
	}
)

func detectLanguage(text string) (string, bool) {
	var id, en int
	for _, tok := range strings.FieldsFunc(strings.ToLower(stripVTTMarkup(text)), isWordSeparator) {
		if _, ok := indonesianWords[tok]; ok {
			id++
		}
		if _, ok := englishWords[tok]; ok {
			en++
		}
	}
	switch {
	case id+en < minDetectTokens:
		return "", false
	case id >= en+languageMargin:
		return "id", true
	case en >= id+languageMargin:
		return "en", true
	default:
		return "", false
	}
}

// stripVTTMarkup removes tags and timings so cue syntax cannot vote.
func stripVTTMarkup(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	out := b.String()
	out = strings.ReplaceAll(out, "-->", " ")
	return out
}

func isWordSeparator(r rune) bool {
	return !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && r != '\'' && r != '-'
}
