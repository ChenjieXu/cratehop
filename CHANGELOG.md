# Changelog

## Unreleased · CrateHop 0.2.0 preview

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
