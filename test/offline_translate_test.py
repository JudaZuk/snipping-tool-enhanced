# SPDX-License-Identifier: Apache-2.0
"""End-to-end test of offline translation: the editor page's Translate dialog
with the real Bergamot engine (served by the Go engine routes) and real
language packs, in headless Chromium.

    python test/offline_translate_test.py <packs folder> [--shots DIR]

The packs folder holds language packs in the app's format (<from>-<to>/ with
manifest.json), e.g. de-en and en-de. The Go server is started with
`go test ./internal/editor -run TestServeEngineLive`.
"""
import json, os, pathlib, subprocess, sys, tempfile, time

from playwright.sync_api import sync_playwright

ROOT = pathlib.Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "test"))
from editor_test import PAGE, STUB, SETTINGS  # noqa: E402


def main():
    packs = pathlib.Path(sys.argv[1]).resolve()
    shots = pathlib.Path(sys.argv[sys.argv.index("--shots") + 1]) if "--shots" in sys.argv else None
    url_file = pathlib.Path(tempfile.mkdtemp()) / "engine-url"
    go_cmd = os.environ.get("ENGINE_GO_CMD", "go test ./internal/editor -run TestServeEngineLive -count=1").split()
    srv = subprocess.Popen(go_cmd, cwd=os.environ.get("ENGINE_GO_DIR", str(ROOT)),
                           env=dict(os.environ, ENGINE_PACKS=str(packs), ENGINE_URL_FILE=str(url_file)))
    try:
        for _ in range(240):
            if url_file.exists() and url_file.read_text():
                break
            time.sleep(0.5)
        base = url_file.read_text()
        run(base, packs, shots)
    finally:
        (url_file.parent / "engine-url.stop").write_text("")
        srv.wait(timeout=30)
    print("offline translate test: OK")


def run(base, packs, shots):
    langs = [{"code": "de", "name": "German", "from": (packs / "de-en").exists(), "to": (packs / "en-de").exists(),
              "size": 70 << 20, "source": "Mozilla (Firefox Translations)", "license": "MPL-2.0"}]
    info = {"engineUrl": base + "host.html", "version": "1", "languages": langs, "target": "de", "targetName": "German", "mode": "offline"}
    stub = STUB + """
window.stTrInfo = () => Promise.resolve(%s);
window.stTrDetect = (t) => Promise.resolve(/\\b(der|die|das|und|ist|werden)\\b/i.test(t) ? {code: "de", name: "German", reliable: true} : {code: "en", name: "English", reliable: true});
window.stTranslate = (id, t) => { window.__online = t; setTimeout(() => window.stDone(id, {cut: false, max: 5000}, ''), 10); return Promise.resolve(); };
""" % json.dumps(info)
    s = dict(SETTINGS, translateMode="offline", translateProvider="bing", translateTo="de")
    errors = []
    with sync_playwright() as p:
        b = p.chromium.launch()
        pg = b.new_page(viewport={"width": 1000, "height": 720})
        pg.set_default_timeout(30000)
        pg.on("pageerror", lambda e: errors.append(str(e)))
        pg.add_init_script(stub + "window.__load=%s; window.__image=null;" % json.dumps({"settings": s, "version": "1.0.0"}))
        pg.goto(PAGE)
        pg.wait_for_function("window.__calls.includes('stLoad')")

        # English text with line breaks (as Text Extractor returns it) → German.
        text = "The settings are saved automatically.\r\nPress Print Screen to take a screenshot."
        pg.evaluate("t => translateText(t)", text)
        pg.wait_for_function("document.getElementById('trOut') && document.getElementById('trOut').value.length > 10")
        out = pg.input_value("#trOut")
        status = pg.inner_text("#trStatus")
        print("en→de:", repr(out), "|", status)
        assert "Einstellungen" in out and "Translated offline in" in status, (out, status)
        assert pg.input_value("#trFrom") == "en" and pg.input_value("#trTo") == "de"
        if shots:
            shots.mkdir(parents=True, exist_ok=True)
            pg.screenshot(path=str(shots / "offline-translate.png"))

        # Swap: German → English by picking languages and editing the text.
        pg.select_option("#trFrom", "de"); pg.select_option("#trTo", "en")
        pg.fill("#trSrc", "Die Einstellungen werden automatisch gespeichert. Das Bild wird in die Zwischenablage kopiert.")
        pg.wait_for_function("document.getElementById('trOut').value.includes('clipboard')")
        print("de→en:", repr(pg.input_value("#trOut")), "|", pg.inner_text("#trStatus"))

        # A sentence wrapped over screen lines is translated whole, not in halves.
        wrapped = "Die Einstellungen werden automatisch\r\ngespeichert, wenn Sie das Fenster\r\nschließen."
        raw = pg.evaluate("t => trOffline(%s, 'de', 'en', t).then(r => r.text)" % json.dumps(info), wrapped)
        pg.fill("#trSrc", wrapped)
        pg.wait_for_function("document.getElementById('trOut').value.includes('window')")
        joined = pg.input_value("#trOut")
        print("wrapped, as is:", repr(raw))
        print("wrapped, joined:", repr(joined))
        assert "\n" not in joined and "saved" in joined and "close" in joined, joined
        pg.fill("#trSrc", "Die Einstellungen werden automatisch gespeichert. Das Bild wird in die Zwischenablage kopiert.")
        pg.wait_for_function("document.getElementById('trOut').value.includes('clipboard')")

        # Same language: nothing to do.
        pg.select_option("#trTo", "de")
        pg.wait_for_function("document.getElementById('trStatus').textContent.includes('already in German')")

        # Copy translation.
        pg.select_option("#trTo", "en")
        pg.wait_for_function("document.getElementById('trOut').value.includes('clipboard')")
        pg.click("#dlgFoot button:has-text('Copy translation')")
        pg.wait_for_function("window.__copied && window.__copied.includes('clipboard')")

        # A language that is not installed: explain and offer the download and online.
        info2 = dict(info, target="sv", targetName="Swedish")
        pg.evaluate("i => { window.stTrInfo = () => Promise.resolve(i); }", info2)
        pg.evaluate("t => translateText(t)", "Hello world, this is a test.")
        pg.wait_for_function("document.getElementById('trStatus').textContent.includes('not installed')")
        assert pg.is_visible("#trDl") and "Swedish" in pg.inner_text("#trStatus")
        if shots:
            pg.screenshot(path=str(shots / "offline-missing.png"))
        pg.click("#dlgFoot button:has-text('Translate online')")
        pg.wait_for_function("window.__online === 'Hello world, this is a test.'")

        # Online mode skips the dialog.
        pg.evaluate("S.settings.translateMode = 'online'; translateText('abc')")
        pg.wait_for_function("window.__online === 'abc'")
        b.close()
    assert not errors, errors


if __name__ == "__main__":
    main()
