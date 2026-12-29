# CrateHop

**Move Docker images from your workstation to a remote Docker host over SSH.** The destination needs no registry connection. Choose an archive you can keep, or stream directly into Docker when temporary disk space is tight.

[简体中文](README.zh-CN.md) · [Architecture](docs/architecture.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md) · [MIT](LICENSE)

![CrateHop in dark mode with example hosts and a six-image queue](docs/screenshots/dark.png)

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

This is a pre-release source tree. Use Go 1.24+, Node.js 22.12+, npm, GNU Make and a POSIX shell. Install the native prerequisites reported by Wails. See [platform notes](CONTRIBUTING.md) for Windows and Linux.

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0
wails doctor
make setup
make check build
```

Launch the native app under `build/bin`. The first build requires network access. Generated bindings and frontend assets are rebuilt from source.

## First transfer

1. Start your local Docker engine. For a first test, use an existing small image and a disposable destination with a compatible CPU architecture.
2. Add a host with its SSH port, username and password or private-key path (absolute or starting with `~/`). Passwords use the system credential store. Encrypted private-key prompts are unsupported.
3. Verify the server using your OpenSSH `~/.ssh/known_hosts` file or an independently verified SHA256 fingerprint. A configured fingerprint takes precedence. Use **Preview key** while adding or editing a host. Compare the observed fingerprint through an independent channel before confirming. The preview sends no credentials. Unknown and changed keys are rejected before authentication.
4. Choose **Local images**, type an image reference, or import a plain text file with one name and tag per line. Local discovery merges into the queue without selecting new entries. Manual entries are selected automatically. Missing local images require registry access from the source.
5. Search by name or tag and filter by destination status. Select all includes every matching page. Hidden selections also transfer unless you deselect them. Refresh the inventory from the Remote column, review the destination and start the batch. The connection test checks Docker access without sudo. Archive mode accepts an existing writable absolute directory and can remove archives after a successful load.
6. Check the Tasks view. Pause takes effect at step boundaries. Select unfinished images to prepare a retry, then confirm the destination and start again. History lasts for the current session.

**Skip existing** compares repository and tag against one inventory snapshot per batch. A reused tag can point to different content. Turn skipping off to replace it and check that the local image is current. If inventory listing fails after connection, the batch logs a warning and continues without skipping.

## Compatibility

CrateHop was developed as Docker Mover. The config directory and credential service retain the name `docker-mover` so existing profiles remain usable. Earlier versions accepted unknown SSH keys. Verify the destination before reconnecting. Avoid running both versions at once. If CrateHop cannot load `config.yaml`, changes are blocked until you repair it and choose **Settings → Reload**.

See [the test matrix and known limits](docs/architecture.md) before distributing binaries. Screenshots use synthetic data.
