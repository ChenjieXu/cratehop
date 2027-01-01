"""Build and verify local release candidates. No network publishing commands."""
import argparse
import hashlib
import json
import os
import plistlib
import re
import shutil
import subprocess
import tempfile
import zipfile
from pathlib import Path, PurePosixPath

if __package__:
    from . import notices, planner
else:
    import notices
    import planner

ROOT = Path(__file__).resolve().parents[1]
CLI_FILES = (
    "examples/images.txt", "examples/invalid.txt",
    "docs/cli.md", "docs/architecture.md", "docs/troubleshooting.md",
    ".github/SECURITY.md", ".github/ISSUE_TEMPLATE/bug_report.md",
)
DESKTOP_TARGETS = ("darwin-arm64", "linux-amd64", "windows-amd64")
CLI_TARGETS = DESKTOP_TARGETS + ("darwin-amd64", "linux-arm64", "windows-arm64")
TARGET = r"(darwin|windows|linux)-(arm64|amd64)"
VERSION = r"[0-9]+\.[0-9]+\.[0-9]+"


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def source_version():
    v = read_json(ROOT / "wails.json")["info"]["productVersion"]
    lock = read_json(ROOT / "frontend/package-lock.json")
    values = [read_json(ROOT / "frontend/package.json")["version"],
              lock["version"], lock["packages"][""]["version"]]
    if not re.fullmatch(VERSION, v) or any(x != v for x in values):
        raise ValueError("Wails, package.json and npm lock versions must match")
    cli = (ROOT / "internal/version/version.go").read_text(encoding="utf-8")
    if not re.search(r'^const Version = "' + re.escape(v) + '"$', cli, re.MULTILINE):
        raise ValueError("CLI and desktop versions must match")
    changelog = (ROOT / "docs/CHANGELOG.md").read_text(encoding="utf-8")
    heading = next((s for s in changelog.splitlines() if s.startswith("## ")), "")
    if not re.search(r"\b" + re.escape(v) + r"\b", heading):
        raise ValueError("Changelog must start with the candidate version")
    return v


def check_bundle_version(plist, version):
    # Wails starts with a DOCTYPE, which plistlib does not auto-detect.
    metadata = plistlib.loads(plist, fmt=plistlib.FMT_XML)
    if metadata["CFBundleShortVersionString"] != version:
        raise ValueError("Application version mismatch")


def check_binary(z, name, target):
    """Inspect machine fields of our 64-bit packages without executing them."""
    with z.open(name) as stream:
        header = stream.read(4096)
    actual = None
    if len(header) >= 64:
        if header.startswith(b"\x7fELF\x02\x01"):  # ELF64, little-endian
            actual = {62: "linux-amd64", 183: "linux-arm64"}.get(int.from_bytes(header[18:20], "little"))
        elif header.startswith(b"\xcf\xfa\xed\xfe"):  # Mach-O 64, little-endian
            cpu = int.from_bytes(header[4:8], "little")
            actual = {0x01000007: "darwin-amd64", 0x0100000C: "darwin-arm64"}.get(cpu)
        elif header.startswith(b"MZ"):
            pe = int.from_bytes(header[60:64], "little")
            if pe >= 64 and header[pe:pe + 4] == b"PE\0\0":
                machine = int.from_bytes(header[pe + 4:pe + 6], "little")
                actual = {0x8664: "windows-amd64", 0xAA64: "windows-arm64"}.get(machine)
    if actual != target:
        raise ValueError(f"Unexpected binary target for {name}: expected {target}, found {actual}")
    if not target.startswith("windows-") and not (z.getinfo(name).external_attr >> 16) & 0o100:
        raise ValueError(f"Missing execute permission for {name}")


def check_archive(path, kind, target, version=None):
    system = target.partition("-")[0]
    exe = "cratehop.exe" if system == "windows" else "cratehop"
    required = {"LICENSE", "ThirdPartyNotices.txt"}
    if kind == "source":
        required = {"CrateHop/" + p for p in ("LICENSE", "docs/planner.html", "go.mod",
                    "go.sum", "README.md", "examples/images.txt", "cmd/cratehop/main.go",
                    "internal/parser/manifest.go", "cmd/planner/main_js.go", "wails.json",
                    "frontend/src/main.ts", "scripts/release.py", "Makefile", "frontend/package-lock.json")}
    elif kind == "cli":
        required.update((exe, "examples/images.txt", "examples/invalid.txt", "docs/cli.md"))
    else:
        if system == "darwin":
            exe = "CrateHop.app/Contents/MacOS/cratehop"
        required.add(exe)
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        if len(names) != len(set(names)) or z.testzip() is not None:
            raise ValueError(f"Bad zip or duplicate entries in {path.name}")
        for name in names:
            p = PurePosixPath(name)
            if p.is_absolute() or ".." in p.parts or "\\" in name or ":" in name:
                raise ValueError("Unsafe ZIP entry")
        for name in required:
            if name not in names or not z.getinfo(name).file_size:
                raise ValueError(f"{path.name} missing {name}")
        if kind != "source":
            check_binary(z, exe, target)
        if kind == "desktop" and system == "darwin":
            check_bundle_version(z.read("CrateHop.app/Contents/Info.plist"), version)


