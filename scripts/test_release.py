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
        with zipfile.ZipFile(self.archive, "w") as z:
            for item in ("LICENSE", "ThirdPartyNotices.txt", "examples/images.txt", "cratehop"):
                z.writestr(item, "fixture")
        release.record(self.folder, "0.3.0", "1" * 40, "linux-amd64", True)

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
        for missing in ("LICENSE", "cratehop", "ThirdPartyNotices.txt", "examples/images.txt"):
            with zipfile.ZipFile(self.archive, "w") as z:
                for f in ("LICENSE", "cratehop", "ThirdPartyNotices.txt", "examples/images.txt"):
                    if f != missing:
                        z.writestr(f, "fixture")
            with self.assertRaises(ValueError):
                release.check_archive(self.archive, "cli", "linux")

    def test_untrusted_archive_path(self):
        with zipfile.ZipFile(self.archive, "a") as z:
            z.writestr("../bad", "x")
        with self.assertRaises(ValueError):
            release.check_archive(self.archive, "cli", "linux")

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
