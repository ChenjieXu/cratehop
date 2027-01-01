# Transfer architecture

All three entry points use the same offline parser in `internal/parser`. It normalizes registry references, keeps the first occurrence of each tag and reports physical line numbers without echoing rejected input. A plan can contain issues. Import and send require a valid list. Empty lines and full-line comments do not count toward the 10,000-entry limit. Each file is limited to 1 MiB.

The desktop shell is Wails v2. Vue and Pinia keep view state and consume progress events. Go owns connections, credentials, Docker operations and the authoritative task snapshot.

| Boundary | Responsibility |
| --- | --- |
| app.go | Desktop methods, Wails event adapter and bounded shutdown |
| cmd/cratehop | Offline plans, local Docker checks, saved hosts and explicitly confirmed sends |
| cmd/planner | WebAssembly entry point with no Docker, SSH or credential access |
| internal/parser | Image references, deduplication and manifest diagnostics |
| internal/service | Batch validation before credential resolution, host snapshots and options |
| internal/config | Configuration files and system keyring access |
| internal/models | Host, image, manifest and task data |
| internal/events | Progress events and desktop event delivery |
| internal/logger | Log collection and output |
| internal/transfer | Batch scheduling, progress, pause, cancellation and mode selection |
| internal/docker | Docker API filtering, streamed pull errors and export |
| internal/ssh | Server identity, SSH sessions and SCP acknowledgements |
| frontend/src/stores | Task ID indexing, stale response rejection and session history |

One manager accepts a single batch at a time. Workers share an immutable remote inventory. The desktop and CLI share a limit of ten workers. Individual progress events change only one contribution to the batch average. Completion performs a full reconciliation. A failed task contributes zero. A skipped image contributes 100 percent.

Archive jobs use private temporary directories and unique names. A successful upload is acknowledged before the local file is removed. Remote cleanup runs only after successful loading. Review the desktop cleanup toggle or use `--keep-archive` in the CLI to retain the file. Stream jobs connect an optional gzip writer to an unbuffered Go pipe. The SSH reader sets the pace of export. A remote failure closes the pipe and cancels the Docker request. The final archive length is unknown in advance, so the displayed percentage measures stages.

## Verified resume

Archive mode defaults to SCP. Opting into resume replaces SCP with SSH commands that receive the archive on stdin. The Docker SDK export is parsed as a tar stream to catch truncated members, missing trailers and trailing daemon errors. This validates framing only. In streaming mode the receiver may have consumed bytes before an export failure becomes detectable.

1. Compute SHA-256 while writing the local archive. Compression, if enabled, occurs before hashing. The local copy survives reconnects within the current job and is removed when it ends.
2. On the remote host, use `.cratehop-<digest>/data.part` under the selected directory. Check ownership and mode (0700 for the directory and 0600 for the file), reject symlinks and multiply linked files, and use a directory lock per command. Choose a trusted writable parent, preferably a private directory.
3. Compare a remote partial digest with the same prefix read locally. Append the suffix only if they match and the length is unchanged. A mismatched prefix restarts the upload. Verify final size and digest before moving the file to the per-job name. A checksum failure prevents loading.
4. Back off for one and two seconds after a transport interruption or a busy lock. If the final rename succeeded but its reply was lost, recheck the current job’s archive ownership, permissions, link count, size and digest before reusing it. A failed load is never automatically retried by this reconnect loop. A new batch needs the same account, directory and byte-identical export to reuse data. A new export of the same tag may have different bytes.

The sender opens a private file once for a resumable export. On systems that allow an open file to be unlinked, it removes the directory entry before writing data. Reconnects reuse the open handle. Closing the handle releases the space even after an abrupt process exit. If unlinking an open file is unavailable, normal cleanup still runs on completion or cancellation. A forced exit in that case can leave an archive in the temporary directory.

