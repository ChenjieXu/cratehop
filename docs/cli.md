# CrateHop CLI

Use `plan` to review an image list offline. Use `send` when a saved SSH host is ready. The CLI shares the desktop parser, host configuration, keyring and transfer engine. It builds without the frontend or Wails CLI.

Run `cratehop version` (or `./cratehop version` from an extracted archive) and expect `0.4.0`. If you are upgrading from v0.3.0, review the flag and inventory changes below before reusing scripts.

## Homebrew

On macOS or Linux (arm64 or x86-64), use the project repository as a tap. This installs the CLI only.

```sh
brew tap chenjiexu/cratehop https://github.com/ChenjieXu/cratehop.git
brew install --formula chenjiexu/cratehop/cratehop
cratehop version
cratehop plan --json alpine alpine:latest
```

Expect one image, `alpine:latest`, and one duplicate. Use `cratehop` instead of `./cratehop` throughout this guide. Supply your own manifest in place of `examples/images.txt` when working outside the source tree or extracted ZIP.

Run `brew update` followed by `brew upgrade chenjiexu/cratehop/cratehop` to upgrade. To remove the CLI, run `brew uninstall --formula chenjiexu/cratehop/cratehop`. Remove the tap with `brew untap chenjiexu/cratehop` if you no longer need it.

## Try an offline plan

Extract the [CLI package for your workstation](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0) and open a terminal in the extracted directory. The planner needs no Docker daemon, network, credentials or host configuration.

If you prefer to build from source, run `go build -o cratehop ./cmd/cratehop` from the repository root with Go 1.24 or later. The first build may download Go modules.

```sh
./cratehop version
./cratehop plan --file examples/images.txt --json
```

