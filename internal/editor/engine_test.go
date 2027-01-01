// SPDX-License-Identifier: Apache-2.0

package editor

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func engineServer(root string) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, "/tok/tr/")
		if !ok {
			http.NotFound(w, r)
			return
		}
		serveEngine(w, r, rest, root, srv.URL+"/tok/tr/models/")
	}))
	return srv
}

func writePack(t *testing.T, root, pair string) {
	t.Helper()
	dir := filepath.Join(root, pair)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "model.bin"), []byte("m"), 0o644)
	os.WriteFile(filepath.Join(dir, "vocab.spm"), []byte("v"), 0o644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("not listed"), 0o644)
	from, to, _ := strings.Cut(pair, "-")
	m := map[string]any{"v": 1, "from": from, "to": to, "source": "test",
		"files": map[string]any{"model": map[string]any{"name": "model.bin"}, "vocab": map[string]any{"name": "vocab.spm"}}}
	b, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o644)
}

func get(t *testing.T, u string) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func TestServeEngine(t *testing.T) {
	root := t.TempDir()
	writePack(t, root, "sv-en")
	srv := engineServer(root)
	defer srv.Close()
	base := srv.URL + "/tok/tr/"

	if r, b := get(t, base+"host.html"); r.StatusCode != 200 || !strings.Contains(string(b), "LatencyOptimisedTranslator") {
		t.Fatal("host page")
	}
	if r, b := get(t, base+"translator.js"); r.StatusCode != 200 || !strings.Contains(string(b), "export class TranslatorBacking") {
		t.Fatal("translator.js")
	}
	r, b := get(t, base+"worker/bergamot-translator-worker.wasm")
	if r.StatusCode != 200 || r.Header.Get("Content-Encoding") != "gzip" || r.Header.Get("Content-Type") != "application/wasm" {
		t.Fatalf("wasm headers %v", r.Header)
	}
	zr, err := gzip.NewReader(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 4)
	io.ReadFull(zr, head)
	if string(head) != "\x00asm" {
		t.Fatal("not a wasm file")
	}
	var reg []map[string]any
	_, b = get(t, base+"registry.json")
	if json.Unmarshal(b, &reg) != nil || len(reg) != 1 || reg[0]["from"] != "sv" {
		t.Fatalf("registry %s", b)
	}
	model := reg[0]["files"].(map[string]any)["model"].(map[string]any)["name"].(string)
	if r, b := get(t, model); r.StatusCode != 200 || string(b) != "m" {
		t.Fatal("model file")
	}
	for _, bad := range []string{"models/sv-en/secret.txt", "models/sv-en/manifest.json", "models/sv-en/../sv-en/model.bin", "models/xx-en/model.bin", "../engine.go", "worker/other.js"} {
		if r, _ := get(t, base+bad); r.StatusCode != 404 {
			t.Fatalf("%s must not be served (%d)", bad, r.StatusCode)
		}
	}
}

// TestServeEngineLive serves real packs for the browser test
// (test/offline_translate_test.py): set ENGINE_PACKS to a packs folder and
// ENGINE_URL_FILE to where the base URL is written.
func TestServeEngineLive(t *testing.T) {
	root, out := os.Getenv("ENGINE_PACKS"), os.Getenv("ENGINE_URL_FILE")
	if root == "" || out == "" {
		t.Skip("set ENGINE_PACKS and ENGINE_URL_FILE")
	}
	srv := engineServer(root)
	defer srv.Close()
	os.WriteFile(out, []byte(srv.URL+"/tok/tr/"), 0o644)
	for i := 0; i < 600; i++ {
		if _, err := os.Stat(out + ".stop"); err == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
