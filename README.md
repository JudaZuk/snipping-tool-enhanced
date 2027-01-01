# Snipping Tool Enhanced

A screen capture and screen recording tool for Windows 11, written in Go. Licensed under Apache-2.0.

One executable: `SnippingToolEnhanced.exe`.

## Implemented in this version

| Feature | Status |
| --- | --- |
| Square, rectangle, freeform, window and full-screen snips | Done. Freeform areas outside the shape are transparent in PNG and white on the clipboard |
| Capture bar | Done: snip / record toggle, snipping-area dropdown, Quick markup toggle, color picker, close. Shift + ←/→ switches mode, Esc cancels |
| Quick markup | Done: turn it on with the capture bar button or Ctrl + E, then select an area. Mark it up right there with pen, highlighter, eraser (*Erase all ink*), shapes (line, arrow, rectangle, oval) and emoji, re-crop it with the grabbers, then Copy (Ctrl + C), Save as (Ctrl + S), Share or Visual Search. Ctrl + Z / Ctrl + Y undo and redo, Esc cancels. Shared snips are not copied or saved automatically |
| Delay 3 / 5 / 10 s | Done (delay dropdown, Alt + D) |
| Color picker | Done: magnifier, HEX / RGB / HSL (Tab switches format), scroll or Ctrl + / Ctrl − zooms, click copies |
| Shortcuts | Win + Alt + S (snip), Win + Alt + V (record), Print Screen (see below) |
| Clipboard + auto-save to *Pictures\Screenshots* | Done |
| Recordings | Saved only when you press Save, as in Windows 11. You're asked to save before closing. Turning on *Automatically save original screen recordings* saves every recording to *Videos\Screen Recordings* |
| "Mark up and share" notification, or open the editor directly | Done |
| Multiple windows setting | Done |
| Border, ask to save edited screenshots | Done |
| Editor: pen, highlighter (colors and size), eraser (whole strokes, *Erase all ink*) | Done |
| Draw & Hold (line, arrow, rectangle, oval snap; move and resize) | Done |
| Shapes with outline and fill, text box (font, size, color, highlight), emoji | Done (in the Shapes menu) |
| Ruler, protractor, touch writing | Done (in the "…" menu; scroll rotates, Shift + scroll by 15°) |
| Crop with handles (Shift keeps it square), undo / redo, zoom (Ctrl + scroll, Ctrl + 0 / 1) | Done |
| Visual Search | Done: the button in the editor's markup toolbar (next to Share) and in Quick markup searches the web for the snip in your default browser, with Bing (default) or Google Lens (Settings > Visual Search). The snip is uploaded to that search engine, and is not copied or saved |
| Save as PNG / JPEG / GIF, copy, Edit in Paint, print, open file | Done |
| Share | Done: the Windows share sheet (Mail, Teams, Nearby sharing and other apps) for screenshots, recordings (the trimmed part, if trimmed) and Quick markup snips |
| Settings page, light / dark / system theme | Done |
| Screen recording | Done: rectangle or window area, 3-second countdown, Start, Pause/Resume, Stop, Delete, microphone and system audio toggles. Output is MP4 (H.264/AAC, about 30 fps), saved to *Videos\Screen Recordings* |
| Text Extractor | Done: capture bar or app window button, select an area, its text is copied. Settings: *Automatically copy text*, *Remove line breaks*, *Enable Enhanced OCR* (on by default: the image is enlarged smoothly, up to 3×, before text is recognized, which helps with small text and punctuation; only the copy used for recognition is enlarged, the screenshot is unchanged. Off uses the simpler 2× pixel enlargement of earlier versions). With it on, full stops that the OCR misread for commas are also turned back into commas in the recognized text (a full stop after a word of four or more letters, followed by a space or line break and a lowercase word, as in "zu allem. was"; abbreviations such as "inkl." or "z. B." and addresses such as "example.com" are left alone). Applies to Text Extractor, Text Actions and Translate |
| Text Actions | Done: select and copy text (Ctrl+A, Ctrl+C), *Copy all text*, *Copy as table* (tab-separated), *Quick redact* (email addresses, phone numbers), redact selected text (also via right-click), *Remove all redactions*. Uses the on-device Windows OCR engine |
| Translate | Done: the *Translate* button in Text Actions (selected text, or all text), in the *Text found* dialog and on the Text Extractor notification. *Settings > Translate > Translate with* picks the default: **Online** (default) opens the text in Bing Translator or Google Translate in your browser (the text is sent there; at most 5,000 characters); **Offline** translates on this PC with installed language packs and the text never leaves the PC. Target: the Windows display language or a language you pick |
| Offline translation | Preview: the open-source [Bergamot](https://github.com/browsermt/bergamot-translator) engine (Marian NMT) runs inside the app. Languages are added and removed in *Settings > Translate > Offline languages*: downloaded from Mozilla's Firefox Translations catalog (about 30–90 MB per language, to and from English), or installed from a zip of packs already in the Bergamot format (see [Language packs](#language-packs)). Text from screenshots has a line break on every screen line; lines that continue a sentence are joined before translating, while paragraphs, list items and short label lines stay separate. Full stops that text recognition misread for commas (a full stop followed by a lowercase word, as in "zu allem. was") are turned back into commas before translating, online and offline, whether or not *Enable Enhanced OCR* is on; abbreviations such as "inkl." or "z. B." are left alone. The source language is detected among the installed ones and can be changed in the *Translate* dialog; pairs without English go through English. If a language is missing, the dialog offers to download it or to translate online |
| Playback window | Done: play, trim, Save as, GIF export (first 30 s, low or high quality, Export or Copy) |
| Group Policy *Do not allow Snipping Tool to run* (`DisableSnippingTool`) | Honored |

Text recognition needs an OCR language. Most Windows 11 installs have one for the display language; others can be added in *Settings > Time & language > Language & region*.

## Language packs

Offline translation uses language packs in the open Marian/Bergamot format, one folder per direction, always to or from English (`sv-en`, `en-sv`). They are stored in `%LOCALAPPDATA%\SnippingToolEnhanced\Translation`.

*Add a language* downloads Mozilla's released models (MPL-2.0), checking each model against the SHA-256 in Mozilla's catalog.

*Install from file* takes a `.zip` with one or more pack folders that are **already in the Bergamot format**: a model in Marian's binary format (usually quantized to 8 bits), a SentencePiece vocabulary, ideally a lexical shortlist, and a `manifest.json`. Such packs come from Mozilla's training pipeline ([mozilla/translations](https://github.com/mozilla/translations)), from a pack someone converted, or from your own training.

Other open models are not ready-to-install packs:

- [OPUS-MT](https://github.com/Helsinki-NLP/Opus-MT) (University of Helsinki, Apache-2.0 / CC-BY 4.0) publishes research models in Marian's training format, listed per language pair in [OPUS-MT-train](https://github.com/Helsinki-NLP/OPUS-MT-train/tree/master/models). They have to be converted first (model to binary and quantized, vocabulary, shortlist) with Marian's tools; the app cannot install their zip files as they are.
- [HPLT](https://github.com/hplt-project/bitextor-mt-models) publishes models packaged for TranslateLocally, for a set of languages paired with English. The app does not read that packaging yet.

Each pack folder holds the files and a `manifest.json`:

```json
{
  "v": 1,
  "from": "fi",
  "to": "en",
  "source": "My converted model",
  "license": "CC-BY-4.0",
  "files": {
    "model": { "name": "model.bin", "sha256": "…" },
    "lex":   { "name": "lex.bin" },
    "vocab": { "name": "vocab.spm" }
  },
  "config": { "gemm-precision": "int8shiftAlphaAll" }
}
```

- `files`: `model` (required), `vocab` or `srcvocab` + `trgvocab` (required), `lex` (shortlist, recommended). `size` and `sha256` are optional and checked when given.
- `config`: Marian options passed to the engine, for example `gemm-precision` (`int8shiftAlphaAll` for Mozilla's quantized models, `float32` for unquantized models).
- *Remove* in Settings deletes a language's folders. *View installed language files* (shown once a language is installed) opens the folder in File Explorer.
- Files deleted by hand are noticed: a language with missing files is not used, and Settings shows it with *Some files are missing* so it can be removed or downloaded again.

## Keyboard shortcuts

| Shortcut | Action |
| --- | --- |
| Win + Alt + S | Start a snip |
| Win + Alt + V | Start a screen recording |
| Print Screen | Start a snip (only if *Settings > Accessibility > Keyboard > Use the Print screen key to open screen capture* is turned off) |

Windows reserves **Win + Shift + S** and **Win + Shift + R** for its own Snipping Tool, and the Xbox Game Bar uses **Win + Alt + R**, so other apps can't use those.

The shortcuts keep working after you close the window, because a small background part of the app stays running to listen for them. **Settings > Shortcuts** shows whether each shortcut is available.

Editor shortcuts: Ctrl + N (new snip), Alt + N (new snip in last mode), Alt + M (mode), Alt + D (delay), Ctrl + C, Ctrl + S (Save as), Ctrl + O, Ctrl + P, Ctrl + Z / Ctrl + Y, Delete (remove the selected shape), Esc.

## Problems

If the app closes unexpectedly, the details are written to `%LOCALAPPDATA%\SnippingToolEnhanced\crash.log`. Please include that file when reporting a problem.

## Build

Requires Go 1.22 or later. Building on Windows:

```powershell
.\build.ps1 -Run
```

The output goes to `dist\amd64\SnippingToolEnhanced.exe` and `dist\arm64\SnippingToolEnhanced.exe`. To build x64 only, run `.\build.ps1 -Arch amd64` (or `make build ARCH=amd64`).

The first build for each architecture compiles Go's standard library and all dependencies, which can take several minutes, longer if antivirus scans Go's build cache. The build prints each package as it compiles. Later builds reuse the cache and take seconds.

From Linux, macOS or WSL, run `make build`. The first build creates `go.sum`; commit it. The build also regenerates the app icon, version info and manifest (`cmd/snippingtoolenhanced/rsrc_windows_*.syso`, `assets/SnippingToolEnhanced.ico`) with `go run -tags genres tools/genres/main.go <version>`.

The editor uses the Microsoft Edge WebView2 Runtime, which is included with Windows 11.

## Test

- `go test ./...` tests the capture, imaging, settings and rendering logic.
- `python test/editor_test.py` drives the editor in headless Chromium. It needs `pip install playwright` and `python -m playwright install chromium`.
- `python test/offline_translate_test.py <packs folder>` runs offline translation end to end in headless Chromium: the editor's Translate dialog, the Bergamot engine served by the app's Go code and real language packs (e.g. `de-en` and `en-de`).
- `python test/visualsearch_test.py <folder>` checks that the Visual Search pages post the snip to Bing and Google Lens correctly (requests are intercepted, nothing is sent). The folder needs `bing.html`, `google.html` and `snip.jpg` made by `visualsearch.Page`.

## License

Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
