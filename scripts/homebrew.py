"""Check the CLI formula against a complete public release, or regenerate it."""
import argparse
from pathlib import Path

if __package__:
    from . import release
else:
    import release


def render(tag, assets):
    version = tag[1:]
    base = f"https://github.com/ChenjieXu/cratehop/releases/download/{tag}"
    text = f'''class Cratehop < Formula
  desc "Transfer Docker images over SSH and plan batches offline"
  homepage "https://github.com/ChenjieXu/cratehop"
  version "{version}"
  license "MIT"
'''
    for system, platform in (("macos", "darwin"), ("linux", "linux")):
        text += f"\n  on_{system} do\n"
        blocks = []
        for cpu, arch in (("arm", "arm64"), ("intel", "amd64")):
            name = f"CrateHop-{version}-cli-{platform}-{arch}.zip"
            blocks.append(f'''    on_{cpu} do
      url "{base}/{name}"
      sha256 "{assets[name]["sha256"]}"
    end
''')
        text += "\n".join(blocks) + "  end\n"
    return text + r'''
  def install
    bin.install "cratehop"
    doc.install "ThirdPartyNotices.txt"
  end

  test do
    assert_equal version.to_s, shell_output("#{bin}/cratehop version").strip
    (testpath/"images.txt").write "nginx:1.27-alpine\nredis:7.4\nalpine\nalpine:latest\n"
    plan = JSON.parse(shell_output("#{bin}/cratehop plan --file images.txt --json"))
    assert_equal ["nginx:1.27-alpine", "redis:7.4", "alpine:latest"], plan.fetch("images")
    assert_equal 1, plan.fetch("duplicates")
    assert_empty plan.fetch("issues")
  end
end
'''


def sync(folder, tag, commit, path, *, write=False):
    assets = release.verify_release(folder, tag, commit)
    formula = render(tag, assets)
    if write:
        path.parent.mkdir(exist_ok=True)
        path.write_text(formula, encoding="utf-8")
    elif not path.exists() or path.read_text(encoding="utf-8") != formula:
        raise ValueError(f"Formula differs from {tag}. Review the release and rerun with --write to update.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--write", action="store_true", help="replace Formula/cratehop.rb after verification")
    args = parser.parse_args()
    try:
        sync(args.folder, args.tag, args.commit, release.ROOT / "Formula/cratehop.rb", write=args.write)
    except (KeyError, ValueError, OSError) as error:
        parser.error(str(error))
    print(f"Formula/cratehop.rb matches {args.tag}")
