// SPDX-License-Identifier: Apache-2.0

package ocr

import (
	"regexp"
	"strings"
	"unicode"
)

// abbreviations end in a full stop that can be followed by lowercase text,
// so FixPunctuation leaves them alone (words shorter than four letters are
// never changed).
var abbreviations = map[string]bool{
	"inkl": true, "exkl": true, "evtl": true, "bspw": true, "bzgl": true, "zzgl": true, "abzgl": true, "allg": true,
	"hrsg": true, "jahrh": true, "prof": true, "dipl": true, "incl": true, "excl": true, "resp": true, "approx": true,
	"sept": true, "febr": true, "mill": true, "bzw": true, "usw": true, "etc": true, "www": true, "corp": true,
	"dept": true, "univ": true, "vers": true, "anm": true, "tfn": true, "ibid": true,
}

// A full stop after letters, then a space or a line break, then a lowercase
// letter. Without a space ("example.com") nothing is changed.
var misreadComma = regexp.MustCompile(`(\p{L}+)\.((?:[ \t]*\r?\n|[ \t])[ \t]*)(\p{Ll})`)

// commaWord reports whether a full stop after word is a misread comma.
func commaWord(word string) bool {
	return len([]rune(word)) >= 4 && !abbreviations[strings.ToLower(word)]
}

// FixPunctuation turns full stops that text recognition misread for commas
// back into commas: a full stop after a word of four or more letters that is
// followed by a lowercase word ("zu allem. was" → "zu allem, was").
// Sentences start with a capital letter, so this is almost always a misread
// comma. Known abbreviations ("inkl.", "Prof.") and short words ("z. B.",
// "ca.", "bl.a.") are left alone. Only the full stop changes; spaces and
// line breaks are kept.
func FixPunctuation(text string) string {
	return misreadComma.ReplaceAllStringFunc(text, func(m string) string {
		s := misreadComma.FindStringSubmatch(m)
		if !commaWord(s[1]) {
			return m
		}
		return s[1] + "," + s[2] + s[3]
	})
}

// FixPunctuation applies the same rule to a recognition result: the text of
// each line and the words used by Text Actions, also where the next word is
// on the next line.
func (r *Result) FixPunctuation() {
	texts := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		texts[i] = strings.ReplaceAll(l.Text, "\n", " ")
	}
	for i, t := range strings.Split(FixPunctuation(strings.Join(texts, "\n")), "\n") {
		if i < len(r.Lines) {
			r.Lines[i].Text = t
		}
	}
	var words []*Word
	for i := range r.Lines {
		for j := range r.Lines[i].Words {
			words = append(words, &r.Lines[i].Words[j])
		}
	}
	for i := 0; i+1 < len(words); i++ {
		w, next := words[i], []rune(words[i+1].Text)
		if !strings.HasSuffix(w.Text, ".") || len(next) == 0 || !unicode.IsLower(next[0]) {
			continue
		}
		body := strings.TrimSuffix(w.Text, ".")
		start := strings.LastIndexFunc(body, func(c rune) bool { return !unicode.IsLetter(c) })
		word := body[start+1:]
		if word != "" && commaWord(word) {
			w.Text = body + ","
		}
	}
}
