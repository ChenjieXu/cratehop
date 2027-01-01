# Contributing to CrateHop

English and Chinese reports and pull requests are welcome. Use the issue templates for bugs and feature requests. For vulnerabilities and accidental disclosures, follow [SECURITY.md](SECURITY.md) privately.

## Set up a checkout

For the CLI only, run `go test ./cmd/cratehop ./internal/parser` and `make cli` using Go 1.24+. To work on the desktop, use Go 1.24 or newer, Node.js 22.12 or newer with npm, and the Wails v2 CLI matching `go.mod`. The planner and release tools use the Python 3.10+ standard library. Run commands from the repository root. The [release guide](../docs/RELEASING.md#assemble-a-review-set) explains how to combine native and cross-built candidates without publishing anything. The Makefile requires GNU Make and a POSIX shell. On Windows you can run the individual commands in Git Bash.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0
wails doctor
make setup
make check release-check build
```

Make sure the Go binary directory is on your PATH. Resolve any missing native build tools reported by Wails. [CI](workflows/ci.yml) uses the WebKitGTK 4.1 development headers on Ubuntu 24.04. For WebKitGTK 4.0, run `make build WAILS_FLAGS=`.

| Target | Purpose |
| --- | --- |
| `make cli` | Build the terminal program in `build/bin/cli/` using Go alone. |
| `make planner` | Build the offline HTML from the same parser and the sample text files. |
| `make release-check` | Test package validation, third-party notices and agreement between the native and browser planners. |
| `make candidate` | Rebuild and verify a complete native candidate from a clean checkout after setup. See [RELEASING.md](../docs/RELEASING.md). |
| `make setup` | Download Go modules and install the locked npm dependency tree. This replaces `frontend/node_modules`. |
| `make bindings` | Create the Go embed input and regenerate the Wails runtime and types. |
| `make frontend` | Generate bindings, type-check Vue and build production assets. |
| `make check` | Build frontend assets, check Go formatting and module integrity, run vet, Go tests and Vitest. |
| `make race` | Run Go tests with the race detector on a supported native toolchain. |
| `make smoke` | Open the native desktop with temporary settings. Preview, cancel and import a sample, then check filtering, selection and the no-host guard. Use `xvfb-run -a make smoke` on headless Linux with WebKitGTK 4.1. |
| `make live` | Optional [local Docker round trip](../docs/architecture.md#verification). Requires an explicit Unix socket, the Docker CLI, a POSIX host and race detector support. |
| `make build` | Build the native application in `build/bin/`. |

### Without Make

These commands use the same order as CI. Go embeds `frontend/dist` when compiling the bindings generator, so a clean checkout needs a placeholder before Vite builds the real assets.

```sh
if [ "$(go env GOHOSTOS)" = darwin ]; then
  export SDKROOT="$(xcrun --sdk macosx --show-sdk-path)"
  export CGO_CFLAGS="-O2 -g -mmacosx-version-min=13.0"
  export CGO_LDFLAGS="-O2 -g -mmacosx-version-min=13.0"
fi
go mod download
go mod verify
cd frontend
npm ci --registry=https://registry.npmjs.org --replace-registry-host=always
mkdir -p dist
touch dist/.keep
cd ..
wails generate module
cd frontend
npm test
npm run build
cd ..
go vet ./...
go vet -tags docker_e2e ./internal/transfer
GOOS=js GOARCH=wasm go vet ./cmd/planner
go test ./...
python3 -B scripts/release.py check
python3 -B -m unittest discover -s scripts -p 'test_*.py'
wails build -m -s -skipbindings -skipembedcreate -nosyncgomod -trimpath
```

Append `-tags webkit2_41` to the last command on WebKitGTK 4.1. Always regenerate bindings and rebuild frontend assets before packaging. The final command skips these phases and leaves module resolution to the preceding steps.

## Submit a change

1. Start with a focused branch and describe the user-visible problem. For fixes, reproduce the failure with a regression test. For refactors, record the cleanup plan and lock down existing behavior first.
2. Keep patches small, run `gofmt` on edited Go files and reuse existing components and dependencies. Document any new dependency or compatibility change.
3. Run `make check release-check build` and use `make race` for concurrency changes. Describe any checks that require a real Docker daemon or SSH host. Use only isolated test hosts you control.
4. Stage specific paths. Inspect `git diff --cached` for credentials, usernames, private paths, hostnames, image registries and generated files. Redact screenshots and logs too.
5. Use a short intent line explaining why a commit is necessary, followed by relevant Lore trailers. Example:

```text
Keep cancellation visible when the transfer ends early

Constraint: Completion events may arrive before the start request resolves
Confidence: high
Scope-risk: narrow
Tested: Frontend store regression tests
Not-tested: Live SSH transfer
```

Open a pull request with the test results and any remaining risks. Keep review comments specific and respectful. Contributions are covered by the [MIT license](../LICENSE).

## Before making a release public

- [ ] Inspect tracked files, prior history, build metadata, logs and screenshots for secrets and personal data. Follow [SECURITY.md](SECURITY.md) if anything leaked.
- [ ] Verify license notices, redistribution rights for bundled assets, project metadata, version numbers and changelog.
- [ ] Build from a clean checkout. Check native CI results on Linux, macOS and Windows. Record OS and architecture for each artifact.
- [ ] Launch each advertised package and exercise host verification, transfer, remote skip, cancellation and failure recovery with disposable test data.
- [ ] Verify checksums and document signing or notarization status. Report known limitations and publish only packages explicitly approved for distribution.

A manual [CI](workflows/ci.yml) run can store verified packages as workflow artifacts. See [the release checklist](../docs/RELEASING.md) before distributing anything.