On Windows, run `.\cratehop.exe` or build with `-o cratehop.exe` first. The [example](https://github.com/ChenjieXu/cratehop/blob/main/examples/images.txt) produces this output.

```json
{"images":["nginx:1.27-alpine","redis:7.4","alpine:latest"],"duplicates":1,"issues":[]}
```

Choose one input source. A repeated or empty `--file` fails before any transfer. Combine multiple lists into one manifest or use standard input. Write `plan --json=false nginx` for plain text. Use `plan --json -- false` to preview an image literally named `false`. In v0.3.0, `plan --json false nginx` adds `false:latest` to the plan.

Put flags before positional images and pass exactly one reference per argument. Use `--file` or standard input for multiline lists and comments.

```sh
./cratehop plan nginx:1.27-alpine redis:7.4 alpine
printf 'alpine\nalpine:latest\n' | ./cratehop plan --file -
./cratehop plan --file examples/invalid.txt --json
```

The final command intentionally exits with code 2. Its JSON identifies `invalid_reference` on line 3 and `digest_unsupported` on line 4. A plan can include valid images alongside errors. **Check the exit code before using the result.** Sending rejects the entire list if any line is invalid or no images remain.

- Use UTF-8 with one image per line, up to 1 MiB and 10,000 entries before deduplication. Blank lines and full-line `#` comments are ignored. Inline comments are invalid.
- Include registry ports as needed, for example `registry.example.org:5000/team/api:v2`. A missing or empty tag becomes `latest`. Digest references are unsupported.
- Equivalent tags are combined in first-seen order. Issue numbers count physical lines, starting at 1.
- With `--json`, validly encoded plans include `images`, `duplicates` and `issues`. Unreadable, oversized or malformed input can fail before any JSON is written.

## Check your setup

```sh
./cratehop doctor
./cratehop hosts
./cratehop send --help
```

`doctor` gives the local Docker API three seconds to answer a read-only ping. It skips non-local endpoints, including TCP, and does not start Docker, list images or check SSH. A successful ping only confirms that the local API responds.

Create a destination in CrateHop Desktop and verify its SSH host key independently. The CLI uses the saved fingerprint or the user's SSH known-hosts file. Password authentication may require unlocking the system keyring. `hosts` prints only IDs and display names. Use an exact ID or a unique, case-sensitive display name. Ambiguous selections fail. If you restore `config.yaml` manually, keep all hosts and settings in one YAML document. CrateHop 0.4.0 blocks loading additional documents to prevent data loss on the next save.

## Send a reviewed batch

The commands below **perform real transfers**. Replace `lab` with a saved destination. Each command requires `--yes`. Omitting it exits before connecting. Use `plan` for a preview.

Boolean flags such as `--sudo` enable the option on their own. Use `--sudo=false` to disable it explicitly. CrateHop 0.4.0 rejects a separate boolean value immediately after a bare flag. In v0.3.0 the value can become an unintended image name. Avoid `--yes false`, `--sudo off` and `--gzip no`. To send an image named `false`, use `--yes -- false` or specify a tag such as `false:v2`.

```sh
./cratehop send --host lab --file examples/images.txt --gzip --resume --yes
./cratehop send --host lab --stream --skip-existing --yes alpine:3.21
```

CrateHop uses the Docker SDK environment, including `DOCKER_HOST`, for the source. It pulls missing images and reuses existing local tags. Loading an image may replace a remote tag. To check for matching remote tags first, use `--skip-existing`. This compares names and tags only. Without this flag, CrateHop sends the selected images without checking remote tags.

**If the inventory fails with `--skip-existing` enabled**, v0.3.0 can still send images and replace existing tags. CrateHop 0.4.0 stops the entire batch before sending any images. Check remote Docker access before retrying.

| Flag | Behavior |
| --- | --- |
| `--also-host ID_OR_NAME` | Add a saved destination after the primary host. Repeat for more destinations. |
| `--retry-file PATH` | Create a new local manifest before sending. Keep unconfirmed images available for review. |
| `--concurrency N` | Run 1–10 parallel transfers. Default 3. |
| `--gzip` | Compress the archive or stream. Off by default. |
| `--stream` | Pipe the export to remote Docker over SSH without staging archive files. Requires direct Docker access. |
| `--resume` | Replace the default SCP upload with a verified, resumable archive transfer. Requires a POSIX shell and `sha256sum` or `shasum`. |
| `--remote-path PATH` | Use a writable absolute remote directory for archives. Default `/tmp`. Prefer a private directory. |
| `--keep-archive` | Keep the remote archive after a successful load. The CLI normally removes it. |
| `--sudo` | Allow sudo fallback for remote Docker permission errors. Off by default. Uploads still require direct write access. |

Use `--stream` without `--resume`, `--sudo`, `--keep-archive` or a custom remote path. Resuming requires a byte-identical export, the same destination directory and the same remote account. A fresh export of the same image can differ. See [verified resume](architecture.md#verified-resume) for storage, retry and cleanup details.

## Send to two saved hosts

Check the list offline, then confirm that each saved ID refers to the intended machine. The last command sends real images.

```sh
./cratehop plan --file examples/images.txt
./cratehop hosts
./cratehop send --host lab --also-host edge --skip-existing --file examples/images.txt --yes
```

Use `--host` once. Repeating it used to silently select only the last value. Add each further destination with `--also-host`. CrateHop resolves all selectors first and rejects a missing or ambiguous match or a repeated address, port and user. It cannot detect every DNS alias or verify credentials until it connects.

Targets run in order. `--concurrency` limits images within the current target. Each target gets its own inventory check and summary. If the first check fails, expect `Stopped at target 1/2. 1 target(s) not attempted.` on standard error. A later failure or cancellation leaves earlier loads in place. Check those hosts before resending.

For a separate recovery list per machine, run one command per host with a different `--retry-file` path. A shared list cannot represent which images reached which host.

## Retry unconfirmed images

Choose a **new** path in a private directory. Never reuse the input path. The CLI refuses an existing output, `-`, an empty value or multiple `--retry-file` flags. A normalized retry list over 1 MiB requires splitting the batch. The example below sends real images to a saved destination.

```sh
./cratehop send --host lab --file examples/images.txt --retry-file remaining-01.txt --skip-existing --yes
```

Only entries confirmed as `completed` or `skipped` become `#` comments. Failed, cancelled, pending and unacknowledged entries remain active. Keep this file private. Comments also contain image names.

1. After the command exits, inspect the file locally. Run `./cratehop plan --file remaining-01.txt` for an offline review. If every line is commented out, the plan is empty and exits with code 2. There is nothing to resend.
2. Verify the host, tags and full image IDs on the destination. A lost reply can leave a loaded image on the list. If the file could not be updated, compare against the original batch as well. Remove or comment out anything that no longer needs sending.
3. Only after confirming the remaining entries, pass the reviewed file to `--file` and choose a fresh output path.

```sh
./cratehop send --host lab --file remaining-01.txt --retry-file remaining-02.txt --skip-existing --yes
```

The retry file tracks images. Use `--resume` separately for interrupted archive bytes. Neither guarantees a load will happen exactly once.

## Automation and cancellation

Stage changes go to standard error. The final transfer counts go to standard output. Press Ctrl+C during transfer to request cancellation. The CLI allows five seconds for shutdown. Completed loads remain in place, and interrupted transfers may leave remote archives or partial files.

| Binary exit code | Meaning |
| --- | --- |
| 0 | Success, including batches where all images were skipped |
| 1 | File, configuration, Docker, SSH or transfer failure |
| 2 | Invalid command, missing confirmation, invalid or empty manifest, or unresolved host |
| 130 | Transfer interrupted or cancelled |

Use the compiled executable in scripts. `go run` can report a different process exit code when the child fails.