def expected(v, target, cli_only):
    if not re.fullmatch(TARGET, target) or not re.fullmatch(VERSION, v):
        raise ValueError("Unexpected version or target")
    base = "CrateHop-" + v
    files = {f"{base}-cli-{target}.zip": "cli"}
    if not cli_only:
        files.update({f"{base}-desktop-{target}.zip": "desktop",
                      f"{base}-source.zip": "source", f"{base}-planner.html": "planner"})
    return files


def digest(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def record(folder, version, revision, target, cli_only):
    files = expected(version, target, cli_only)
    run_id = os.environ.get("GITHUB_RUN_ID", "")
    repo = os.environ.get("GITHUB_REPOSITORY", "")
    build = f"https://github.com/{repo}/actions/runs/{run_id}" if run_id.isdecimal() and repo else "local"
    evidence = dict(version=version, commit=revision, target=target, cli_only=cli_only, build=build,
                    sha256={name: digest(folder / name) for name in sorted(files)})
    write_manifests(folder, evidence, files)


def write_manifests(folder, evidence, files):
    meta = folder / "release.json"
    meta.write_bytes((json.dumps(evidence, indent=2) + "\n").encode())
    (folder / "SHA256SUMS").write_bytes(checksums(folder, files))


def checksums(folder, files):
    return "".join(f"{digest(folder/name)}  {name}\n" for name in sorted([*files, "release.json"])).encode()


def verify(folder):
    if any(f.is_symlink() or not f.is_file() for f in folder.iterdir()):
        raise ValueError("Candidate directory must contain regular files only")
    report = read_json(folder / "release.json")
    if type(report["cli_only"]) is not bool or not re.fullmatch(r"[0-9a-f]{40,64}", report["commit"]):
        raise ValueError("Invalid source revision or package mode")
    files = expected(report["version"], report["target"], report["cli_only"])
    verify_files(folder, files, report["sha256"])
    if not report["cli_only"]:
        check_source_commit(folder, report["version"], report["commit"])
    return report


def check_source_commit(folder, version, commit):
    with zipfile.ZipFile(folder / f"CrateHop-{version}-source.zip") as source:
        if source.comment != commit.encode():
            raise ValueError("Source ZIP commit mismatch")


def assemble(candidates, destination, tag, commit):
    """Combine already built artifacts. Do not rebuild or execute their contents."""
    assets = {}
    seen = set()
    for folder in candidates:
        report = verify(folder)
        target = report["target"]
        if target in seen or report["commit"] != commit or "v" + report["version"] != tag:
            raise ValueError(f"Duplicate target or inconsistent candidate: {target}")
        if report["cli_only"] != (target not in DESKTOP_TARGETS):
            raise ValueError(f"Wrong package mode for {target}")
        seen.add(target)
        for name, checksum in report["sha256"].items():
            # Only use the source ZIP and planner exercised by the Linux job.
            if name.endswith(("-source.zip", "-planner.html")) and target != "linux-amd64":
                continue
            output = destination / name
            shutil.copyfile(folder / name, output)
            assets[name] = {"size": output.stat().st_size, "sha256": checksum, "target": target,
                            "build": report.get("build", "unknown")}
    if seen != set(CLI_TARGETS):
        raise ValueError("Missing release targets: " + ", ".join(sorted(set(CLI_TARGETS) - seen)))
    manifest = dict(repository="ChenjieXu/cratehop", tag=tag, version=tag[1:], commit=commit,
                    assets=dict(sorted(assets.items())))
    write_manifests(destination, manifest, assets)
    verify_release(destination, tag, commit)


def verify_release(folder, tag, commit):
    """Verify the consolidated public downloads against the selected Git tag."""
    if not re.fullmatch("v" + VERSION, tag) or not re.fullmatch("[0-9a-f]{40}", commit):
        raise ValueError("Expected a version tag and full commit SHA")
    if any(f.is_symlink() or not f.is_file() for f in folder.iterdir()):
        raise ValueError("Release directory must contain regular files only")
    report = read_json(folder / "release.json")
    v = tag[1:]
    if (report["repository"], report["tag"], report["version"], report["commit"]) != (
            "ChenjieXu/cratehop", tag, v, commit):
        raise ValueError("Release metadata does not match the selected tag")
    files = {}
    targets = {}
    for target in CLI_TARGETS:
        for name, kind in expected(v, target, target not in DESKTOP_TARGETS).items():
            files[name] = kind
            targets[name] = "linux-amd64" if kind in ("source", "planner") else target
    assets = report["assets"]
    if set(assets) != set(files):
        raise ValueError("Incomplete release matrix")
    for name in files:
        # The first public release predates per-file target metadata.
        if assets[name].get("target", targets[name]) != targets[name]:
            raise ValueError(f"Unexpected build target for {name}")
        if assets[name]["size"] != (folder / name).stat().st_size:
            raise ValueError(f"Unexpected size for {name}")
    verify_files(folder, files, {name: assets[name]["sha256"] for name in files})
    check_source_commit(folder, v, commit)
    return assets


def verify_files(folder, files, hashes):
    if {p.name for p in folder.iterdir()} != set(files) | {"release.json", "SHA256SUMS"}:
        raise ValueError("Missing or unrelated artifacts")
    if hashes != {name: digest(folder / name) for name in files}:
        raise ValueError("Artifact digest mismatch")
    if (folder / "SHA256SUMS").read_bytes() != checksums(folder, files):
        raise ValueError("Checksum file mismatch")
    for name, kind in files.items():
        if kind == "planner":
            text = (folder / name).read_text(encoding="utf-8")
            if "WebAssembly.instantiate" not in text or "@@WASM_BASE64@@" in text:
                raise ValueError("Unbuilt planner")
        else:
            parts = Path(name).stem.split("-", 3)
            check_archive(folder / name, kind, parts[3] if kind != "source" else "", parts[1])


def run(*cmd, **kw):
    return subprocess.check_output(cmd, cwd=ROOT, encoding="utf-8", **kw).strip()


def archive(dest, files, terms):
    with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as z:
        z.write(ROOT / "LICENSE", "LICENSE")
        z.writestr("ThirdPartyNotices.txt", terms)
        for file, name in files:
            z.write(file, name)


def smoke_cli(archive_path, exe, version):
    """Run only our freshly built native package outside the source tree."""
    with tempfile.TemporaryDirectory() as tmp, zipfile.ZipFile(archive_path) as z:
        binary = Path(z.extract(exe, tmp))
        binary.chmod(0o755)
        if subprocess.check_output([binary, "version"], cwd=tmp, text=True, timeout=15).strip() != version:
            raise ValueError("CLI version mismatch")
        for name, status, images, duplicates, issues in (
            ("images", 0, ["nginx:1.27-alpine", "redis:7.4", "alpine:latest"], 1, []),
            ("invalid", 2, ["alpine:3.21"], 0, [{"line": 3, "code": "invalid_reference"},
                                               {"line": 4, "code": "digest_unsupported"}]),
        ):
            sample = f"examples/{name}.txt"
            z.extract(sample, tmp)
            result = subprocess.run([binary, "plan", "--file", sample, "--json"], cwd=tmp,
                                    stdout=subprocess.PIPE, timeout=15)
            if result.returncode != status or json.loads(result.stdout) != {
                    "images": images, "duplicates": duplicates, "issues": issues}:
                raise ValueError(f"Packaged CLI failed on {sample}")


def prepare(folder, cli_only):
    v = source_version()
    if run("git", "status", "--porcelain"):
        raise ValueError("Use a clean checkout to prepare candidates")
    commit = run("git", "rev-parse", "HEAD")
    system, arch, host, cpu = run("go", "env", "GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH").splitlines()
    target = f"{system}-{arch}"
    packages = {kind: folder / name for name, kind in expected(v, target, cli_only).items()}
    exe = "cratehop.exe" if system == "windows" else "cratehop"
    if not cli_only and (system, arch) != (host, cpu):
        raise ValueError("Only CLI packages may be cross-compiled")
    # Wails builds with -buildvcs=false. Rebuild from this checkout instead
    # of assigning a commit to a potentially stale desktop binary.
    if not cli_only:
        (ROOT / "frontend/dist").mkdir(exist_ok=True)
        (ROOT / "frontend/dist/.keep").touch()
        subprocess.run(["wails", "generate", "module"], cwd=ROOT, check=True)
        subprocess.run([shutil.which("npm") or "npm", "run", "build"], cwd=ROOT / "frontend", check=True)
        flags = ["-tags", "webkit2_41"] if system == "linux" else []
        subprocess.run(["wails", "build", "-m", "-s", "-skipbindings", "-skipembedcreate",
                        "-nosyncgomod", "-trimpath", *flags], cwd=ROOT, check=True)
    with tempfile.TemporaryDirectory() as work:
        binary = Path(work) / exe
        run("go", "build", "-trimpath", "-mod=readonly", "-ldflags=-s -w", "-o", str(binary),
            "./cmd/cratehop", env=dict(os.environ, CGO_ENABLED="0"))
        files = [(binary, exe)] + [(ROOT / p, p) for p in CLI_FILES]
        archive(packages["cli"], files, notices.generate_cli(ROOT))
        if (system, arch) == (host, cpu):
            smoke_cli(packages["cli"], exe, v)
        if not cli_only:
            terms = notices.generate(ROOT)
            app = ROOT / "build/bin/CrateHop.app"
            desktop = app / "Contents/MacOS/cratehop" if system == "darwin" else ROOT / "build/bin" / exe
            metadata = run("go", "version", "-m", str(desktop))
            if f"GOARCH={arch}" not in metadata or f"GOOS={system}" not in metadata:
                raise ValueError("Unexpected desktop build target")
            files = [(desktop, exe)]
            if system == "darwin":
                bundle = Path(work) / app.name
                shutil.copytree(app, bundle)
                resources = bundle / "Contents/Resources"
                shutil.copyfile(ROOT / "LICENSE", resources / "LICENSE.txt")
                (resources / "ThirdPartyNotices.txt").write_bytes(terms.encode())
                run("codesign", "--force", "--sign", "-", str(bundle))
                run("codesign", "--verify", "--deep", "--strict", str(bundle))
                files = [(p, p.relative_to(work).as_posix()) for p in sorted(bundle.rglob("*")) if p.is_file()]
            archive(packages["desktop"], files, terms)
            run("git", "archive", "--prefix=CrateHop/", "--format=zip",
                "--output=" + str(packages["source"]), commit)
            tracked = run("git", "ls-tree", "-r", "-z", "--name-only", commit)
            with zipfile.ZipFile(packages["source"]) as source:
                entries = {f.filename for f in source.infolist() if not f.is_dir()}
                if entries != {"CrateHop/" + p for p in tracked.split("\0") if p}:
                    raise ValueError("Source ZIP contents differ from the committed tree")
            template = (ROOT / "docs/planner.html").read_text(encoding="utf-8")
            packages["planner"].write_bytes(planner.build(ROOT, template).encode())
    if run("git", "rev-parse", "HEAD") != commit or run("git", "status", "--porcelain"):
        raise ValueError("Source changed during build")
    record(folder, v, commit, target, cli_only)
    verify(folder)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    commands = ap.add_subparsers(dest="command", required=True)
    commands.add_parser("check")
    pack = commands.add_parser("prepare")
    pack.add_argument("--output", type=Path, required=True)
    pack.add_argument("--cli-only", action="store_true")
    commands.add_parser("verify").add_argument("folder", type=Path)
    public = commands.add_parser("verify-release")
    public.add_argument("folder", type=Path)
    bundle = commands.add_parser("assemble")
    bundle.add_argument("candidates", type=Path, nargs="+")
    bundle.add_argument("--output", type=Path, required=True)
    for command in (public, bundle):
        command.add_argument("--tag", required=True)
        command.add_argument("--commit", required=True)
    opts = ap.parse_args()
    try:
        if opts.command == "verify":
            verify(opts.folder)
        elif opts.command == "verify-release":
            verify_release(opts.folder, opts.tag, opts.commit)
        elif opts.command == "check":
            print(source_version())
        else:
            folder = opts.output.resolve()
            folder.parent.mkdir(parents=True, exist_ok=True)
            if folder.exists():
                raise ValueError("Choose a new output directory")
            with tempfile.TemporaryDirectory(dir=folder.parent) as tmp:
                stage = Path(tmp) / "artifacts"
                stage.mkdir()
                if opts.command == "assemble":
                    assemble(opts.candidates, stage, opts.tag, opts.commit)
                else:
                    prepare(stage, opts.cli_only)
                stage.rename(folder)
    except (OSError, ValueError, KeyError, TypeError, zipfile.BadZipFile, subprocess.SubprocessError) as err:
        ap.error(str(err))


if __name__ == "__main__":
    main()
