# Changelog

## [CrateHop 0.4.0](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0)

- Send to explicit [additional hosts](cli.md#send-to-two-saved-hosts) in order with `--also-host`. A repeated `--host` now fails before sending. The first failure or cancellation stops the sequence.
- Copy failed and cancelled image names from [Tasks](desktop.md#check-the-result) without changing the current queue, filters or destination.
- Release temporary storage after a forced exit on filesystems that can unlink an open resume archive.
- Record unconfirmed transfers with [`send --retry-file`](cli.md#retry-unconfirmed-images). A new private manifest keeps failed, cancelled and unacknowledged entries active. Check the destination before resending.
- Reduce local disk reads after an interrupted archive upload with bounded, in-memory hash checkpoints. The destination still verifies the entire archive.
- **Upgrading from v0.3.0** · That version could continue on an inventory failure even when skipping was enabled. CrateHop 0.4.0 stops before sending in this situation. Skipping still compares names and tags only.
- Reject empty or repeated `--file` options and ambiguous `plan --json false` input. Use `--json=false` to disable JSON or `--` before a literal image name.
- Check the architecture of each packaged program and both bundled manifests with the extracted native CLI. Assemble and verify the cross-platform downloads from one commit during manual CI runs.
- Keep unsaved planner text after failed file imports. Disable copy and download until the active list is checked again.
- Show specific SCP and resumable upload checks without printing remote output in CLI errors.
- Keep the destination stable when another host is edited. Require a new choice if a saved destination disappears, and show both endpoints when retrying unfinished images on a different host.
- Protect host and credential updates across CrateHop windows. Reject stale configuration snapshots as well as blank or duplicate host IDs.
- Recheck an already uploaded archive after a lost SSH acknowledgement. A matching private file can be loaded without retransmission.
- Exercise preview, cancel, import, search and selection in native desktop windows on the CI runners.
- Review the destination and selected images before sending. Hidden selections and possible tag replacement trigger an automatic review. Remove filtered-out images in one click.
- Stop the batch if **Skip existing** cannot read a complete remote tag list. The preview and transfer use the same rules for registry ports and Docker Hub aliases.
- Avoid repeating a Docker load after a missing layer error. Keep pause, resume and stop responsive when a log listener reads transfer status.
- Retain confirmed task outcomes and the correct destination in history when the final status request fails. Reduce work when logging long transfers.
- Reject ambiguous command-line confirmation and multi-document host configurations before they can cause unwanted transfers or lost settings.

## [CrateHop 0.3.0 preview](https://github.com/ChenjieXu/cratehop/releases/tag/v0.3.0)

- Plan an image list offline with the desktop sample, the CLI or a single-file browser tool. All three use the same parser, default tags, duplicate detection and physical line numbers.
- Review before import, reject an entire invalid batch and copy selected references for reuse.
- Diagnose a local Docker endpoint with `doctor` or use `send` with a verified saved host and explicit confirmation.
- Prepare native candidates with generated notices, version checks, bundled examples, release metadata and SHA-256 checksums.

## CrateHop 0.2.0 preview

- Resume interrupted archive uploads after checking the remote prefix and verify the complete file before loading. This is opt-in and requires remote checksum tools.
- Catch truncated Docker exports and daemon errors. Recognize tagged images on registries with ports and a local Docker Desktop socket on macOS.
- Preview SSH host keys before saving. Limit diagnostic output, avoid unnecessary sudo password prompts and protect unreadable configuration from accidental replacement.
- Search and filter large queues, select across pages and refresh remote tags explicitly. Follow transfer stages, throughput and the outcome of each batch in English or Chinese.
- Add a local Docker round-trip test with an isolated random image and an optional Linux CI check.

## CrateHop 0.1.0 preview

- Added streaming from Docker export to remote Docker load over SSH, with optional gzip and backpressure.
- Retained archive transfers, isolated temporary files and checked SCP completion responses.
- Enforced SSH host verification and removed unrestricted command and file-export methods from the desktop bridge.
- Added a bilingual queue, light and dark themes, task controls and selection of failed or cancelled images for retry.
- Added cross-platform build checks, loopback tests and contribution guidelines.

Existing Docker Mover profiles retain their storage locations. Unknown SSH keys now require independent verification. Stream mode requires Docker access without sudo.
