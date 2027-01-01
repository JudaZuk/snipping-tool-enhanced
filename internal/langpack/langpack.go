// SPDX-License-Identifier: Apache-2.0

// Package langpack manages the language packs for offline translation.
//
// A pack is one translation direction (e.g. "sv-en") in the open
// Marian/Bergamot model format: a folder <root>/<from>-<to> with the model,
// its vocabulary and its lexical shortlist, described by manifest.json. The
// packs come from any source that publishes this format: Mozilla's Firefox
// Translations catalog (downloaded here), or files from OPUS-MT, HPLT or
// anyone's own training, installed from a zip. Languages other than English
// are translated through English, so a language is "installed" when its
// packs to and from English are there.
package langpack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// File is one file of a pack.
type File struct {
	Name   string `json:"name"`             // file name inside the pack folder
	Size   int64  `json:"size,omitempty"`   // bytes, when known
	SHA256 string `json:"sha256,omitempty"` // hex, when known
}

// Manifest describes a pack (manifest.json).
type Manifest struct {
	V       int             `json:"v"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Source  string          `json:"source"`            // who made it, e.g. "Mozilla (Firefox Translations)"
	License string          `json:"license,omitempty"` // e.g. "MPL-2.0", "CC-BY-4.0"
	Model   string          `json:"model,omitempty"`   // architecture or version
	Files   map[string]File `json:"files"`             // "model", "lex", "vocab" or "srcvocab" + "trgvocab"
	Config  map[string]any  `json:"config,omitempty"`  // Marian options, e.g. "gemm-precision"
	Dir     string          `json:"-"`
}

// Pair is "<from>-<to>".
func (m Manifest) Pair() string { return m.From + "-" + m.To }

// Size is the total size of the pack's files.
func (m Manifest) Size() int64 {
	var n int64
	for _, f := range m.Files {
		n += f.Size
	}
	return n
}

var codeRe = regexp.MustCompile(`^[a-z]{2,3}(_[a-z]{2,4})?$`)

// ValidCode reports whether code looks like a language code ("sv", "zh_hant").
func ValidCode(code string) bool { return codeRe.MatchString(code) }

// Validate checks that a manifest is usable and safe to install.
func (m Manifest) Validate() error {
	if !ValidCode(m.From) || !ValidCode(m.To) || m.From == m.To {
		return fmt.Errorf("the language codes %q and %q are not valid", m.From, m.To)
	}
	if m.From != "en" && m.To != "en" {
		return errors.New("packs must translate to or from English")
	}
	if _, ok := m.Files["model"]; !ok {
		return errors.New("the pack has no model file")
	}
	_, v := m.Files["vocab"]
	_, s := m.Files["srcvocab"]
	_, t := m.Files["trgvocab"]
	if !v && !(s && t) {
		return errors.New("the pack has no vocabulary file")
	}
	for k, f := range m.Files {
		switch k {
		case "model", "lex", "vocab", "srcvocab", "trgvocab":
		default:
			return fmt.Errorf("unknown file kind %q", k)
		}
		if f.Name == "" || f.Name != filepath.Base(f.Name) || strings.ContainsAny(f.Name, `/\:`) || f.Name == "manifest.json" || strings.HasPrefix(f.Name, ".") {
			return fmt.Errorf("the file name %q is not allowed", f.Name)
		}
		if f.SHA256 != "" && !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(strings.ToLower(f.SHA256)) {
			return fmt.Errorf("the checksum of %s is not a SHA-256 value", f.Name)
		}
	}
	return nil
}

// List returns the installed packs under root, sorted by pair.
func List(root string) []Manifest {
	dirs, _ := os.ReadDir(root)
	var out []Manifest
	for _, d := range dirs {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, d.Name())
		b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if err != nil {
			continue
		}
		var m Manifest
		if json.Unmarshal(b, &m) != nil || m.Validate() != nil || d.Name() != m.Pair() {
			continue
		}
		complete := true
		for _, f := range m.Files {
			if st, err := os.Stat(filepath.Join(dir, f.Name)); err != nil || st.IsDir() {
				complete = false
			}
		}
		if complete {
			m.Dir = dir
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pair() < out[j].Pair() })
	return out
}

// Damaged returns the languages with a pack folder that is incomplete or
// unreadable, for example after files were deleted in File Explorer. Such
// packs are not used; removing or downloading the language again fixes it.
func Damaged(root string) []Language {
	ok := map[string]bool{}
	for _, p := range List(root) {
		ok[p.Pair()] = true
	}
	seen := map[string]bool{}
	var out []Language
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		name := d.Name()
		if !d.IsDir() || strings.HasPrefix(name, ".") || ok[name] {
			continue
		}
		from, to, found := strings.Cut(name, "-")
		if !found || !ValidCode(from) || !ValidCode(to) || (from != "en" && to != "en") {
			continue // not a pack folder
		}
		code := from
		if from == "en" {
			code = to
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, Language{Code: code, Name: Name(code)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Fingerprint changes whenever the installed packs change, including
// changes made outside the app, so the engine reloads its list.
func Fingerprint(root string) string {
	var b strings.Builder
	for _, p := range List(root) {
		b.WriteString(p.Pair())
		for _, f := range p.Files {
			if st, err := os.Stat(filepath.Join(p.Dir, f.Name)); err == nil {
				fmt.Fprintf(&b, "|%s:%d:%d", f.Name, st.Size(), st.ModTime().UnixNano())
			}
		}
		b.WriteByte(';')
	}
	h := uint64(14695981039346656037)
	for _, c := range []byte(b.String()) {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return fmt.Sprintf("%x", h)
}

// Language is an installed (or downloadable) language, with both directions.
type Language struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	From    bool   `json:"from"` // <code>-en is there: text in this language can be translated
	To      bool   `json:"to"`   // en-<code> is there: text can be translated into it
	Size    int64  `json:"size"` // bytes
	Source  string `json:"source,omitempty"`
	License string `json:"license,omitempty"`
}

// Languages groups packs by their non-English language.
func Languages(packs []Manifest) []Language {
	m := map[string]*Language{}
	for _, p := range packs {
		code, from := p.From, true
		if p.From == "en" {
			code, from = p.To, false
		}
		l := m[code]
		if l == nil {
			l = &Language{Code: code, Name: Name(code)}
			m[code] = l
		}
		if from {
			l.From = true
		} else {
			l.To = true
		}
		l.Size += p.Size()
		l.Source, l.License = joinUnique(l.Source, p.Source), joinUnique(l.License, p.License)
	}
	out := make([]Language, 0, len(m))
	for _, l := range m {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func joinUnique(a, b string) string {
	if b == "" || a == b || strings.Contains(", "+a+", ", ", "+b+", ") {
		return a
	}
	if a == "" {
		return b
	}
	return a + ", " + b
}

// Remove deletes a language: its packs to and from English.
func Remove(root, code string) error {
	if !ValidCode(code) || code == "en" {
		return fmt.Errorf("%q is not a language that can be removed", code)
	}
	var errs []error
	for _, pair := range []string{code + "-en", "en-" + code} {
		if err := os.RemoveAll(filepath.Join(root, pair)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RegistryEntry is a model as the Bergamot translator page loads it.
type RegistryEntry struct {
	From   string                       `json:"from"`
	To     string                       `json:"to"`
	Files  map[string]map[string]string `json:"files"` // kind → {"name": url}
	Config map[string]any               `json:"config,omitempty"`
}

// Registry lists the installed packs for the translator page; base is the
// URL under which <pair>/<file> is served.
func Registry(packs []Manifest, base string) []RegistryEntry {
	out := []RegistryEntry{}
	for _, p := range packs {
		e := RegistryEntry{From: p.From, To: p.To, Files: map[string]map[string]string{}, Config: p.Config}
		for kind, f := range p.Files {
			e.Files[kind] = map[string]string{"name": base + p.Pair() + "/" + f.Name}
		}
		out = append(out, e)
	}
	return out
}

// Route says which packs translate from → to (through English when neither
// is English) and which of them are missing.
func Route(packs []Manifest, from, to string) (pairs, missing []string) {
	have := map[string]bool{}
	for _, p := range packs {
		have[p.Pair()] = true
	}
	switch {
	case from == to:
		return nil, nil
	case from == "en" || to == "en":
		pairs = []string{from + "-" + to}
	default:
		pairs = []string{from + "-en", "en-" + to}
	}
	for _, p := range pairs {
		if !have[p] {
			missing = append(missing, p)
		}
	}
	return pairs, missing
}

// names are English names of the languages the catalogs offer.
var names = map[string]string{
	"af": "Afrikaans", "ar": "Arabic", "az": "Azerbaijani", "be": "Belarusian", "bg": "Bulgarian", "bn": "Bengali",
	"bs": "Bosnian", "ca": "Catalan", "cs": "Czech", "cy": "Welsh", "da": "Danish", "de": "German", "el": "Greek",
	"en": "English", "eo": "Esperanto", "es": "Spanish", "et": "Estonian", "eu": "Basque", "fa": "Persian",
	"fi": "Finnish", "fr": "French", "ga": "Irish", "gl": "Galician", "gu": "Gujarati", "he": "Hebrew", "hi": "Hindi",
	"hr": "Croatian", "hu": "Hungarian", "hy": "Armenian", "id": "Indonesian", "is": "Icelandic", "it": "Italian",
	"ja": "Japanese", "ka": "Georgian", "kk": "Kazakh", "kn": "Kannada", "ko": "Korean", "lt": "Lithuanian",
	"lv": "Latvian", "mk": "Macedonian", "ml": "Malayalam", "mr": "Marathi", "ms": "Malay", "mt": "Maltese",
	"nb": "Norwegian (Bokmål)", "nl": "Dutch", "nn": "Norwegian (Nynorsk)", "no": "Norwegian", "pl": "Polish",
	"pt": "Portuguese", "ro": "Romanian", "ru": "Russian", "sk": "Slovak", "sl": "Slovenian", "sq": "Albanian",
	"sr": "Serbian", "sv": "Swedish", "sw": "Swahili", "ta": "Tamil", "te": "Telugu", "th": "Thai", "tl": "Tagalog",
	"tr": "Turkish", "uk": "Ukrainian", "ur": "Urdu", "uz": "Uzbek", "vi": "Vietnamese", "zh": "Chinese (Simplified)",
	"zh_hans": "Chinese (Simplified)", "zh_hant": "Chinese (Traditional)",
}

// Name is a language's English name (the code when it is not known).
func Name(code string) string {
	if n, ok := names[code]; ok {
		return n
	}
	return code
}

// FromSetting maps a Translate-to code of the settings ("no", "zh-CN",
// "zh-TW") to the code the packs use ("nb", "zh", "zh_hant").
func FromSetting(code string) string {
	switch code {
	case "no":
		return "nb"
	case "zh-CN":
		return "zh"
	case "zh-TW":
		return "zh_hant"
	}
	return strings.ToLower(code)
}
