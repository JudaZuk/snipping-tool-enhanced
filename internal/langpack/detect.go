// SPDX-License-Identifier: Apache-2.0

package langpack

import (
	"github.com/abadojack/whatlanggo"
)

// byCode maps ISO 639-1 codes to the detector's languages.
var byCode = func() map[string]whatlanggo.Lang {
	m := map[string]whatlanggo.Lang{}
	for l := range whatlanggo.Langs {
		if c := l.Iso6391(); c != "" {
			m[c] = l
		}
	}
	return m
}()

// detectorCode maps a pack code to the detector's ("zh_hant" → "zh").
func detectorCode(code string) string {
	switch code {
	case "zh_hant", "zh_hans":
		return "zh"
	case "no":
		return "nb"
	}
	return code
}

// Detect guesses the language of text among candidates (pack codes, e.g.
// the installed languages and "en"). It returns "" when it cannot tell.
// The detector (whatlanggo, MIT) looks at letter patterns, so it works
// offline and needs no model.
func Detect(text string, candidates []string) (code string, reliable bool) {
	wl := map[whatlanggo.Lang]bool{}
	back := map[string]string{}
	for _, c := range candidates {
		if l, ok := byCode[detectorCode(c)]; ok {
			wl[l] = true
			back[l.Iso6391()] = c
		}
	}
	if len(wl) == 0 {
		return "", false
	}
	if len(wl) == 1 {
		for l := range wl {
			return back[l.Iso6391()], false
		}
	}
	info := whatlanggo.DetectWithOptions(text, whatlanggo.Options{Whitelist: wl})
	c, ok := back[info.Lang.Iso6391()]
	if !ok {
		return "", false
	}
	return c, info.IsReliable()
}
