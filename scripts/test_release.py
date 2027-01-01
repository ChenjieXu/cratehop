import json
import posixpath
import re
import tempfile
import unittest
import zipfile
from pathlib import Path

if __package__:
    from . import release
else:
    import release


def local_links(document):
    for url in re.findall(r'\]\(([^)]+)\)', document.read_text(encoding="utf-8")):
        if "://" not in url and not url.startswith("#"):
            yield url.split("#")[0]


class CandidateTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.archive = self.folder / "CrateHop-0.3.0-cli-linux-amd64.zip"
        self.write_cli()

    def write_cli(self, header=None, mode=0o755, missing=None):
        if header is None:
            header = b"\x7fELF\x02\x01\x01" + bytes(11) + b"\x3e\0" + bytes(44)
        with zipfile.ZipFile(self.archive, "w") as z:
            for item in ("LICENSE", "ThirdPartyNotices.txt", *release.CLI_FILES):
                if item != missing:
                    z.writestr(item, "fixture")
            if missing != "cratehop":
                entry = zipfile.ZipInfo("cratehop")
                entry.external_attr = (0o100000 | mode) << 16
                z.writestr(entry, header)
        release.record(self.folder, "0.3.0", "1" * 40, "linux-amd64", True)

    def test_binary_target_matches_package_even_after_rehashing(self):
        # An ARM64 machine field in a package advertised as Linux x86-64.
        arm = b"\x7fELF\x02\x01\x01" + bytes(11) + b"\xb7\0" + bytes(44)
        for header, mode in ((arm, 0o755), (b"broken", 0o755), (None, 0o644)):
            with self.subTest(mode=mode), self.assertRaises(ValueError):
                self.write_cli(header, mode)
                release.verify(self.folder)

    def test_cross_target_headers(self):
        mac = b"\xcf\xfa\xed\xfe\x0c\0\0\x01" + bytes(56)
        win = b"MZ" + bytes(58) + b"\x40\0\0\0PE\0\0\x64\x86" + bytes(20)
        for target, header, other in (("darwin-arm64", mac, "darwin-amd64"),
                                      ("windows-amd64", win, "windows-arm64")):
            with zipfile.ZipFile(self.archive, "w") as z:
                entry = zipfile.ZipInfo("app")
                entry.external_attr = 0o100755 << 16
                z.writestr(entry, header)
            with zipfile.ZipFile(self.archive) as z:
                release.check_binary(z, "app", target)
                with self.assertRaisesRegex(ValueError, "target"):
                    release.check_binary(z, "app", other)

    def test_valid(self):
        release.verify(self.folder)

    def test_changed_and_missing_artifacts(self):
        self.archive.write_bytes(b"broken")
        with self.assertRaises(ValueError):
            release.verify(self.folder)
        self.archive.unlink()
        with self.assertRaises(ValueError):
            release.verify(self.folder)

    def test_never_accept_unknown_files(self):
        (self.folder / "config.yaml").write_text("private")
        with self.assertRaises(ValueError):
            release.verify(self.folder)

    def test_zip_layout(self):
        for missing in ("LICENSE", "cratehop", "ThirdPartyNotices.txt", "examples/images.txt",
                        "examples/invalid.txt", "docs/cli.md"):
            self.write_cli(missing=missing)
            with self.subTest(missing=missing), self.assertRaisesRegex(ValueError, "missing"):
                release.verify(self.folder)

    def test_untrusted_archive_path(self):
        with zipfile.ZipFile(self.archive, "a") as z:
            z.writestr("../bad", "x")
        with self.assertRaises(ValueError):
            release.check_archive(self.archive, "cli", "linux-amd64")

    def test_release_metadata(self):
        self.assertRegex(release.source_version(), r"^\d+\.\d+\.\d+$")

    def test_missing_build_inputs_rejected(self):
        with zipfile.ZipFile(self.archive, "w") as z:
            for p in ("LICENSE", "docs/planner.html", "go.mod", "README.md", "examples/images.txt",
                      "cmd/cratehop/main.go", "frontend/package-lock.json"):
                z.writestr("CrateHop/" + p, "fixture")
        with self.assertRaises(ValueError):
            release.check_archive(self.archive, "source", "linux")

    def test_reject_stale_cli_version_even_when_cross_compiling(self):
        from unittest.mock import patch
        import shutil
        for f in ("wails.json", "frontend/package.json", "frontend/package-lock.json", "docs/CHANGELOG.md"):
            (self.folder / f).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(release.ROOT / f, self.folder / f)
        (self.folder / "internal/version").mkdir(parents=True)
        (self.folder / "internal/version/version.go").write_text('const Version = "0.0.1"\n')
        with patch.object(release, "ROOT", self.folder), self.assertRaisesRegex(ValueError, "CLI"):
            release.source_version()

    def test_native_zip_runs_the_documented_examples(self):
        import os
        exe = "cratehop.exe" if os.name == "nt" else "cratehop"
        binary = self.folder / exe
        release.run("go", "build", "-o", str(binary), "./cmd/cratehop")
        files = [(binary, exe)] + [(release.ROOT / f, f) for f in release.CLI_FILES]
        release.archive(self.archive, files, "fixture")
        release.smoke_cli(self.archive, exe, release.source_version())
        with self.assertRaisesRegex(ValueError, "version mismatch"):
            release.smoke_cli(self.archive, exe, "9.9.9")

    def test_cli_build_graph_has_no_gui(self):
        deps = release.run("go", "list", "-deps", "./cmd/cratehop")
        self.assertFalse(any(p.startswith("github.com/wailsapp/") for p in deps.splitlines()))

    def test_document_links_resolve(self):
        # A developer checkout may also contain private, ignored working notes.
        if (release.ROOT / ".git").exists():
            names = release.run("git", "ls-files", "-z", "--", "*.md").split("\0")
            documents = [release.ROOT / name for name in names if name]
        else:
            # An extracted source ZIP has no Git metadata.
            documents = [p for pattern in ("README*.md", "docs/*.md", ".github/**/*.md")
                         for p in release.ROOT.glob(pattern)]
        for document in documents:
            for url in local_links(document):
                self.assertTrue((document.parent / url).is_file(),
                                f"Broken link in {document.name}: {url}")

    def test_cli_manuals_are_self_contained(self):
        for name in release.CLI_FILES:
            document = release.ROOT / name
            self.assertTrue(document.is_file(), name)
            if name.endswith(".md"):
                for url in local_links(document):
                    path = posixpath.normpath(posixpath.join(posixpath.dirname(name), url))
                    self.assertIn(path, (*release.CLI_FILES, "LICENSE"), name)

    def test_macos_bundle_uses_wails_xml_header_and_matching_version(self):
        header = (release.ROOT / "build/darwin/Info.plist").read_bytes().splitlines()[0]
        body = (header + b'\n<plist version="1.0"><dict>'
                b'<key>CFBundleShortVersionString</key><string>0.3.0</string>'
                b'</dict></plist>')
        release.check_bundle_version(body, "0.3.0")
        with self.assertRaisesRegex(ValueError, "version mismatch"):
            release.check_bundle_version(body, "0.2.0")


