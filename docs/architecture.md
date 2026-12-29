# Transfer architecture

The desktop shell is Wails v2. Vue and Pinia keep view state and consume progress events. Go owns connections, credentials, Docker operations and the authoritative task snapshot.

| Boundary | Responsibility |
| --- | --- |
| app.go | Explicit desktop methods, validation and bounded shutdown |
| service | Host snapshots, keyring access and options |
| transfer | Batch scheduling, progress, pause, cancellation and mode selection |
| docker | Docker API filtering, streamed pull errors and export |
| ssh | Server identity, SSH sessions and SCP acknowledgements |
| frontend/src/stores | Task ID indexing, stale response rejection and session history |

One manager accepts a single batch at a time. Workers share an immutable remote inventory. The desktop limits concurrency to ten. Individual progress events change only one contribution to the batch average. Completion performs a full reconciliation. A failed task contributes zero. A skipped image contributes 100 percent.

Archive jobs use private temporary directories and unique names. A successful upload is acknowledged before the local file is removed. Remote removal is opt-in and follows a successful load. Stream jobs connect an optional gzip writer to an unbuffered Go pipe. The SSH reader sets the pace of export. A remote failure closes the pipe and cancels the Docker request. The final archive length is unknown in advance, so the displayed percentage measures stages.

## Verification

Run `make setup check race build` on a toolchain supporting Go's race detector. Run `go test -run TestStreamOverLoopback -race ./transfer` for the cross-package path. Run `go test -run '^$' -bench BenchmarkBatchProgress -benchmem ./transfer` to compare aggregate updates with full scans. This benchmark excludes network, disk, locks and rendering.

The loopback test exercises the Docker SDK, gzip, pipe, SSH host-key verification, command negotiation and byte-for-byte recovery. The Docker HTTP endpoint and the receiver implementing docker load are fixtures. The tests do not establish compatibility with a specific real daemon, registry, keychain, SSH server or OS. The CI matrix builds desktop targets without releasing them.

Before release, use two disposable Docker engines. Test a tag absent at the destination in both modes with gzip on and off. Compare image IDs after loading, confirm a repeated batch skips, then interrupt an upload. Check archive retention, wrong-key rejection and retry behavior. Test the packaged application on each advertised OS.

## Local storage

The legacy directory name is intentional. Configuration lives under Library/Application Support/docker-mover on macOS, APPDATA/docker-mover on Windows and ~/.config/docker-mover on Linux. Hosts reference credentials by ID in the system keyring. Do not publish configuration or logs. A manual remote_docker_path in the transfer section is a literal executable path, without shell options. Stream mode requires that path or docker on PATH.
