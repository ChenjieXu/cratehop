import base64
import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

if __package__:
    from . import planner
else:
    import planner


TEMPLATE = "\n--CUT--\n".join(
    ["@@WASM_EXEC@@", "@@WASM_BASE64@@", "@@NOTICES@@",
     "@@EXAMPLE@@", "@@INVALID@@", "@@VERSION@@"]
)


class PlannerTests(unittest.TestCase):
    def test_escaping_and_required_placeholders(self):
        contents = dict(runtime="let ok = 1;", wasm=b"test",
                        notices="</pre>&", example="</textarea>@@VERSION@@",
                        invalid="<bad>", version="1.2.3")
        rendered = planner.render(TEMPLATE, **contents)
        self.assertIn("&lt;/pre&gt;&amp;", rendered)
        self.assertIn("&lt;/textarea&gt;@@VERSION@@", rendered)
        self.assertIn("&lt;bad&gt;", rendered)
        self.assertIn("dGVzdA==", rendered)
        with self.assertRaisesRegex(ValueError, "WASM_EXEC"):
            planner.render(TEMPLATE.replace("@@WASM_EXEC@@", ""), **contents)

    def test_planner_file_errors_in_chrome(self):
        # Use a disposable browser profile. No browser or driver is installed by this test.
        import os
        browser = os.getenv("CHROME_BIN") or shutil.which("google-chrome") or shutil.which("chromium")
        if not browser:
            self.skipTest("Set CHROME_BIN to run the offline browser check")
        template = (planner.ROOT / "docs/planner.html").read_text(encoding="utf-8")
        page = planner.build(planner.ROOT, template)
        check = """
        <script>
        async function check() {
          const assert = (ok, label) => { if (!ok) throw Error(label) }
          const upload = file => $('file').onchange({target: {files: [file]}})
          const disabled = () => $('save').disabled && $('copy').disabled
          while (typeof window.cratehopPlan !== 'function') await new Promise(r => setTimeout(r, 10))
          source.value = 'local:unsaved'
          source.dispatchEvent(new Event('input'))
          await upload(new File([Uint8Array.of(255)], 'broken.txt'))
          assert(source.value === 'local:unsaved' && disabled(), 'bad encoding')
          await upload({size: 1048577})
          assert(source.value === 'local:unsaved' && disabled(), 'oversized file')
          $('resume').click()
          assert(!disabled() && $('results').textContent.includes('local:unsaved'), 'recover text')
          let finish
          const reading = upload({size: 1, arrayBuffer: () => new Promise(r => { finish = r })})
          $('lang').click()
          assert(disabled() && !$('results').children.length, 'stale output')
          $('clear').click()
          finish(Uint8Array.of(97).buffer)
          await reading
          assert(source.value === '' && disabled(), 'stale input')
          document.body.textContent = 'PLANNER_OK'
        }
        check().catch(error => { document.body.textContent = 'Failed ' + error.message })
        </script>
        """
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "planner.html"
            path.write_text(page.replace("</body>", check + "</body>"), encoding="utf-8")
            dom = subprocess.check_output([
                browser, "--headless", "--disable-background-networking", "--no-first-run",
                "--user-data-dir=" + tmp + "/profile", "--virtual-time-budget=5000",
                "--dump-dom", path.as_uri(),
            ], text=True, encoding="utf-8", timeout=30)
            self.assertTrue("<body>PLANNER_OK</body>" in dom, dom[-150:])

    def test_standalone_package(self):
        page = planner.build(planner.ROOT, TEMPLATE)
        runtime, encoded, notices, sample, invalid, version = page.split("\n--CUT--\n")
        wasm = base64.b64decode(encoded, validate=True)
        self.assertTrue(wasm.startswith(b"\0asm"))
        self.assertIn("globalThis.Go", runtime)
        for term in ("CrateHop", "MIT License", "Go runtime", "Go Authors",
                     "github.com/distribution/reference", "github.com/opencontainers/go-digest"):
            self.assertIn(term, notices)
        self.assertNotIn("wailsapp", notices)
        self.assertIn("nginx:", sample)
        self.assertIn("bad image", invalid)
        metadata = json.loads((planner.ROOT / "wails.json").read_text(encoding="utf-8"))
        self.assertEqual(version, metadata["info"]["productVersion"])
        for path in (planner.ROOT, Path.home()):
            self.assertNotIn(str(path), page)
            self.assertNotIn(str(path).encode(), wasm)

        # Node is optional. Loading the bundled runtime needs no npm packages.
        if not shutil.which("node"):
            return
        harness = """
        globalThis.crypto ??= require("node:crypto").webcrypto;
        """ + runtime + """
        const run = new Go();
        const mod = new WebAssembly.Module(Buffer.from("WASM_PAYLOAD", "base64"));
        run.run(new WebAssembly.Instance(mod, run.importObject));
        const plan = text => JSON.parse(globalThis.cratehopPlan(text));
        console.log(JSON.stringify([plan("nginx\\nnginx:latest\\nbad image"),
            plan("x".repeat(1048577)), plan(null), plan(""), plan(SAMPLE_TEXT)]));
        """
        harness = harness.replace("SAMPLE_TEXT", json.dumps(sample))
        raw = subprocess.check_output(["node", "-"], timeout=30, encoding="utf-8",
                                      input=harness.replace("WASM_PAYLOAD", encoded))
        batch, oversized, bad_type, empty, example = json.loads(raw)
        self.assertEqual(batch, {"images": ["nginx:latest"], "duplicates": 1,
                                 "issues": [{"line": 3, "code": "invalid_reference"}]})
        self.assertIn("error", oversized)
        self.assertIn("error", bad_type)
        self.assertEqual(empty, {"images": [], "duplicates": 0, "issues": []})

        # Feed identical text to the real CLI and the browser parser.
        with tempfile.TemporaryDirectory() as temp:
            cli = Path(temp) / "cratehop.exe"
            subprocess.run(["go", "build", "-o", str(cli), "./cmd/cratehop"],
                           cwd=planner.ROOT, check=True)
            for text, expected, code in ((sample, example, 0), ("", empty, 2),
                                         ("nginx\nnginx:latest\nbad image", batch, 2)):
                result = subprocess.run([str(cli), "plan", "--json", "--file", "-"],
                                        input=text, encoding="utf-8", capture_output=True,
                                        timeout=15)
                self.assertEqual(result.returncode, code, result.stderr)
                self.assertEqual(json.loads(result.stdout), expected)


if __name__ == "__main__":
    unittest.main()
