// SPDX-License-Identifier: Apache-2.0

package langpack

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func gz(b []byte) []byte {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

// catalog builds a models.json in Mozilla's layout, served by srv.
func catalog(base string, model []byte) []byte {
	entry := func(src, trg, arch, status string) map[string]any {
		p := "models/" + src + "-" + trg + "/" + arch + "/"
		return map[string]any{
			"architecture": arch, "releaseStatus": status, "sourceLanguage": src, "targetLanguage": trg,
			"files": map[string]any{
				"model":            map[string]any{"path": p + "model." + src + trg + ".intgemm.alphas.bin.gz", "uncompressedSize": len(model), "uncompressedHash": sum(model)},
				"lexicalShortlist": map[string]any{"path": p + "lex.50.50." + src + trg + ".s2t.bin.gz"},
				"vocab":            map[string]any{"path": p + "vocab." + src + trg + ".spm.gz"},
			},
			"metrics": map[string]any{"flores200-plus": map[string]any{"comet22": 0.9}},
		}
	}
	c := map[string]any{"generated": "2026-12-31T00:00:00Z", "baseUrl": base, "models": map[string]any{
		"sv-en": []any{entry("sv", "en", "tiny", "Release"), entry("sv", "en", "base-memory", "Release")},
		"en-sv": []any{entry("en", "sv", "tiny", "Release"), entry("en", "sv", "base", "Nightly")},
		"de-en": []any{entry("de", "en", "base", "Nightly")},
	}}
	b, _ := json.Marshal(c)
	return b
}

func TestMozillaCatalogDownloadAndRemove(t *testing.T) {
	model := bytes.Repeat([]byte("weights "), 5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "model."):
			w.Write(gz(model))
		case strings.Contains(r.URL.Path, "lex."):
			w.Write(gz([]byte("shortlist")))
		case strings.Contains(r.URL.Path, "vocab."):
			w.Write(gz([]byte("vocab")))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	// httptest serves http; the catalog must be https, so parse with a fake base and rewrite.
	entries, err := ParseMozilla(catalog("https://example.invalid/bucket", model))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want sv-en and en-sv (released only), got %v", entries)
	}
	for i := range entries {
		if entries[i].Pair() == "sv-en" && entries[i].Model != "base-memory" {
			t.Fatal("base-memory is preferred over tiny")
		}
		for k, f := range entries[i].Files {
			f.URL = strings.Replace(f.URL, "https://example.invalid/bucket", srv.URL, 1)
			entries[i].Files[k] = f
		}
	}
	if av := Available(entries); len(av) != 1 || av[0].Code != "sv" || !av[0].From || !av[0].To || av[0].Name != "Swedish" {
		t.Fatalf("available: %+v", av)
	}
	root := t.TempDir()
	var last int64
	if err := InstallLanguage(context.Background(), srv.Client(), root, entries, "sv", func(d, tot int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if last < int64(2*len(model)) {
		t.Fatalf("progress %d", last)
	}
	packs := List(root)
	if len(packs) != 2 || packs[0].Pair() != "en-sv" || packs[1].Source != "Mozilla (Firefox Translations)" {
		t.Fatalf("installed: %+v", packs)
	}
	got, _ := os.ReadFile(filepath.Join(root, "sv-en", "model.bin"))
	if !bytes.Equal(got, model) {
		t.Fatal("model not unpacked")
	}
	langs := Languages(packs)
	if len(langs) != 1 || !langs[0].From || !langs[0].To || langs[0].License != "MPL-2.0" {
		t.Fatalf("languages: %+v", langs)
	}
	reg := Registry(packs, "http://127.0.0.1:1/t/tr/models/")
	if reg[1].Files["model"]["name"] != "http://127.0.0.1:1/t/tr/models/sv-en/model.bin" || reg[1].Files["lex"] == nil {
		t.Fatalf("registry: %+v", reg)
	}
	if _, missing := Route(packs, "sv", "en"); missing != nil {
		t.Fatal("sv→en is installed")
	}
	if pairs, missing := Route(packs, "sv", "de"); len(pairs) != 2 || len(missing) != 1 || missing[0] != "en-de" {
		t.Fatalf("route sv→de: %v %v", pairs, missing)
	}
	// A damaged download is rejected and leaves nothing behind.
	bad := entries[0]
	f := bad.Files["model"]
	f.SHA256 = strings.Repeat("0", 64)
	bad.Files = map[string]Remote{"model": f, "vocab": bad.Files["vocab"]}
	if err := Install(context.Background(), srv.Client(), root, bad, nil); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum: %v", err)
	}
	if len(List(root)) != 2 {
		t.Fatal("a failed install must not replace the pack")
	}
	dirs, _ := os.ReadDir(root)
	if len(dirs) != 2 {
		t.Fatalf("temporary folders left: %v", dirs)
	}
	if err := Remove(root, "sv"); err != nil || len(List(root)) != 0 {
		t.Fatal("remove")
	}
	if Remove(root, "../x") == nil || Remove(root, "en") == nil {
		t.Fatal("remove must refuse bad codes")
	}
}

func TestInstallZip(t *testing.T) {
	model, vocab := []byte("opus-mt model"), []byte("spm")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, b []byte) { w, _ := zw.Create(name); w.Write(b) }
	m := Manifest{V: 1, From: "fi", To: "en", Source: "OPUS-MT (University of Helsinki)", License: "CC-BY-4.0",
		Files:  map[string]File{"model": {Name: "model.bin", SHA256: sum(model)}, "vocab": {Name: "vocab.spm", Size: 3}},
		Config: map[string]any{"gemm-precision": "float32"}}
	mb, _ := json.Marshal(m)
	add("fi-en/manifest.json", mb)
	add("fi-en/model.bin", model)
	add("fi-en/vocab.spm", vocab)
	zw.Close()
	zp := filepath.Join(t.TempDir(), "fi.zip")
	os.WriteFile(zp, buf.Bytes(), 0o644)
	root := t.TempDir()
	got, err := InstallZip(root, zp)
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	packs := List(root)
	if len(packs) != 1 || packs[0].Source != "OPUS-MT (University of Helsinki)" || packs[0].Config["gemm-precision"] != "float32" {
		t.Fatalf("%+v", packs)
	}
	if l := Languages(packs); !l[0].From || l[0].To {
		t.Fatal("only fi→en is installed")
	}

	// Bad manifests are refused.
	for _, bad := range []Manifest{
		{From: "fi", To: "sv", Files: m.Files},                                                        // not via English
		{From: "fi", To: "en", Files: map[string]File{"model": {Name: "../x"}, "vocab": {Name: "v"}}}, // path escape
		{From: "fi", To: "en", Files: map[string]File{"vocab": {Name: "v"}}},                          // no model
	} {
		if bad.Validate() == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	// A damaged file is refused.
	buf.Reset()
	zw = zip.NewWriter(&buf)
	add("manifest.json", mb)
	add("model.bin", []byte("tampered"))
	add("vocab.spm", vocab)
	zw.Close()
	os.WriteFile(zp, buf.Bytes(), 0o644)
	if _, err := InstallZip(t.TempDir(), zp); err == nil {
		t.Fatal("damaged model accepted")
	}
}

func TestDetect(t *testing.T) {
	cands := []string{"sv", "de", "en"}
	for text, want := range map[string]string{
		"Det här är en skärmbild av inställningarna för nätverket och skrivaren.": "sv",
		"Dies ist ein Bildschirmfoto der Einstellungen für das Netzwerk.":         "de",
		"This is a screenshot of the network and printer settings.":               "en",
	} {
		if got, _ := Detect(text, cands); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if got, _ := Detect("Hallo", []string{"zh_hant"}); got != "zh_hant" {
		t.Fatal("single candidate")
	}
	if got, _ := Detect("x", nil); got != "" {
		t.Fatal("no candidates")
	}
}

func TestSettingCodes(t *testing.T) {
	if FromSetting("no") != "nb" || FromSetting("zh-TW") != "zh_hant" || FromSetting("sv") != "sv" || Name("zh_hant") != "Chinese (Traditional)" {
		t.Fatal("codes")
	}
}

// Files deleted in File Explorer: the pack is no longer used, the language is
// reported as damaged, and the fingerprint changes.
func TestDamagedPacks(t *testing.T) {
	root := t.TempDir()
	for _, pair := range []string{"sv-en", "en-sv"} {
		dir := filepath.Join(root, pair)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "model.bin"), []byte("m"), 0o644)
		os.WriteFile(filepath.Join(dir, "vocab.spm"), []byte("v"), 0o644)
		from, to, _ := strings.Cut(pair, "-")
		b, _ := json.Marshal(Manifest{V: 1, From: from, To: to, Source: "t", Files: map[string]File{"model": {Name: "model.bin"}, "vocab": {Name: "vocab.spm"}}})
		os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644)
	}
	os.MkdirAll(filepath.Join(root, "Notes"), 0o755) // not a pack folder: ignored
	fp := Fingerprint(root)
	if len(List(root)) != 2 || len(Damaged(root)) != 0 {
		t.Fatal("both packs are complete")
	}
	os.Remove(filepath.Join(root, "en-sv", "model.bin"))
	if l := Languages(List(root)); len(l) != 1 || !l[0].From || l[0].To {
		t.Fatalf("only sv-en is usable: %+v", l)
	}
	if d := Damaged(root); len(d) != 1 || d[0].Code != "sv" || d[0].Name != "Swedish" {
		t.Fatalf("damaged: %+v", d)
	}
	if Fingerprint(root) == fp {
		t.Fatal("fingerprint must change")
	}
	os.Remove(filepath.Join(root, "sv-en", "manifest.json"))
	if len(List(root)) != 0 || len(Damaged(root)) != 1 {
		t.Fatal("no usable packs, Swedish damaged")
	}
	if err := Remove(root, "sv"); err != nil || len(Damaged(root)) != 0 {
		t.Fatal("remove clears damaged packs")
	}
	os.RemoveAll(root) // the whole folder deleted
	if len(List(root)) != 0 || len(Damaged(root)) != 0 || Fingerprint(root) == "" {
		t.Fatal("a missing folder means no languages")
	}
}
