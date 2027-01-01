// SPDX-License-Identifier: Apache-2.0

//go:build windows

package translate

import (
	"golang.org/x/sys/windows"

	"snippingtoolenhanced/internal/browser"
)

// DisplayLanguage is the Windows display language as a Languages code.
func DisplayLanguage() string {
	const muiLanguageName = 0x8
	if tags, err := windows.GetUserPreferredUILanguages(muiLanguageName); err == nil && len(tags) > 0 {
		return FromTag(tags[0])
	}
	return "en"
}

// Target is the language to translate into: the setting, or the Windows
// display language when it is empty.
func Target(setting string) string {
	if setting != "" && known(setting) {
		return setting
	}
	return DisplayLanguage()
}

// Open translates text with translator id into lang (empty: the Windows
// display language) in the default browser. cut reports that the text was
// longer than MaxChars and only its start was sent.
func Open(id, lang, text string) (cut bool, err error) {
	text, cut = Prepare(text)
	if text == "" {
		return false, nil
	}
	return cut, browser.Open(URL(id, Target(lang), text))
}
