// SPDX-License-Identifier: Apache-2.0

//go:build windows

package editor

// Offline translation: the Bergamot engine (WebAssembly) runs in a hidden
// frame of the editor page, served with the installed language packs by the
// local media server, so it works without internet and without any program
// besides this one.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"snippingtoolenhanced/internal/langpack"
	"snippingtoolenhanced/internal/output"
	"snippingtoolenhanced/internal/settings"
	"snippingtoolenhanced/internal/translate"
	"snippingtoolenhanced/internal/win"
)

// packsRoot is where language packs live.
func packsRoot() string { return filepath.Join(output.DataDir(), "Translation") }

// packsVersion changes whenever packs are installed or removed, so the
// engine reloads its list.
var packsVersion atomic.Int64

func init() { packsVersion.Store(time.Now().UnixNano()) }

// serveTranslate serves /<token>/tr/<rest>: the engine, its registry and the
// installed packs' files.
func (m *mediaServer) serveTranslate(w http.ResponseWriter, r *http.Request, rest string) {
	serveEngine(w, r, rest, packsRoot(), m.base+"tr/models/")
}

// engineURL is the address of the engine page (starts the local server).
func engineURL() (string, error) {
	if err := media.start(); err != nil {
		return "", err
	}
	return media.base + "tr/host.html", nil
}

// trInfo is what the page needs for offline translation.
type trInfo struct {
	EngineURL  string              `json:"engineUrl"`
	Version    string              `json:"version"`
	Languages  []langpack.Language `json:"languages"`
	Damaged    []langpack.Language `json:"damaged"` // pack folders with missing files
	Target     string              `json:"target"`  // pack code, e.g. "sv"
	TargetName string              `json:"targetName"`
	Mode       string              `json:"mode"` // "online" or "offline"
}

func offlineInfo(s settings.Settings) (trInfo, error) {
	u, err := engineURL()
	if err != nil {
		return trInfo{}, err
	}
	target := langpack.FromSetting(translate.Target(s.TranslateTo))
	mode := s.TranslateMode
	if mode != "offline" {
		mode = "online"
	}
	// The version also covers changes made in File Explorer, so the engine
	// never asks for files that are gone.
	version := fmt.Sprintf("%d-%s", packsVersion.Load(), langpack.Fingerprint(packsRoot()))
	return trInfo{EngineURL: u, Version: version, Languages: langpack.Languages(langpack.List(packsRoot())),
		Damaged: langpack.Damaged(packsRoot()), Target: target, TargetName: langpack.Name(target), Mode: mode}, nil
}

// catalog is Mozilla's language list, cached for a day.
var (
	catalogMu  sync.Mutex
	catalogMem []langpack.Entry
	catalogAt  time.Time
)

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func loadCatalog(ctx context.Context) ([]langpack.Entry, error) {
	catalogMu.Lock()
	defer catalogMu.Unlock()
	if catalogMem != nil && time.Since(catalogAt) < 24*time.Hour {
		return catalogMem, nil
	}
	cache := filepath.Join(packsRoot(), ".catalog-mozilla.json")
	if st, err := os.Stat(cache); err == nil && time.Since(st.ModTime()) < 24*time.Hour {
		if b, err := os.ReadFile(cache); err == nil {
			if e, err := langpack.ParseMozilla(b); err == nil {
				catalogMem, catalogAt = e, st.ModTime()
				return e, nil
			}
		}
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, langpack.MozillaCatalog, nil)
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the language list could not be downloaded: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the language list could not be downloaded (%s)", resp.Status)
	}
	var b []byte
	buf := make([]byte, 64<<10)
	for len(b) < 32<<20 {
		n, rerr := resp.Body.Read(buf)
		b = append(b, buf[:n]...)
		if rerr != nil {
			break
		}
	}
	e, err := langpack.ParseMozilla(b)
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(packsRoot(), 0o755)
	_ = os.WriteFile(cache, b, 0o644)
	catalogMem, catalogAt = e, time.Now()
	return e, nil
}

