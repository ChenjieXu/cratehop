# Reviewing a CrateHop release

The build produces local preview packages. Publication is a separate maintainer decision. Keep unreleased work labeled as a preview in the changelog.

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
| `release.json` | Version, source commit, target, package mode and SHA-256 digests. |
| `SHA256SUMS` | Digests for each artifact and `release.json`. Keep this set together. |

The verifier checks the exact file set, hashes, metadata and required archive entries. Keep extracted files and review notes in a separate directory. Compare the recorded commit with a trusted checkout. Anyone able to replace all the files could regenerate the checksums. Verify the source of the release separately.

## Build only the CLI

This needs Git, Go and Python. Run from a clean checkout. Use the same `verify` command for cross-compiled packages. Run the executable on its target OS before claiming support.

```sh
GOOS=linux GOARCH=amd64 python3 -B scripts/release.py prepare --cli-only --output build/bin/linux-amd64
python3 -B scripts/release.py verify build/bin/linux-amd64
```

Use `darwin`, `linux` or `windows` with `amd64` or `arm64`. Desktop builds run on the native target. For the browser alone use `make planner`. The file under `docs/` is its source template.

## Verify before publication

- Rebuild from the extracted source outside the original checkout. Run the [CLI examples](cli.md) on both the source build and packaged CLI. Check the sample, malformed list, exit status, saved-host lookup and cancellation.
- Launch the packaged desktop, switch languages and themes, import a list and compare the copied selection with the planner's download. Use synthetic data for screenshots.
- Follow [the Docker and SSH verification procedure](architecture.md#verification) on disposable hosts. Include interrupted resume, failed host identity checks, skip behavior and post-load cleanup. Record exactly which systems ran the tests.
- Inspect archives and repository history for credentials, personal data and machine-specific paths. Review the [security policy](https://github.com/ChenjieXu/cratehop/blob/main/.github/SECURITY.md), owner, support contact, license, artifact signing and release notes. If signing changes any bytes, generate and verify a fresh set of evidence for those final artifacts.

On GitHub, [CI](https://github.com/ChenjieXu/cratehop/blob/main/.github/workflows/ci.yml) runs checks and builds on three host systems. Manual dispatch can request `prepare_candidate` to upload review artifacts for 14 days. A separate `live_docker` option runs the Linux local-engine check. The workflow has read-only repository permissions and creates no release, tag or deployment.

## Verify public downloads

The candidate verifier expects one target. The public release combines six CLI archives, three desktop archives (Apple silicon, Linux x64 and Windows x64), the source ZIP and the offline planner. Download all 13 assets, including the two manifests, into an empty directory. Run from the current checkout with GitHub CLI and Python 3.10+.

```sh
tag=v0.3.0
commit=$(gh api "repos/ChenjieXu/cratehop/commits/$tag" --jq .sha)
gh release download "$tag" --repo ChenjieXu/cratehop --dir downloads
python3 -B scripts/release.py verify-release downloads --tag "$tag" --commit "$commit"
```

The read-only **Check public downloads** workflow repeats this on publication or manual dispatch. It checks the tag, commit, source ZIP comment, archive layout, byte counts and both manifests. It never launches downloads. A passing check does not authenticate the publisher or prove that every binary runs. Compare the commit with the one recorded during review.

Native preparation now runs the packaged CLI outside the checkout against both bundled examples. Cross-built binaries still need their own target checks. If a public check fails, pause promotion, compare the failed assets with the reviewed candidates and record the affected targets. Publish corrected bytes under a new version and keep the original tag intact.
