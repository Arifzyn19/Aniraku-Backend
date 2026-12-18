package subtitles

import (
	"strings"
	"testing"
	"time"
)

const srtID = "1\n00:00:01,000 --> 00:00:02,500\nSaya tidak tahu apa yang akan kita lakukan, tapi ini adalah saat yang lebih baik. Kamu sudah ada dan mereka juga.\n"

const srtEN = "1\n00:00:01,000 --> 00:00:02,500\nThe answer is not what you think and that is fine with me. I know you have this, but they will just wait.\n"

func srtFile(lang, body string) File {
	return File{Content: []byte(body), FileName: "x.srt", Format: "srt", Language: lang, Provider: "test"}
}

func TestProcessSRTIndonesian(t *testing.T) {
	p, err := Process(srtFile("id", srtID))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !strings.HasPrefix(string(p.Content), "WEBVTT\n") {
		t.Fatalf("not webvtt: %q", p.Content)
	}
	if p.Cues != 1 || p.Duration != 2500*time.Millisecond {
		t.Fatalf("cues=%d duration=%v", p.Cues, p.Duration)
	}
	if p.LanguageSuspect || p.Detected != "id" || len(p.Warnings) != 0 {
		t.Fatalf("unexpected verdict: %+v", p)
	}
}

func TestProcessFlagsEnglishClaimedAsIndonesian(t *testing.T) {
	p, err := Process(srtFile("id", srtEN))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !p.LanguageSuspect || p.Detected != "en" {
		t.Fatalf("want suspect en, got %+v", p)
	}
	if p.Language != "id" {
		t.Fatal("the provider's claim must not be rewritten")
	}
	if len(p.Warnings) != 1 || p.Warnings[0] != "language_suspect:en" {
		t.Fatalf("warnings = %v", p.Warnings)
	}
}

func TestProcessShortTextHasNoOpinion(t *testing.T) {
	p, err := Process(srtFile("id", "1\n00:00:01,000 --> 00:00:02,000\nHalo\n"))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if p.Detected != "" || p.LanguageSuspect {
		t.Fatalf("short text must not be judged: %+v", p)
	}
}

func TestProcessUTF16WithoutBOM(t *testing.T) {
	var b []byte
	for _, r := range srtID {
		b = append(b, byte(r), 0) // UTF-16LE of ASCII
	}
	p, err := Process(File{Content: b, Format: "srt", Language: "id"})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if p.Cues != 1 {
		t.Fatalf("cues = %d", p.Cues)
	}
}

func TestProcessRejects(t *testing.T) {
	cases := []struct {
		name string
		file File
		code string
	}{
		{"empty", File{}, "empty_body"},
		{"binary", File{Content: []byte{0x00, 0x01, 0x02, 0x03}, Format: "srt"}, "binary"},
		{"not utf8", File{Content: []byte{0xc3, 0x28, 0x41}, Format: "srt"}, "not_utf8"},
		{"image", File{Content: []byte("stuff"), Format: "idx"}, "image_subtitle"},
		{"garbage", File{Content: []byte("not a subtitle at all"), Format: "srt"}, "unsupported_format"},
		{"backwards", File{Content: []byte("1\n00:00:09,000 --> 00:00:01,000\nhi\n"), Format: "srt"}, "invalid_timing_range"},
		{"no cues", File{Content: []byte("WEBVTT\n\nhello\n"), Format: "vtt"}, "no_cues"},
	}
	for _, tc := range cases {
		_, err := Process(tc.file)
		e, ok := err.(*Error)
		if !ok || e.Code != tc.code {
			t.Errorf("%s: got %v, want code %s", tc.name, err, tc.code)
		}
	}
}

func TestProcessASSCountsCues(t *testing.T) {
	ass := `[Script Info]
Title: x
[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Saya tidak tahu apa yang akan kita lakukan.
Dialogue: 0,0:00:03.50,0:00:04.00,Default,,0,0,0,,{\i1}Kamu sudah ada{\i0} dan mereka juga.
`
	p, err := Process(File{Content: []byte(ass), Format: "ass", Language: "id"})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if p.Cues != 2 || p.Duration != 4*time.Second {
		t.Fatalf("cues=%d duration=%v", p.Cues, p.Duration)
	}
	if strings.Contains(string(p.Content), `{\i1}`) {
		t.Fatal("ASS override tags must not survive conversion")
	}
}

func TestProcessAcceptsVTTWithCueSettings(t *testing.T) {
	p, err := Process(File{
		Content:  []byte("WEBVTT\n\n00:01.000 --> 00:02.000 align:start position:10%\nHi\n"),
		Format:   "vtt",
		Language: "id",
	})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if p.Cues != 1 || p.Duration != 2*time.Second {
		t.Fatalf("cues=%d duration=%v", p.Cues, p.Duration)
	}
}
