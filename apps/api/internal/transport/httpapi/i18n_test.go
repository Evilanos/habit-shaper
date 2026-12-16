package httpapi

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// errorCall matches the lines where a user-facing message is written.
var errorCall = regexp.MustCompile(`errs\.add\(|New(Validation|Conflict|Unauthorized)\(|badRequest\(|writeErr\(|map\[string\]string\{"`)
var stringLiteral = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)

// TestEveryMessageIsTranslated fails when a message reaches a user without an
// Indonesian translation. It reads the source rather than a hand-kept list,
// so adding `errs.add("x", "New message")` without a catalog entry turns the
// build red.
func TestEveryMessageIsTranslated(t *testing.T) {
	files, _ := filepath.Glob("../../service/*.go")
	local, _ := filepath.Glob("*.go")
	files = append(files, local...)

	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(src), "\n") {
			if !errorCall.MatchString(line) {
				continue
			}
			for _, m := range stringLiteral.FindAllStringSubmatch(line, -1) {
				msg := m[1]
				// Field names, error codes and the prefix of a built-up
				// message are not sentences a user reads.
				// Fragments of a built-up message ("Keep this under " + n +
				// " characters") are covered by TestPatternsAndFallback.
				if !strings.Contains(msg, " ") || strings.HasSuffix(msg, " ") || strings.HasPrefix(msg, " ") ||
					msg == strings.ToUpper(msg) {
					continue
				}
				checked++
				if localize(langID, msg) == msg {
					t.Errorf("%s:%d: no Indonesian translation for %q (add it to i18n.go)", path, i+1, msg)
				}
			}
		}
	}
	if checked < 30 {
		t.Fatalf("only %d messages found; the scanner is no longer seeing the sources", checked)
	}
}

func TestPatternsAndFallback(t *testing.T) {
	cases := map[string]string{
		"Keep this under 120 characters": "Maksimal 120 karakter",
		"Habit not found":                "Habit tidak ditemukan",
		"Resource not found":             "Data tidak ditemukan",
	}
	for in, want := range cases {
		if got := localize(langID, in); got != want {
			t.Errorf("localize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := localize(langID, "Widget not found"); got != "Widget not found" {
		t.Errorf("an unknown noun must fall back to English, got %q", got)
	}
	if got := localize(langEN, "Email is required"); got != "Email is required" {
		t.Errorf("English must pass through unchanged, got %q", got)
	}
}

func TestLanguageOf(t *testing.T) {
	cases := map[string]lang{
		"":                        langEN,
		"id":                      langID,
		"id-ID,id;q=0.9,en;q=0.8": langID,
		"en-US,en;q=0.9,id;q=0.8": langEN,
		"fr-FR,id;q=0.5":          langID,
		"de-DE":                   langEN,
	}
	for header, want := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Accept-Language", header)
		if got := languageOf(r); got != want {
			t.Errorf("Accept-Language %q -> %s, want %s", header, got, want)
		}
	}
}
