// SPDX-License-Identifier: Apache-2.0

package langpack

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// MozillaCatalog is Mozilla's public list of Firefox Translations models.
const MozillaCatalog = "https://storage.googleapis.com/moz-fx-translations-data--303e-prod-translations-data/db/models.json"

// Remote is a file to download for a pack.
type Remote struct {
	URL    string
	Size   int64  // of the file once unpacked, when known
	SHA256 string // of the file once unpacked, when known
}

// Entry is a downloadable pack.
type Entry struct {
	From, To string
	Model    string // architecture
	Source   string
	License  string
	Files    map[string]Remote // kind → file
	Config   map[string]any
}

// Pair is "<from>-<to>".
func (e Entry) Pair() string { return e.From + "-" + e.To }

// mozilla is the layout of Mozilla's models.json (db/updater.py in
// github.com/mozilla/translations).
type mozilla struct {
	BaseURL string `json:"baseUrl"`
	Models  map[string][]struct {
		Architecture   string `json:"architecture"`
		ReleaseStatus  string `json:"releaseStatus"`
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
		Files          map[string]struct {
			Path             string `json:"path"`
			UncompressedSize int64  `json:"uncompressedSize"`
			UncompressedHash string `json:"uncompressedHash"`
		} `json:"files"`
	} `json:"models"`
}

// archPreference: smaller "base-memory" models are nearly as good as "base";
// "tiny" is the fallback.
var archPreference = map[string]int{"base-memory": 0, "base": 1, "tiny": 2}

// ParseMozilla reads Mozilla's catalog and returns, per direction, the best
// model that ships in Firefox ("Release").
func ParseMozilla(data []byte) ([]Entry, error) {
	var c mozilla
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("the language list could not be read: %w", err)
	}
	if !strings.HasPrefix(c.BaseURL, "https://") {
		return nil, errors.New("the language list has no download address")
	}
	base := strings.TrimSuffix(c.BaseURL, "/") + "/"
	kinds := map[string]string{"model": "model", "lexicalShortlist": "lex", "vocab": "vocab", "srcVocab": "srcvocab", "trgVocab": "trgvocab"}
	best := map[string]Entry{}
	rank := map[string]int{}
	for _, list := range c.Models {
		for _, m := range list {
			if !strings.HasPrefix(m.ReleaseStatus, "Release") {
				continue
			}
			e := Entry{From: strings.ToLower(m.SourceLanguage), To: strings.ToLower(m.TargetLanguage), Model: m.Architecture,
				Source: "Mozilla (Firefox Translations)", License: "MPL-2.0", Files: map[string]Remote{}}
			for k, f := range m.Files {
				kind, ok := kinds[k]
				if !ok || f.Path == "" || strings.Contains(f.Path, "..") {
					continue
				}
				e.Files[kind] = Remote{URL: base + strings.TrimPrefix(f.Path, "/"), Size: f.UncompressedSize, SHA256: strings.ToLower(f.UncompressedHash)}
			}
			if (Manifest{From: e.From, To: e.To, Files: fileNames(e.Files)}).Validate() != nil {
				continue
			}
			r, ok := archPreference[m.Architecture]
			if !ok {
				r = 9
			}
			if cur, seen := rank[e.Pair()]; !seen || r < cur {
				best[e.Pair()], rank[e.Pair()] = e, r
			}
		}
	}
	out := make([]Entry, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pair() < out[j].Pair() })
	return out, nil
}

// fileNames gives the names the files get inside a pack folder.
func fileNames(r map[string]Remote) map[string]File {
	out := map[string]File{}
	names := map[string]string{"model": "model.bin", "lex": "lex.bin", "vocab": "vocab.spm", "srcvocab": "srcvocab.spm", "trgvocab": "trgvocab.spm"}
	for k, f := range r {
		out[k] = File{Name: names[k], Size: f.Size, SHA256: f.SHA256}
	}
	return out
}

// Available groups catalog entries by language (as Languages does for
// installed packs); Size is the model sizes known up front.
func Available(entries []Entry) []Language {
	var ms []Manifest
	for _, e := range entries {
		ms = append(ms, Manifest{From: e.From, To: e.To, Source: e.Source, License: e.License, Files: fileNames(e.Files)})
	}
	return Languages(ms)
}

// Progress reports bytes written so far and the expected total.
type Progress func(done, total int64)

