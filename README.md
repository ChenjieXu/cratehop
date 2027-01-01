# <img src="frontend/src/assets/mark.svg" width="36" alt=""> CrateHop

**Move Docker images over SSH to a server that cannot reach a registry.** Select images on your workstation, review the destination and load them on a Linux server, NAS or edge device. Stream straight into Docker or resume interrupted archive uploads.

[简体中文](README.zh-CN.md) · [Documentation](https://cratehop.xiaolaohu.space/) · [Download v0.4.0](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0) · [CLI](docs/cli.md) · [Troubleshooting](docs/troubleshooting.md) · [Architecture](docs/architecture.md) · [Contributing](.github/CONTRIBUTING.md) · [Security](.github/SECURITY.md) · [MIT](LICENSE)

> **Upgrading from v0.3.0?** That version can send images after a failed inventory check even with skipping enabled. In v0.4.0, **Skip existing** stops the batch if the remote tag list is unavailable or invalid. [Review the changes](docs/CHANGELOG.md) before using saved hosts.

![CrateHop with four selected images and the destination inventory, using example data](docs/screenshots/dark.png)

[Choose a package for your OS and CPU](https://cratehop.xiaolaohu.space/#get-the-right-package) · [Verify, upgrade or roll back](docs/index.md#upgrade-and-roll-back)

## Install the CLI with Homebrew

On macOS or Linux (arm64 or x86-64), install the CLI from this repository and try an offline plan. The last command should report one image and one duplicate.

```sh
brew tap chenjiexu/cratehop https://github.com/ChenjieXu/cratehop.git
brew install --formula chenjiexu/cratehop/cratehop
cratehop version
cratehop plan --json alpine alpine:latest
```

Use `cratehop` in place of `./cratehop` below. The [CLI guide](docs/cli.md#homebrew) covers updates and removal. For the desktop app, use the downloads above.

## Try it without a Docker daemon

**[Download the offline planner](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-planner.html)** · [What changed](docs/CHANGELOG.md) · [Build and verify packages](docs/RELEASING.md)

| Start with | What to try |
| --- | --- |
| Desktop | Choose **Preview sample list** in an empty queue. Review the changes, then confirm or press Esc. |
| CLI | Build with Go 1.24+ and run the example below. No GUI toolchain required. |
| [Browser planner](docs/screenshots/planner.png) | Run `make planner` with Go and Python 3.10+. Open `build/bin/CrateHop-planner.html` locally. Paste a list or open a UTF-8 file, then download the cleaned list. |

```sh
go build -o cratehop ./cmd/cratehop
./cratehop plan --file examples/images.txt --json
```

```json
{"images":["nginx:1.27-alpine","redis:7.4","alpine:latest"],"duplicates":1,"issues":[]}
```

The first build may download dependencies. The [sample](examples/images.txt) has two names for the same nginx tag. The parser keeps the first and supplies `latest` for alpine. Repeat the command with [invalid.txt](examples/invalid.txt) to see errors on lines 3 and 4 and exit code 2. No image is pulled or transferred by `plan`.

Use one reference per line, up to 1 MiB and 10,000 entries. Blank lines and full-line `#` comments are ignored. Supply tags instead of digest references. All three interfaces use the same Go parser. The browser tool runs its WebAssembly build locally and makes no network requests.

## Choose a transfer mode

| | Archive (default) | Stream |
| --- | --- | --- |
| Path | Docker export → temporary file → SCP or verified upload → docker load | Docker export → SSH stdin → docker load |
| Extra archive space | Local and remote | No intermediate archive |
| gzip | Optional | Optional |
| Remote requirements | POSIX shell, Docker and SCP or [resume tools](docs/architecture.md#verified-resume) | POSIX shell and direct Docker access |
| sudo | Optional retry on permission errors | Unsupported |
| Progress | Stages, upload percentage and speed | Sent bytes, speed and processed images |

**Unstable connection?** Turn on **Resume interrupted uploads** in Archive mode. CrateHop hashes the export while saving, verifies any remote prefix before appending and checks the complete SHA-256 before loading. It can reconnect twice. A later batch can reuse a partial file only if the exported bytes match exactly. This requires a writable directory, compatible `stat` and either `sha256sum` or `shasum` on the destination. See [recovery and disk use](docs/architecture.md#verified-resume).

Both modes need room for Docker layers. Stopping a transfer can leave an archive or an active load on the destination. Streams restart from the beginning.

## Build a development copy

Use Go 1.24+, Node.js 22.12+, npm, GNU Make and a POSIX shell. Install the native prerequisites reported by Wails. See [platform notes](.github/CONTRIBUTING.md) for Windows and Linux.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0
wails doctor
make setup
make check build
```

Launch the native app under `build/bin`. The first build requires network access. Generated bindings and frontend assets are rebuilt from source.

**Source layout.** The desktop starts in `main.go` and `app.go`, with the Vue interface in `frontend/src/`. The CLI and browser planner start in `cmd/`. Shared Go packages live in `internal/`. See [architecture](docs/architecture.md) for package responsibilities.

## First transfer

1. Start your local Docker engine. For a first test, use an existing small image and a disposable destination with a compatible CPU architecture.
2. Add a host with its SSH port, username and password or private-key path (absolute or starting with `~/`). Passwords use the system credential store. Encrypted private-key prompts are unsupported.
3. Verify the server using your OpenSSH `~/.ssh/known_hosts` file or an independently verified SHA256 fingerprint. A configured fingerprint takes precedence. Use **Preview key** while adding or editing a host. Compare the observed fingerprint through an independent channel before confirming. The preview sends no credentials. Unknown and changed keys are rejected before authentication.
4. Choose **Local images**, type an image reference, or import a plain text file with one name and tag per line. Local discovery merges into the queue without selecting new entries. Manual entries and new items in a confirmed import are selected automatically. A single invalid line blocks the import. Missing local images require registry access from the source.
5. Search by name or tag and filter by destination status. Select all includes every matching page. Refresh the inventory from the Remote column. Click the selected count to [review the batch](docs/screenshots/review-en.png). The preview opens automatically if the filter hides selected images or **Skip existing** is off. You can remove all hidden selections before confirming. The connection test checks Docker access without sudo. Archive mode accepts an existing writable absolute directory and can remove archives after a successful load.
6. Check the Tasks view. Pause takes effect at step boundaries. Select unfinished images to prepare a retry, then confirm the destination and start again. History lasts for the current session.

**Skip existing** compares repository and tag against one inventory snapshot per batch. A reused tag can point to different content. Turn skipping off to replace it and check that the local image is current. Changes made on the server after the check are outside this snapshot.

## Reuse a saved host from the terminal

Run `./cratehop doctor` for a local Docker ping and `./cratehop hosts` to find a saved destination. Review `./cratehop send --help` before sending. The [CLI guide](docs/cli.md) covers confirmation, exit codes and cancellation. Loading may replace remote tags. In the CLI, skipping existing tags requires `--skip-existing`.

For long batches, add `--retry-file remaining-01.txt` to `send` with a **new, private path**. Only completed or skipped entries become comments. Inspect the rest offline with `./cratehop plan --file remaining-01.txt`, then check the remote tags before [retrying](docs/cli.md#retry-unconfirmed-images). A lost acknowledgement can leave an already loaded image on the list.

Use [`--also-host`](docs/cli.md#send-to-two-saved-hosts) to send to additional saved hosts in order. The CLI checks the entire list before connecting and stops after the first error or cancellation. For separate recovery lists, run each host individually. Desktop users can [copy unfinished names](docs/desktop.md#check-the-result) without changing the queue.

## Compatibility

CrateHop was developed as Docker Mover. The config directory and credential service retain the name `docker-mover` so existing profiles remain usable. Earlier versions accepted unknown SSH keys. Verify the destination before reconnecting. Avoid running both versions at once. If CrateHop cannot load `config.yaml`, changes are blocked until you repair it and choose **Settings → Reload**.

See [the test matrix and known limits](docs/architecture.md) before distributing binaries. Screenshots use synthetic data.
