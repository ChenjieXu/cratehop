"""Build third-party notices after npm ci and the desktop frontend build."""

import argparse
import json
import os
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SEPARATOR = "\n\n" + "-" * 70 + "\n\n"
LICENSE = re.compile(r"(?:licen[cs]e|copying)(?:[._-].*)?", re.I)
NOTICE = re.compile(r"(?:notice|patents|thirdpartynoticetext)(?:[._-].*)?", re.I)

# The npm tarball omits the repository license. Use the tagged upstream copy.
# https://github.com/vuejs/vue-devtools/blob/v6.6.4/LICENSE
DEVTOOLS_INTEGRITY = "sha512-sGhTPMuXqZ1rVOk32RylztWkfXTRhuS7vgAKv0zjqk8gbsHkJ7xfFf+jbySxt7tWObEJwyKaHMikV/WGDiQm8g=="
DEVTOOLS_LICENSE = """The MIT License (MIT)

Copyright (c) 2014-present Evan You

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
"""


def go(root, *args, env=None):
    try:
        return subprocess.check_output(["go", *args], cwd=root, env=env,
                                       encoding="utf-8", stderr=subprocess.DEVNULL)
    except subprocess.CalledProcessError as exc:
        raise ValueError(f"go {args[0]} failed (exit {exc.returncode}). "
                         "Check the target and downloaded Go modules.") from None


def documents(label, directory, prefix="", fallback=None):
    """A nested package's license cannot stand in for its parent module."""
    found = False
    for path in sorted(directory.iterdir()):
        license_file = LICENSE.fullmatch(path.name)
        if not (license_file or NOTICE.fullmatch(path.name)) or not path.is_file():
            continue
        text = path.read_text(encoding="utf-8-sig").strip()
        if not text:
            raise ValueError(f"Empty {path.name} for {label}")
        found = found or bool(license_file)
        yield f"{label} · {prefix}{path.name}\n\n{text}"
    if not found and not prefix:
        if not fallback:
            raise ValueError(f"Missing LICENSE for {label}")
        yield f"{label} · MIT (upstream v6.6.4)\n\n{fallback.strip()}"


def go_notices(root, *, cli=False):
    build_env = dict(os.environ, CGO_ENABLED="0") if cli else None
    env = json.loads(go(root, "env", "-json", "GOROOT", "GOVERSION", env=build_env))
    runtime = Path(env["GOROOT"])
    # Homebrew installs the runtime under libexec and the license beside it.
    if runtime.name == "libexec" and not (runtime / "LICENSE").exists():
        runtime = runtime.parent
    yield from documents("Go runtime " + env["GOVERSION"], runtime)

    # Keep the CLI graph independent of Wails build tags and embedded assets.
    template = ("{{if and .Module (not .Module.Main)}}"
                "{{.Module.Path}}\t{{.Module.Version}}\t{{.Module.Dir}}\t{{.Dir}}{{end}}")
    tags = [] if cli else ["-tags=desktop,production"]
    target = "./cmd/cratehop" if cli else "./..."
    rows = go(root, "list", "-mod=readonly", "-deps", *tags, "-f", template,
              target, env=build_env)
    modules = {}
    for row in rows.splitlines():
        name, version, directory, package = row.split("\t")
        if not version or not directory:
            raise ValueError(f"Missing downloaded module or version for {name}")
        base = Path(directory)
        folders = modules.setdefault((name, version, base), set())
        # Wails embeds components with their own licenses inside the module.
        relative = Path(package).relative_to(base)
        folders.update([relative, *relative.parents])
    for (name, version, base), folders in sorted(modules.items()):
        for folder in sorted(folders):
            prefix = folder.as_posix() + "/" if folder.parts else ""
            yield from documents(f"{name} {version}", base / folder, prefix)


def npm_notices(frontend):
    lock = json.loads((frontend / "package-lock.json").read_text(encoding="utf-8"))
    # Vite's preload helper and Tailwind CSS are embedded in production.
    embedded = {"node_modules/vite", "node_modules/tailwindcss"}
    for location, entry in sorted(lock["packages"].items()):
        if not location or (entry.get("dev") and location not in embedded):
            continue
        directory = frontend / location
        directory.resolve().relative_to((frontend / "node_modules").resolve())
        manifest = directory / "package.json"
        if entry.get("optional") and not manifest.exists():
            continue
        name = entry.get("name", location.split("node_modules/")[-1])
        version = entry["version"]
        package = json.loads(manifest.read_text(encoding="utf-8")) if manifest.exists() else {}
        if package.get("name") != name or package.get("version") != version:
            raise ValueError(f"Missing or stale {name} {version}. Run npm ci in frontend")
        fallback = None
        if (name == "@vue/devtools-api" and version == "6.6.4"
                and entry.get("integrity") == DEVTOOLS_INTEGRITY
                and package.get("license") == "MIT"):
            fallback = DEVTOOLS_LICENSE
        yield from documents(f"{name} {version}", directory, fallback=fallback)


def render(sections):
    return SEPARATOR.join(dict.fromkeys(sections)) + "\n"


def generate_cli(root):
    """Match the CGO-disabled release build for the active GOOS and GOARCH."""
    return render(go_notices(root, cli=True))


def generate(root):
    return render([*go_notices(root), *npm_notices(root / "frontend")])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    output = parser.parse_args().output
    try:
        text = generate(ROOT)
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_bytes(text.encode("utf-8"))
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
