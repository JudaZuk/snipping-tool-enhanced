// SPDX-License-Identifier: Apache-2.0

// Package translate opens recognized text (Text Extractor, Text Actions) in
// a web translator in the default browser. Windows has no translation
// service that apps can call, so the text is handed to the translator's
// web page in its address, the way the sites' own links work.
package translate

import (
	"net/url"
	"regexp"
	"strings"
)

// Translator IDs (settings.TranslateProvider).
const (
	Bing   = "bing"
	Google = "google"
)

// Translator is a web translator.
type Translator struct {
	ID, Name string
}

// Translators lists the choices, Bing first (the Windows default).
var Translators = []Translator{{Bing, "Bing Translator"}, {Google, "Google Translate"}}

// Normalize returns a known translator ID (Bing for anything else).
func Normalize(id string) string {
	for _, t := range Translators {
		if t.ID == id {
			return id
		}
	}
	return Bing
}

// Name is the translator's display name.
func Name(id string) string {
	id = Normalize(id)
	for _, t := range Translators {
		if t.ID == id {
			return t.Name
		}
	}
	return ""
}

// Language is a target language.
type Language struct {
	Code string // as Google Translate writes it
	Name string // in English, for the settings list
}

// Languages are the target languages offered in settings.
var Languages = []Language{
	{"ar", "Arabic"}, {"bg", "Bulgarian"}, {"zh-CN", "Chinese (Simplified)"}, {"zh-TW", "Chinese (Traditional)"},
	{"hr", "Croatian"}, {"cs", "Czech"}, {"da", "Danish"}, {"nl", "Dutch"}, {"en", "English"}, {"et", "Estonian"},
	{"fi", "Finnish"}, {"fr", "French"}, {"de", "German"}, {"el", "Greek"}, {"he", "Hebrew"}, {"hi", "Hindi"},
	{"hu", "Hungarian"}, {"is", "Icelandic"}, {"id", "Indonesian"}, {"it", "Italian"}, {"ja", "Japanese"},
	{"ko", "Korean"}, {"lv", "Latvian"}, {"lt", "Lithuanian"}, {"no", "Norwegian"}, {"pl", "Polish"},
	{"pt", "Portuguese"}, {"ro", "Romanian"}, {"ru", "Russian"}, {"sr", "Serbian"}, {"sk", "Slovak"},
	{"sl", "Slovenian"}, {"es", "Spanish"}, {"sv", "Swedish"}, {"th", "Thai"}, {"tr", "Turkish"},
	{"uk", "Ukrainian"}, {"vi", "Vietnamese"},
}

func known(code string) bool {
	for _, l := range Languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// FromTag maps a Windows language tag ("sv-SE", "zh-Hant-TW", "nb-NO") to a
// code in Languages, or "en" when it is not in the list.
func FromTag(tag string) string {
	t := strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
	parts := strings.Split(t, "-")
	switch parts[0] {
	case "zh":
		if strings.Contains(t, "hant") || strings.HasSuffix(t, "-tw") || strings.HasSuffix(t, "-hk") || strings.HasSuffix(t, "-mo") {
			return "zh-TW"
		}
		return "zh-CN"
	case "nb", "nn", "no":
		return "no"
	case "iw":
		return "he"
	}
	if known(parts[0]) {
		return parts[0]
	}
	return "en"
}

// code converts a Languages code to the translator's own.
func code(id, lang string) string {
	switch id {
	case Bing:
		switch lang {
		case "zh-CN":
			return "zh-Hans"
		case "zh-TW":
			return "zh-Hant"
		case "no":
			return "nb"
		case "sr":
			return "sr-Cyrl"
		}
	case Google:
		if lang == "he" {
			return "iw"
		}
	}
	return lang
}

// abbreviations end in a full stop that is followed by lowercase text, so
// FixOCRPunctuation leaves them alone (shorter words are never changed).
var abbreviations = map[string]bool{
	"inkl": true, "exkl": true, "evtl": true, "bspw": true, "bzgl": true, "zzgl": true, "abzgl": true, "allg": true,
	"hrsg": true, "jahrh": true, "prof": true, "dipl": true, "incl": true, "excl": true, "resp": true, "approx": true,
	"sept": true, "febr": true, "mill": true, "bzw": true, "usw": true, "etc": true, "www": true, "corp": true,
	"dept": true, "univ": true, "vers": true, "anm": true, "tfn": true, "ibid": true,
}

var misreadComma = regexp.MustCompile(`(\p{L}+)\.[ \t]*\n?[ \t]*(\p{Ll})`)

// FixOCRPunctuation turns full stops that text recognition misread for
// commas back into commas: a full stop after a word of four or more letters,
// followed by a lowercase word in the same paragraph ("zu allem. was" →
// "zu allem, was"). Sentences start with a capital letter, so this is almost
// always a misread comma; known abbreviations ("inkl.", "Prof.") and words
// of three letters or fewer ("z. B.", "ca.", "bl.a.") are left alone.
func FixOCRPunctuation(text string) string {
	return misreadComma.ReplaceAllStringFunc(text, func(m string) string {
		sub := misreadComma.FindStringSubmatch(m)
		word, next := sub[1], sub[2]
		if len([]rune(word)) < 4 || abbreviations[strings.ToLower(word)] {
			return m
		}
		return word + ", " + next
	})
}

// MaxChars is the most text sent (Google Translate's limit per request).
const MaxChars = 5000

// Prepare trims the text and keeps at most MaxChars characters (cut at a
// word boundary when possible); cut reports whether text was left out.
func Prepare(text string) (out string, cut bool) {
	text = FixOCRPunctuation(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")))
	r := []rune(text)
	if len(r) <= MaxChars {
		return text, false
	}
	r = r[:MaxChars]
	if i := strings.LastIndexAny(string(r), " \n"); i > len(string(r))*3/4 {
		return strings.TrimSpace(string(r)[:i]), true
	}
	return string(r), true
}

// URL is the translator page for text, translated into lang (a Languages
// code); the source language is detected by the translator.
func URL(id, lang, text string) string {
	id = Normalize(id)
	if !known(lang) {
		lang = "en"
	}
	to := code(id, lang)
	q := url.Values{}
	switch id {
	case Google:
		q.Set("sl", "auto")
		q.Set("tl", to)
		q.Set("text", text)
		q.Set("op", "translate")
		return "https://translate.google.com/?" + q.Encode()
	default:
		q.Set("from", "auto-detect")
		q.Set("to", to)
		q.Set("text", text)
		return "https://www.bing.com/translator?" + q.Encode()
	}
}
