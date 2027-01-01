// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestFromTag(t *testing.T) {
	for tag, want := range map[string]string{
		"sv-SE": "sv", "en-US": "en", "zh-CN": "zh-CN", "zh-Hans-CN": "zh-CN", "zh-TW": "zh-TW", "zh-Hant-HK": "zh-TW",
		"nb-NO": "no", "nn-NO": "no", "pt-BR": "pt", "he-IL": "he", "iw": "he", "xx-YY": "en", "": "en",
	} {
		if got := FromTag(tag); got != want {
			t.Errorf("%s: %s, want %s", tag, got, want)
		}
	}
}

func TestURLs(t *testing.T) {
	text := "Hej världen & co\n2 rader / 100%"
	for _, c := range []struct{ id, lang, host, param, to string }{
		{Bing, "zh-CN", "www.bing.com", "to", "zh-Hans"},
		{Bing, "no", "www.bing.com", "to", "nb"},
		{Google, "he", "translate.google.com", "tl", "iw"},
		{Google, "sv", "translate.google.com", "tl", "sv"},
		{"unknown", "xx", "www.bing.com", "to", "en"},
	} {
		u, err := url.Parse(URL(c.id, c.lang, text))
		if err != nil {
			t.Fatal(err)
		}
		if u.Scheme != "https" || u.Host != c.host || u.Query().Get(c.param) != c.to || u.Query().Get("text") != text {
			t.Errorf("%s/%s: %s", c.id, c.lang, u)
		}
		if strings.ContainsAny(u.RawQuery, " \n") {
			t.Errorf("unescaped: %s", u.RawQuery)
		}
	}
	if u, _ := url.Parse(URL(Google, "en", "x")); u.Query().Get("sl") != "auto" || u.Query().Get("op") != "translate" {
		t.Fatal("google params")
	}
	if u, _ := url.Parse(URL(Bing, "en", "x")); u.Query().Get("from") != "auto-detect" {
		t.Fatal("bing params")
	}
}

func TestPrepare(t *testing.T) {
	if s, cut := Prepare("  a\r\nb  "); s != "a\nb" || cut {
		t.Fatal(s)
	}
	long := strings.Repeat("ordet ", 2000) // 12000 characters
	s, cut := Prepare(long)
	if !cut || len([]rune(s)) > MaxChars || strings.HasSuffix(s, "orde") {
		t.Fatalf("cut: %v %d %q", cut, len([]rune(s)), s[len(s)-10:])
	}
	cjk := strings.Repeat("翻訳", 3000)
	if s, cut := Prepare(cjk); !cut || len([]rune(s)) != MaxChars {
		t.Fatal("cjk cut")
	}
}

func TestNames(t *testing.T) {
	if Name("google") != "Google Translate" || Name("") != "Bing Translator" || Normalize("kagi") != Bing {
		t.Fatal("names")
	}
}

// The editor's settings list must offer the same languages.
func TestEditorLanguageList(t *testing.T) {
	b, err := os.ReadFile("../editor/ui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const TRANSLATE_LANGS = (\[.*\]);`).FindSubmatch(b)
	if m == nil {
		t.Fatal("TRANSLATE_LANGS not found")
	}
	var js [][2]string
	if err := json.Unmarshal(m[1], &js); err != nil {
		t.Fatal(err)
	}
	if len(js) != len(Languages) {
		t.Fatalf("%d languages in the editor, %d here", len(js), len(Languages))
	}
	for i, l := range Languages {
		if js[i][0] != l.Code || js[i][1] != l.Name {
			t.Fatalf("language %d: %v vs %v", i, js[i], l)
		}
	}
}

// The cases are shared with the editor's JavaScript version (test/editor_test.py).
func TestFixOCRPunctuation(t *testing.T) {
	b, err := os.ReadFile("../../test/ocr_punctuation_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases [][2]string
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := FixOCRPunctuation(c[0]); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
	if s, _ := Prepare("Betriebe. nicht"); s != "Betriebe, nicht" {
		t.Fatal("online translation gets the fix")
	}
}