To reduce local rereads, the exporter keeps a SHA-256 checkpoint every 64 MiB in memory for the current job. At 2,048 checkpoints it keeps every second one and doubles the spacing. After reconnecting, the sender restores the latest applicable state and reads only the remaining bytes of the local prefix. If the hash implementation lacks snapshot support or restoring a checkpoint fails, it rereads the prefix from the start. Remote prefix comparison and final verification of the complete archive still apply.

Requirements include a POSIX shell, standard file utilities, GNU/Linux or Darwin-compatible `stat`, and `sha256sum` or `shasum -a 256`. The owner must be able to write directly. The sudo option applies to Docker commands only. A crash can leave an empty `lock` directory or a partial archive. Inspect the exact digest directory, check for active writers and preserve needed data before manually removing any stale files. Normal cleanup after loading applies only to a successfully loaded per-job archive.

## Verification

Run `make setup check race build` on a toolchain supporting Go's race detector. Run `go test -run TestStreamOverLoopback -race ./internal/transfer` for the cross-package path. Run `go test -run '^$' -bench BenchmarkBatchProgress -benchmem ./internal/transfer` to compare aggregate updates with full scans. This benchmark excludes network, disk, locks and rendering.

The loopback test exercises the Docker SDK, gzip, pipe, SSH host-key verification, command negotiation and byte-for-byte recovery. The Docker HTTP endpoint and the receiver implementing docker load are fixtures. The tests do not establish compatibility with a specific real daemon, registry, keychain, SSH server or OS. The CI matrix builds desktop targets without releasing them.

For a real-engine check, start a disposable local Docker daemon and opt in explicitly. On Linux with a standard socket run `DOCKER_HOST=unix:///var/run/docker.sock make live`. For Docker Desktop on macOS use `DOCKER_HOST="unix://$HOME/.docker/run/docker.sock" make live`. The test generates a random 4 MiB layer and tag, streams gzip over authenticated loopback SSH into the CLI, then executes the verified upload scripts locally. It interrupts the raw archive once and the gzip archive twice. Each run checks that total bytes uploaded equal the archive length. It removes the test tag before the archive load and compares the image ID and filesystem layer digests. Cleanup is limited to that generated tag. No container or registry is needed. The test uses one daemon. A manual Linux CI dispatch can opt in using `live_docker`.

Before release, use two disposable Docker engines. Test a tag absent at the destination in both modes with gzip on and off. Compare image IDs after loading, confirm a repeated batch skips, then interrupt an upload. Check archive retention, wrong-key rejection and retry behavior. Test the packaged application on each advertised OS.

## Local storage

Each saved host needs a unique nonempty ID. The service checks the on-disk revision before resolving credentials or saving changes. On macOS, Linux and Windows, a separate `.config.lock` file coordinates password reads and profile writes across current CrateHop processes. Readers share a lock. A writer acquires exclusive access through the file replacement and any credential rollback. A conflicting operation returns immediately. External editors and older builds do not use this lock. An unexpected exit between keyring and file updates may still require re-entering a credential after verifying the destination.

The legacy directory name is intentional. Configuration lives under Library/Application Support/docker-mover on macOS, APPDATA/docker-mover on Windows and ~/.config/docker-mover on Linux. Hosts reference credentials by ID in the system keyring. Do not publish configuration or logs. A manual remote_docker_path in the transfer section is a literal executable path, without shell options. Stream mode requires that path or docker on PATH.

The remote inventory shown in the queue is a preview. It refreshes when the destination, sudo choice or latest batch changes, when a queue first has images, or on manual refresh. Editing individual rows reuses that snapshot. Starting a batch with skip enabled always requests a fresh inventory. Both paths use the same parser. Empty lists and dangling tags are valid. A failed command, truncated list or unparseable row fails the whole check before any image pull, export or upload. The completion event carries one inventory error for the batch. Each row stays available for retry with its pull step untouched. A snapshot cannot protect against a concurrent change to a remote tag. Unknown and stale responses are discarded. Failed configuration loads block writes to hosts, settings and credentials until a successful reload.
