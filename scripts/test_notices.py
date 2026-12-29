import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

if __package__:
    from . import notices
else:
    import notices


class NoticeTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.frontend = self.root / "frontend"
        self.packages = {"": {}}
        self.goroot = self.root / "go" / "libexec"
        self.goroot.mkdir(parents=True)
        (self.goroot.parent / "LICENSE").write_text("Go license")
        self.module = self.root / "modules" / "wails"
        self.nested = self.module / "internal" / "component"
        self.nested.mkdir(parents=True)
        (self.module / "LICENSE").write_text("Wails license")
        (self.nested / "COPYING.txt").write_text("Component terms")
        self.add_npm("vue", "1.2.3")

    def add_npm(self, name, version, **flags):
        location = "node_modules/" + name
        self.packages[location] = {"version": version, **flags}
        directory = self.frontend / location
        directory.mkdir(parents=True)
        package = {"name": name.split("node_modules/")[-1], "version": version}
        (directory / "package.json").write_text(json.dumps(package))
        (directory / "license.md").write_text("Terms of " + package["name"])
        return directory

    def render(self):
        lock = {"packages": self.packages}
        (self.frontend / "package-lock.json").write_text(json.dumps(lock))
        env = json.dumps({"GOROOT": str(self.goroot), "GOVERSION": "go1.24.1"})
        module = f"github.com/wailsapp/wails/v2\tv2.11.0\t{self.module}\t{self.nested}\n"
        with patch.object(notices, "go", side_effect=[env, module * 2]):
            return notices.generate(self.root)

    def test_embedded_licenses(self):
        self.add_npm("vite", "7", dev=True)
        self.add_npm("tailwindcss", "4", dev=True)
        self.add_npm("testing-tool", "1", dev=True)
        pkg = self.add_npm("vue/node_modules/@scope/example", "2")
        (pkg / "NOTICE").write_text("Important notice")
        first = self.render()
        self.packages = dict(reversed(list(self.packages.items())))
        self.assertEqual(first, self.render())
        for term in ("Go runtime go1.24.1", "Go license", "github.com/wailsapp/wails/v2 v2.11.0",
                     "internal/component/COPYING.txt", "Component terms", "vue 1.2.3",
                     "vite 7", "tailwindcss 4", "@scope/example 2", "Important notice"):
            self.assertIn(term, first)
        self.assertEqual(first.count("Wails license"), 1)
        self.assertNotIn("testing-tool", first)
        self.assertNotIn(str(self.root), first)

    def test_cli_uses_release_target_without_frontend(self):
        self.frontend.rename(self.root / "ignored")
        env = json.dumps({"GOROOT": str(self.goroot), "GOVERSION": "go1.24.1"})
        module = f"example.org/library\tv1.2.3\t{self.module}\t{self.module}\n"
        target = dict(GOOS="windows", GOARCH="arm64", CGO_ENABLED="1")
        with patch.dict(os.environ, target):
            with patch.object(subprocess, "check_output", side_effect=[env, module * 2]) as run:
                result = notices.generate_cli(self.root)
            self.assertEqual(os.environ["CGO_ENABLED"], "1")
        self.assertIn("Go runtime go1.24.1", result)
        self.assertEqual(result.count("example.org/library v1.2.3"), 1)
        self.assertNotIn("vue", result)
        for call in run.call_args_list:
            self.assertEqual(call.kwargs["env"]["GOOS"], "windows")
            self.assertEqual(call.kwargs["env"]["GOARCH"], "arm64")
            self.assertEqual(call.kwargs["env"]["CGO_ENABLED"], "0")
        command = run.call_args.args[0]
        self.assertEqual(command[:2], ["go", "list"])
        self.assertEqual(command[-1], "./cmd/cratehop")
        self.assertIn("-mod=readonly", command)
        self.assertFalse(any(arg.startswith("-tags") for arg in command))

    def test_go_list_does_not_print_private_paths(self):
        failure = subprocess.CalledProcessError(1, ["go", "list"], stderr=str(self.root))
        with patch.object(subprocess, "check_output", side_effect=failure) as run:
            with self.assertRaisesRegex(ValueError, "go list") as raised:
                notices.go(self.root, "list")
        self.assertNotIn(str(self.root), str(raised.exception))
        self.assertIn(run.call_args.kwargs["stderr"], (subprocess.PIPE, subprocess.DEVNULL))

    def test_missing_or_empty_license(self):
        path = self.frontend / "node_modules/vue"
        (path / "NOTICE").write_text("Notice alone is insufficient")
        (path / "license.md").unlink()
        with self.assertRaisesRegex(ValueError, "vue"):
            self.render()
        (path / "license.md").write_text("   ")
        with self.assertRaisesRegex(ValueError, "vue"):
            self.render()

    def test_missing_module_license(self):
        (self.module / "LICENSE").unlink()
        with self.assertRaisesRegex(ValueError, "wails"):
            self.render()

    def test_stale_install(self):
        self.packages["node_modules/vue"]["version"] = "1.2.4"
        with self.assertRaisesRegex(ValueError, "npm ci"):
            self.render()

    def test_locked_devtools_keeps_upstream_copyright(self):
        path = self.add_npm("@vue/devtools-api", "6.6.4", integrity=notices.DEVTOOLS_INTEGRITY)
        (path / "license.md").unlink()
        meta = path / "package.json"
        meta.write_text(json.dumps({**json.loads(meta.read_text()), "license": "MIT"}))
        self.assertIn("Copyright (c) 2014-present Evan You", self.render())
        self.packages["node_modules/@vue/devtools-api"]["integrity"] = "different"
        with self.assertRaisesRegex(ValueError, "devtools"):
            self.render()

    def test_new_devtools_version_requires_review(self):
        path = self.add_npm("@vue/devtools-api", "6.6.5", license="MIT")
        (path / "license.md").unlink()
        with self.assertRaisesRegex(ValueError, "devtools"):
            self.render()


if __name__ == "__main__":
    unittest.main()
