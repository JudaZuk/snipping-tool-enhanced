// SPDX-License-Identifier: Apache-2.0

package editor

import (
	"embed"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"snippingtoolenhanced/internal/langpack"
)

//go:embed ui/bergamot/translator.js ui/bergamot/worker
var engineFS embed.FS

// engineHost is the page in the hidden frame. It answers translation
// requests posted by the editor page.
const engineHost = `<!DOCTYPE html><meta charset="utf-8"><title>Offline translation</title>
<script type="module">
import {LatencyOptimisedTranslator, TranslatorBacking} from "./translator.js";
// The registry is a list of {from, to, files, config} (langpack.Registry).
class Backing extends TranslatorBacking {
  async loadModelRegistery() {
    const r = await fetch(this.registryUrl, {cache: "no-store", credentials: "omit"});
    if (!r.ok) throw new Error("the language list could not be loaded");
    return r.json();
  }
}
let tr = null, version = null;
function translator(v) {
  if (!tr || v !== version) {
    if (tr) tr.delete();
    version = v;
    const opts = {registryUrl: new URL("registry.json?v=" + encodeURIComponent(v), location).href, pivotLanguage: "en", downloadTimeout: 0};
    tr = new LatencyOptimisedTranslator(opts, new Backing(opts));
  }
  return tr;
}
addEventListener("message", async (ev) => {
  if (ev.source !== parent || !ev.data || !ev.data.id) return;
  const {id, from, to, text, version: v} = ev.data;
  const t0 = performance.now();
  try {
    const r = await translator(v).translate({from, to, text, html: false});
    parent.postMessage({id, text: r.target.text, ms: Math.round(performance.now() - t0)}, "*");
  } catch (e) {
    parent.postMessage({id, error: String(e && e.message || e)}, "*");
  }
});
parent.postMessage({engineReady: true}, "*");
</script>`

// serveEngine serves <prefix>/<rest>: the engine page and files, the
// registry of the packs under root and their files (under modelsBase).
func serveEngine(w http.ResponseWriter, r *http.Request, rest, root, modelsBase string) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case rest == "host.html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(engineHost))
	case rest == "registry.json":
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(langpack.Registry(langpack.List(root), modelsBase))
	case rest == "translator.js" || rest == "worker/translator-worker.js" || rest == "worker/bergamot-translator-worker.js":
		b, err := engineFS.ReadFile("ui/bergamot/" + rest)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(b)
	case rest == "worker/bergamot-translator-worker.wasm":
		b, err := engineFS.ReadFile("ui/bergamot/worker/bergamot-translator-worker.wasm.gz")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/wasm")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(b)
	case strings.HasPrefix(rest, "models/"):
		// models/<pair>/<file>: only files a manifest lists.
		parts := strings.Split(strings.TrimPrefix(rest, "models/"), "/")
		if len(parts) != 2 {
			http.NotFound(w, r)
			return
		}
		for _, p := range langpack.List(root) {
			if p.Pair() != parts[0] {
				continue
			}
			for _, f := range p.Files {
				if f.Name == parts[1] {
					w.Header().Set("Content-Type", "application/octet-stream")
					http.ServeFile(w, r, filepath.Join(p.Dir, f.Name))
					return
				}
			}
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}
