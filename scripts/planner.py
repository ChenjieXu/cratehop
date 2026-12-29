"""Bundle the offline CrateHop planner into one HTML file with Go and Python 3."""

import argparse
import base64
import html
import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

if __package__:
    from .notices import SEPARATOR, documents
else:
    from notices import SEPARATOR, documents


ROOT = Path(__file__).resolve().parents[1]
TARGET = "./cmd/planner"


def render(template, *, runtime, wasm, notices, example, invalid, version):
    values = {
        "WASM_EXEC": runtime.replace("</script", r"<\/script"),
        "WASM_BASE64": base64.b64encode(wasm).decode("ascii"),
        "NOTICES": html.escape(notices),
        "EXAMPLE": html.escape(example),
        "INVALID": html.escape(invalid),
        "VERSION": html.escape(version),
    }
    for name in values:
        if f"@@{name}@@" not in template:
            raise ValueError(f"Missing template token {name}")
    # Substitute once so that sample text can itself contain placeholder syntax.
    return re.sub(r"@@([A-Z0-9_]+)@@", lambda match: values[match[1]], template)


def build(root, template):
    env = dict(os.environ, GOOS="js", GOARCH="wasm", GOWORK="off", GOFLAGS="")

    def go(*args):
        return subprocess.check_output(["go", *args], cwd=root, env=env, encoding="utf-8")

    info = json.loads(go("env", "-json", "GOROOT", "GOVERSION"))
    goroot = Path(info["GOROOT"])
    runtime = (goroot / "lib/wasm/wasm_exec.js").read_text(encoding="utf-8")
    license_dir = goroot
    if goroot.name == "libexec" and not (goroot / "LICENSE").exists():
        license_dir = goroot.parent

    with tempfile.TemporaryDirectory() as directory:
        output = Path(directory) / "planner.wasm"
        go("build", "-mod=readonly", "-trimpath", "-buildvcs=false",
           "-ldflags=-s -w", "-o", str(output), TARGET)
        wasm = output.read_bytes()

    # Only the modules linked into the browser target belong in this bundle.
    fmt = ("{{if and .Module (not .Module.Main)}}"
           "{{.Module.Path}}\t{{.Module.Version}}\t{{.Module.Dir}}{{end}}")
    rows = go("list", "-deps", "-mod=readonly", "-f", fmt, TARGET)
    terms = [*documents("CrateHop", root),
             *documents("Go runtime " + info["GOVERSION"], license_dir)]
    for row in sorted(set(rows.splitlines())):
        module, version, directory = row.split("\t")
        if not version or not directory:
            raise ValueError(f"Missing module metadata for {module}")
        terms.extend(documents(f"{module} {version}", Path(directory)))

    project = json.loads((root / "wails.json").read_text(encoding="utf-8"))
    assets = root / "frontend/src/assets"
    route = base64.b64encode((assets / "route.svg").read_bytes()).decode("ascii")
    template = template.replace("@@MARK@@", (assets / "mark.svg").read_text(encoding="utf-8"))
    template = template.replace("@@ROUTE@@", route)
    return render(template, runtime=runtime, wasm=wasm, notices=SEPARATOR.join(terms),
                  example=(root / "examples/images.txt").read_text(encoding="utf-8"),
                  invalid=(root / "examples/invalid.txt").read_text(encoding="utf-8"),
                  version=project["info"]["productVersion"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    output = parser.parse_args().output
    template = ROOT / "docs/planner.html"
    if output.resolve() == template:
        parser.error("Choose an output path different from the source template")
    try:
        page = build(ROOT, template.read_text(encoding="utf-8"))
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_bytes(page.encode("utf-8"))
    except (ValueError, OSError, KeyError, subprocess.CalledProcessError) as exc:
        parser.error(str(exc))


if __name__ == "__main__":
    main()