class PublishedTests(unittest.TestCase):
    def setUp(self):
        from unittest.mock import patch

        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.folder = Path(temp.name)
        self.commit = "a" * 40
        self.assets = {}
        for target in ("darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64",
                       "windows-amd64", "windows-arm64"):
            cli_only = target not in ("darwin-arm64", "linux-amd64", "windows-amd64")
            for name, kind in release.expected("0.3.0", target, cli_only).items():
                path = self.folder / name
                if kind == "source":
                    with zipfile.ZipFile(path, "w") as z:
                        z.comment = self.commit.encode()
                else:
                    path.write_bytes(b"WebAssembly.instantiate")
                self.assets[name] = {"size": path.stat().st_size, "sha256": release.digest(path)}
        self.report = dict(repository="ChenjieXu/cratehop", tag="v0.3.0", version="0.3.0",
                           commit=self.commit, assets=self.assets)
        # Archive layout has independent tests above.
        archives = patch.object(release, "check_archive")
        self.addCleanup(archives.stop)
        self.check = archives.start()

    def verify(self):
        (self.folder / "release.json").write_text(json.dumps(self.report))
        (self.folder / "SHA256SUMS").write_bytes(release.checksums(self.folder, self.assets))
        release.verify_release(self.folder, "v0.3.0", self.commit)

    def test_public_matrix(self):
        self.verify()
        self.assertEqual(self.check.call_count, 10)

    def test_incomplete_even_with_regenerated_checksums(self):
        name = next(iter(self.assets))
        del self.assets[name]
        (self.folder / name).unlink()
        with self.assertRaises(ValueError):
            self.verify()

    def test_wrong_tag_commit_or_repository(self):
        for field, value in (("tag", "v0.4.0"), ("commit", "b"*40), ("repository", "other/repo")):
            old = self.report[field]
            self.report[field] = value
            with self.assertRaises(ValueError):
                self.verify()
            self.report[field] = old

    def test_stale_source_archive(self):
        self.commit = self.report["commit"] = "c" * 40
        with self.assertRaisesRegex(ValueError, "Source"):
            self.verify()

    def test_target_conflicts_with_archive_name(self):
        for suffix in ("cli-linux-arm64.zip", "source.zip", "planner.html"):
            asset = self.assets["CrateHop-0.3.0-" + suffix]
            asset["target"] = "windows-amd64"
            with self.subTest(suffix=suffix), self.assertRaisesRegex(ValueError, "target"):
                self.verify()
            del asset["target"]

    def test_changed_size_or_digest(self):
        asset = next(iter(self.assets.values()))
        for field, value in (("size", 0), ("sha256", "0"*64)):
            old = asset[field]
            asset[field] = value
            with self.assertRaises(ValueError):
                self.verify()
            asset[field] = old
