"""Exercise the manual release hand-off without invoking any downloaded binary."""
import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

if __package__:
    from . import homebrew, release
else:
    import homebrew
    import release


class AssembleTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.output = self.root / "output"
        self.output.mkdir()
        self.commit = "9" * 40
        self.candidates = [
            self.candidate(name, cli_only)
            for name, cli_only in (("linux-amd64", False), ("linux-arm64", True),
                                   ("darwin-arm64", False), ("darwin-amd64", True),
                                   ("windows-amd64", False), ("windows-arm64", True))
        ]
        # Native archive layout and plist checks are covered by test_release.
        archive = patch.object(release, "check_archive")
        archive.start()
        self.addCleanup(archive.stop)

    def candidate(self, target, cli_only, version="0.3.1", revision=None):
        folder = self.root / target
        folder.mkdir()
        for name, kind in release.expected(version, target, cli_only).items():
            path = folder / name
            if kind == "source":
                with zipfile.ZipFile(path, "w") as z:
                    z.comment = (revision or self.commit).encode()
            elif kind == "planner":
                path.write_text("WebAssembly.instantiate " + target)
            else:
                path.write_text(name)
        release.record(folder, version, revision or self.commit, target, cli_only)
        return folder

    def assemble(self):
        release.assemble(self.candidates, self.output, "v0.3.1", self.commit)

    def test_homebrew_uses_verified_cli_archives_only(self):
        self.assemble()
        path = self.root / "cratehop.rb"
        path.write_text("old formula")
        args = self.output, "v0.3.1", self.commit, path
        with self.assertRaisesRegex(ValueError, "--write"):
            homebrew.sync(*args)
        self.assertEqual(path.read_text(), "old formula")
        homebrew.sync(*args, write=True)
        homebrew.sync(*args)
        formula = path.read_text()
        self.assertIn('version "0.3.1"', formula)
        self.assertEqual(formula.count("url "), 4)
        for system, platform in (("macos", "darwin"), ("linux", "linux")):
            block = formula.split(f"on_{system} do")[1].split("\n  end")[0]
            for cpu, arch in (("arm", "arm64"), ("intel", "amd64")):
                name = f"CrateHop-0.3.1-cli-{platform}-{arch}.zip"
                url = f"https://github.com/ChenjieXu/cratehop/releases/download/v0.3.1/{name}"
                digest = release.digest(self.output / name)
                self.assertIn(f'on_{cpu} do\n      url "{url}"\n      sha256 "{digest}"', block)

    def test_homebrew_refuses_unverified_updates(self):
        self.assemble()
        path = self.root / "cratehop.rb"
        path.write_text("keep")
        with self.assertRaises(ValueError):
            homebrew.sync(self.output, "v0.3.1", "0" * 40, path, write=True)
        (self.output / "CrateHop-0.3.1-cli-linux-arm64.zip").write_bytes(b"truncated")
        with self.assertRaises(ValueError):
            homebrew.sync(self.output, "v0.3.1", self.commit, path, write=True)
        self.assertEqual(path.read_text(), "keep")

    def test_build_origin_travels_with_the_input(self):
        with patch.dict("os.environ", {"GITHUB_REPOSITORY": "ChenjieXu/cratehop", "GITHUB_RUN_ID": "52"}):
            release.record(self.root / "linux-arm64", "0.3.1", self.commit, "linux-arm64", True)
        self.assemble()
        assets = json.loads((self.output / "release.json").read_text())["assets"]
        self.assertEqual(assets["CrateHop-0.3.1-cli-linux-arm64.zip"]["build"],
                         "https://github.com/ChenjieXu/cratehop/actions/runs/52")

    def test_order_does_not_choose_the_planner(self):
        self.candidates.reverse()
        self.assemble()
        self.assertEqual(len(list(self.output.iterdir())), 13)
        self.assertIn("linux-amd64", (self.output / "CrateHop-0.3.1-planner.html").read_text())
        report = json.loads((self.output / "release.json").read_text())
        self.assertEqual(report["commit"], self.commit)
        self.assertEqual(len(report["assets"]), 11)
        release.verify_release(self.output, "v0.3.1", self.commit)

    def test_rejects_missing_duplicate_or_mixed_inputs(self):
        for candidates in (self.candidates[:-1], self.candidates + self.candidates[:1]):
            with self.assertRaises(ValueError):
                release.assemble(candidates, self.output, "v0.3.1", self.commit)
        for tag, revision in (("v0.3.0", self.commit), ("v0.3.1", "0" * 40)):
            with self.assertRaises(ValueError):
                release.assemble(self.candidates, self.output, tag, revision)

    def test_checks_even_discarded_platform_artifacts(self):
        mac = self.root / "darwin-arm64"
        (mac / "CrateHop-0.3.1-planner.html").write_text("WebAssembly.instantiate stale")
        with self.assertRaisesRegex(ValueError, "digest"):
            self.assemble()

    def test_rejects_wrong_commit_in_secondary_source_archive(self):
        mac = self.root / "darwin-arm64"
        with zipfile.ZipFile(mac / "CrateHop-0.3.1-source.zip", "a") as z:
            z.comment = b"0" * 40
        release.record(mac, "0.3.1", self.commit, "darwin-arm64", False)
        with self.assertRaisesRegex(ValueError, "Source ZIP"):
            self.assemble()

    def test_disallows_wrong_package_mode(self):
        from shutil import rmtree

        rmtree(self.root / "windows-amd64")
        self.candidate("windows-amd64", True)
        with self.assertRaises(ValueError):
            self.assemble()