// InstallLanguage downloads a language's packs to and from English.
func InstallLanguage(ctx context.Context, client *http.Client, root string, entries []Entry, code string, p Progress) error {
	var todo []Entry
	for _, e := range entries {
		if (e.From == code && e.To == "en") || (e.From == "en" && e.To == code) {
			todo = append(todo, e)
		}
	}
	if len(todo) == 0 {
		return fmt.Errorf("%s is not in the language list", Name(code))
	}
	var total, done int64
	for _, e := range todo {
		for _, f := range e.Files {
			total += f.Size
		}
	}
	for _, e := range todo {
		base := done
		err := Install(ctx, client, root, e, func(d, _ int64) {
			done = base + d
			if p != nil {
				p(done, max(total, done))
			}
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Install downloads one pack. Files ending in .gz are unpacked; sizes and
// checksums are checked when the catalog gives them. The pack appears only
// once it is complete.
func Install(ctx context.Context, client *http.Client, root string, e Entry, p Progress) error {
	m := Manifest{V: 1, From: e.From, To: e.To, Source: e.Source, License: e.License, Model: e.Model, Files: fileNames(e.Files), Config: e.Config}
	if err := m.Validate(); err != nil {
		return err
	}
	tmp, err := tempDir(root, m.Pair())
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var done int64
	kinds := make([]string, 0, len(e.Files))
	for k := range e.Files {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		r := e.Files[kind]
		f := m.Files[kind]
		n, sum, err := download(ctx, client, r.URL, filepath.Join(tmp, f.Name), func(d int64) {
			if p != nil {
				p(done+d, 0)
			}
		})
		if err != nil {
			return err
		}
		if r.Size > 0 && n != r.Size {
			return fmt.Errorf("%s: the download has the wrong size", path.Base(r.URL))
		}
		if r.SHA256 != "" && sum != r.SHA256 {
			return fmt.Errorf("%s: the download is damaged (checksum mismatch)", path.Base(r.URL))
		}
		f.Size, f.SHA256 = n, sum
		m.Files[kind] = f
		done += n
	}
	return commit(root, tmp, m)
}

func tempDir(root, pair string) (string, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	dir := filepath.Join(root, "."+pair+"-"+hex.EncodeToString(b))
	return dir, os.MkdirAll(dir, 0o755)
}

// commit writes the manifest and moves the finished pack into place.
func commit(root, tmp string, m Manifest) error {
	b, _ := json.MarshalIndent(m, "", "  ")
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), b, 0o644); err != nil {
		return err
	}
	dst := filepath.Join(root, m.Pair())
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// download saves url to dst (unpacking .gz) and returns its size and SHA-256.
func download(ctx context.Context, client *http.Client, url, dst string, progress func(int64)) (int64, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("%s: download failed (%s)", path.Base(url), resp.Status)
	}
	var r io.Reader = resp.Body
	if strings.HasSuffix(strings.ToLower(path.Base(req.URL.Path)), ".gz") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return 0, "", fmt.Errorf("%s: %w", path.Base(url), err)
		}
		defer gz.Close()
		r = gz
	}
	return save(r, dst, progress)
}

func save(r io.Reader, dst string, progress func(int64)) (int64, string, error) {
	out, err := os.Create(dst)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	var n int64
	buf := make([]byte, 256<<10)
	for {
		k, rerr := r.Read(buf)
		if k > 0 {
			if _, err := out.Write(buf[:k]); err != nil {
				out.Close()
				return 0, "", err
			}
			h.Write(buf[:k])
			n += int64(k)
			if progress != nil {
				progress(n)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return 0, "", rerr
		}
	}
	if err := out.Close(); err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// InstallZip installs the packs in a zip file: each folder (or the zip's
// top level) holding a manifest.json and the files it names. This is how
// packs from OPUS-MT, HPLT or your own training are added.
func InstallZip(root, zipPath string) ([]Manifest, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("the file is not a language pack zip: %w", err)
	}
	defer zr.Close()
	byName := map[string]*zip.File{}
	var manifests []string
	for _, f := range zr.File {
		name := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, `\`, "/")), "/")
		byName[name] = f
		if path.Base(name) == "manifest.json" {
			manifests = append(manifests, name)
		}
	}
	if len(manifests) == 0 {
		return nil, errors.New("the zip has no manifest.json")
	}
	sort.Strings(manifests)
	var installed []Manifest
	for _, mp := range manifests {
		dir := path.Dir(mp)
		rc, err := byName[mp].Open()
		if err != nil {
			return installed, err
		}
		var m Manifest
		err = json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&m)
		rc.Close()
		if err != nil {
			return installed, fmt.Errorf("%s: %w", mp, err)
		}
		if m.V == 0 {
			m.V = 1
		}
		if err := m.Validate(); err != nil {
			return installed, fmt.Errorf("%s: %w", mp, err)
		}
		tmp, err := tempDir(root, m.Pair())
		if err != nil {
			return installed, err
		}
		for kind, f := range m.Files {
			zf := byName[path.Join(dir, f.Name)]
			if dir == "." {
				zf = byName[f.Name]
			}
			if zf == nil {
				os.RemoveAll(tmp)
				return installed, fmt.Errorf("%s: %s is missing from the zip", m.Pair(), f.Name)
			}
			rc, err := zf.Open()
			if err != nil {
				os.RemoveAll(tmp)
				return installed, err
			}
			n, sum, err := save(rc, filepath.Join(tmp, f.Name), nil)
			rc.Close()
			if err != nil {
				os.RemoveAll(tmp)
				return installed, err
			}
			if (f.Size > 0 && n != f.Size) || (f.SHA256 != "" && !strings.EqualFold(sum, f.SHA256)) {
				os.RemoveAll(tmp)
				return installed, fmt.Errorf("%s: %s is damaged (size or checksum mismatch)", m.Pair(), f.Name)
			}
			f.Size, f.SHA256 = n, sum
			m.Files[kind] = f
		}
		if err := commit(root, tmp, m); err != nil {
			os.RemoveAll(tmp)
			return installed, err
		}
		installed = append(installed, m)
	}
	return installed, nil
}
