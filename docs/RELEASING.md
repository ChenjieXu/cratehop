# Reviewing a CrateHop release

Prepare **v0.4.0** from one reviewed commit. A local candidate or a CI artifact does not publish a tag. Use [the release page](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0) for public downloads once the release is live.

## Prepare the tree

1. Update `internal/version/version.go`, `wails.json`, `frontend/package.json` and both version fields at the root of the npm lock together. Start [CHANGELOG.md](CHANGELOG.md) with the candidate version. Review the [compatibility notes](https://github.com/ChenjieXu/cratehop/blob/main/README.md#compatibility).
2. Run `make release-check` with Go 1.24+, Python 3.10+ and Node 22.12+. This exercises the actual CLI and WebAssembly parser on matching inputs. Review [third-party notices](https://github.com/ChenjieXu/cratehop/blob/main/scripts/notices.py) when dependency versions change. The [upstream MIT notice](https://github.com/vuejs/vue-devtools/blob/v6.6.4/LICENSE) for `@vue/devtools-api` is restricted to the locked 6.6.4 archive. Check attribution again on upgrades.
3. Commit the reviewed changes. Use a **fresh checkout** of that commit with no local configuration, vendored overrides or unreleased assets. Record `git rev-parse HEAD`. The prepare command requires Git metadata and an unused output path. An extracted source ZIP supports builds and tests but cannot attest a Git revision.

## Prepare a native candidate

Follow [the platform setup](https://github.com/ChenjieXu/cratehop/blob/main/.github/CONTRIBUTING.md) first. The initial install needs network access. From a clean checkout, run the following commands in order.

```sh
make setup
make candidate
python3 -B scripts/release.py verify build/bin/candidate
```

Use `make candidate CANDIDATE_DIR=build/bin/another-review` for a new run. The Make target runs frontend checks, Go tests, race detection and release checks, then rebuilds the application from source. The native Linux candidate build expects WebKitGTK 4.1.

| File | Review |
| --- | --- |
| `*-desktop-<os>-<arch>.zip` | Native desktop, MIT license and third-party notices. The macOS bundle is signed ad hoc for local testing. There is no Developer ID signature or notarization. |
| `*-cli-<os>-<arch>.zip` | Terminal executable, examples, manuals and notices for the CLI's Go dependency graph. |
| `*-planner.html` | Standalone browser tool containing the Go parser, runtime, examples and notices. Open it directly in a WebAssembly-enabled browser. |
| `*-source.zip` | Git archive of the recorded commit. Its paths are compared with the complete committed file list during packaging. |
| `release.json` | Version, source commit, build origin, target, package mode and SHA-256 digests. |
| `SHA256SUMS` | Digests for each artifact and `release.json`. Keep this set together. |

The verifier checks the exact file set, hashes, metadata and required archive entries. Keep extracted files and review notes in a separate directory. Compare the recorded commit with a trusted checkout. Anyone able to replace all the files could regenerate the checksums. Verify the source of the release separately.

## Build only the CLI

This needs Git, Go and Python. Run from a clean checkout. Use the same `verify` command for cross-compiled packages. The verifier reads the packaged Mach-O, ELF or PE machine field and checks the owner execute bit on Unix. It does not run downloaded files. Run the executable on its target OS before claiming support.

```sh
GOOS=linux GOARCH=amd64 python3 -B scripts/release.py prepare --cli-only --output build/bin/linux-amd64
python3 -B scripts/release.py verify build/bin/linux-amd64
```

Use `darwin`, `linux` or `windows` with `amd64` or `arm64`. Desktop builds run on the native target. For the browser alone use `make planner`. Release tests run an offline file import and recovery check when Chrome or Chromium is on PATH. Set `CHROME_BIN` to select another Chrome executable. The file under `docs/` is its source template.

## Verify before publication

- Rebuild from the extracted source outside the original checkout. Run the [CLI examples](cli.md) on both the source build and packaged CLI. Check the sample, malformed list, exit status, saved-host lookup and cancellation.
- Launch the packaged desktop, switch languages and themes, import a list and compare the copied selection with the planner's download. Use synthetic data for screenshots.
- Follow [the Docker and SSH verification procedure](architecture.md#verification) on disposable hosts. Include interrupted resume, failed host identity checks, skip behavior and post-load cleanup. Record exactly which systems ran the tests.
- Inspect archives and repository history for credentials, personal data and machine-specific paths. Review the [security policy](https://github.com/ChenjieXu/cratehop/blob/main/.github/SECURITY.md), owner, support contact, license, artifact signing and release notes. If signing changes any bytes, generate and verify a fresh set of evidence for those final artifacts.

On GitHub, [CI](https://github.com/ChenjieXu/cratehop/blob/main/.github/workflows/ci.yml) runs checks and builds on three host systems. Select `prepare_candidate` on manual dispatch to assemble a complete set. A separate `live_docker` option runs the Linux local-engine check. The workflow has read-only repository permissions and creates no release, tag or deployment.

## Assemble a review set

On manual dispatch, each OS builds a native desktop and CLI plus a CLI for the other architecture. The Linux job also builds from the extracted source. The assembly job checks all six candidates against the same version and commit before collecting the downloads. It uses the Linux x64 planner and source ZIP to avoid choosing between platform builds by download order.

Keep the **Downloads-&lt;commit&gt;** artifact for review. It expires after 14 days. The three intermediate workflow artifacts expire after two days. If they have expired, rerun all build jobs. Never combine candidates from different commits.

To rehearse locally, download the three platform artifacts and extract each into its own directory below `inputs/`. Each contains `native/` and `cross/`. From the **same clean commit**, use Bash and a fresh output directory.

```bash
version=$(python3 -B scripts/release.py check)
commit=$(git rev-parse HEAD)
python3 -B scripts/release.py assemble inputs/*/{native,cross} \
  --tag "v$version" --commit "$commit" --output downloads
python3 -B scripts/release.py verify-release downloads --tag "v$version" --commit "$commit"
```

The tag is an expected name only. These commands create no tag or public release. Review the 13 files inside `downloads/` individually. Do not publish the outer workflow artifact or the single-platform candidate manifests. Each new asset records its build target and either the GitHub Actions run or a local build. Older candidates without origin metadata are marked `unknown`. Keep the workflow run link with your review notes. Smoke-test each cross-built CLI on its target system.

## Review the v0.4.0 handoff

- Confirm that `python3 -B scripts/release.py check` and the extracted CLI's `version` command both print `0.4.0`. The Git tag includes the leading `v`. Archive names use `CrateHop-0.4.0-` without it.
- Test [retry manifests](cli.md#retry-unconfirmed-images) on a disposable host. Use a fresh output file per attempt. Check completed and skipped comments, an interrupted transfer and refusal to overwrite an existing file. Keep private image names out of public logs.
- For the reviewed tag and commit, attach the 13 individual files from the consolidated directory. Keep the source ZIP and planner from the Linux x64 candidate. Never mix in a single-platform manifest. Include the v0.3.0 inventory warning, platform signing limits and checksum instructions in the release notes.
- After publication, check the [package table](index.md#get-the-right-package) and the [Chinese guide](zh.md) against the uploaded names. Confirm that the public tag resolves to the same reviewed commit before comparing bytes.

## Verify public downloads

The candidate verifier expects one target. The public release combines six CLI archives, three desktop archives (Apple silicon, Linux x64 and Windows x64), the source ZIP and the offline planner. Download all 13 assets, including the two manifests, into an empty directory. Run from the current checkout with GitHub CLI and Python 3.10+.

```sh
tag=v0.4.0
commit=$(gh api "repos/ChenjieXu/cratehop/commits/$tag" --jq .sha)
gh release download "$tag" --repo ChenjieXu/cratehop --dir downloads
python3 -B scripts/release.py verify-release downloads --tag "$tag" --commit "$commit"
```

The read-only **Check public downloads** workflow repeats this on publication or manual dispatch. It checks the tag, commit, source ZIP comment, archive layout, byte counts and both manifests. It never launches downloads. A passing check does not authenticate the publisher or prove that every binary runs. Compare the commit with the one recorded during review.

Native preparation now runs the packaged CLI outside the checkout against both bundled examples. Cross-built binaries still need their own target checks. If a public check fails, pause promotion, compare the failed assets with the reviewed candidates and record the affected targets. Publish corrected bytes under a new version and keep the original tag intact.

## Update the Homebrew CLI formula

After verifying the public downloads, update the tap in a separate pull request from the default branch. Reuse the reviewed `tag`, `commit` and complete `downloads` directory above. The script verifies all 13 files before deriving the four macOS and Linux CLI URLs and SHA-256 values.

```sh
python3 -B scripts/homebrew.py downloads --tag "$tag" --commit "$commit" --write
git diff -- Formula/cratehop.rb
python3 -B scripts/homebrew.py downloads --tag "$tag" --commit "$commit"
```

Without `--write` the command only checks for drift. Edit the generator for changes to installation or test logic. Before merging, test the proposed formula in a clean Homebrew environment with `brew install`, `brew test` and `brew uninstall`. The [tap instructions](cli.md#homebrew) use the default branch, so they will still select the previous formula until the update lands.