// bindOffline adds the offline translation bindings.
func (e *editor) bindOffline() {
	e.bindSync("stTrInfo", func() (trInfo, error) {
		return offlineInfo(settings.Load(output.SettingsPath()))
	})
	e.bindSync("stTrDetect", func(text string) map[string]any {
		cands := []string{"en"}
		for _, l := range langpack.Languages(langpack.List(packsRoot())) {
			if l.From {
				cands = append(cands, l.Code)
			}
		}
		code, reliable := langpack.Detect(text, cands)
		return map[string]any{"code": code, "name": langpack.Name(code), "reliable": reliable}
	})
	e.bindBackground("stTrCatalog", func(a []json.RawMessage) (any, error) {
		entries, err := loadCatalog(context.Background())
		if err != nil {
			return nil, err
		}
		return langpack.Available(entries), nil
	})
	e.bindBackground("stTrDownload", func(a []json.RawMessage) (any, error) {
		var code string
		if len(a) > 0 {
			_ = json.Unmarshal(a[0], &code)
		}
		if !langpack.ValidCode(code) || code == "en" {
			return nil, errors.New("unknown language")
		}
		entries, err := loadCatalog(context.Background())
		if err != nil {
			return nil, err
		}
		var last time.Time
		err = langpack.InstallLanguage(context.Background(), httpClient, packsRoot(), entries, code, func(done, total int64) {
			if time.Since(last) < 200*time.Millisecond {
				return
			}
			last = time.Now()
			e.w.Dispatch(func() {
				e.w.Eval(fmt.Sprintf("window.trProgress && trProgress(%s, %d, %d)", jsString(code), done, total))
			})
		})
		packsVersion.Store(time.Now().UnixNano())
		return nil, err
	})
	e.bindSync("stTrOpenFolder", func() error {
		if err := os.MkdirAll(packsRoot(), 0o755); err != nil {
			return err
		}
		return win.ShellOpen(packsRoot())
	})
	e.bindSync("stTrRemove", func(code string) error {
		err := langpack.Remove(packsRoot(), code)
		packsVersion.Store(time.Now().UnixNano())
		return err
	})
	e.bindAsync("stTrInstallFile", func(a []json.RawMessage) (any, error) {
		p := win.OpenFileDialog(e.hwnd, "Install language packs", "Language packs (*.zip)\x00*.zip\x00")
		if p == "" {
			return nil, nil
		}
		ms, err := langpack.InstallZip(packsRoot(), p)
		packsVersion.Store(time.Now().UnixNano())
		var names []string
		for _, m := range ms {
			names = append(names, langpack.Name(m.From)+" → "+langpack.Name(m.To))
		}
		return names, err
	})
}

// bindBackground runs f on its own goroutine (network work that must not
// block the window) and resolves the page's promise like bindAsync.
func (e *editor) bindBackground(name string, f func(args []json.RawMessage) (any, error)) {
	e.bindSync(name, func(id int, args ...json.RawMessage) {
		go func() {
			var res any
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						err = fmt.Errorf("internal error in %s: %v", name, r)
					}
				}()
				res, err = f(args)
			}()
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			b, _ := json.Marshal(res)
			e.w.Dispatch(func() {
				e.w.Eval(fmt.Sprintf("window.stDone(%d, %s, %s)", id, b, jsString(msg)))
			})
		}()
	})
}

// textFile is a Translate hand-over from the Text Extractor notification:
// the host writes the text to a .sttext file and opens the editor with it.
func isTextHandover(p string) bool {
	return strings.EqualFold(path.Ext(filepath.ToSlash(p)), ".sttext")
}

func readTextHandover(p string) string {
	b, err := os.ReadFile(p)
	_ = os.Remove(p)
	if err != nil {
		return ""
	}
	return string(b)
}
