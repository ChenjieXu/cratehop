# Changelog

## Unreleased · CrateHop 0.1.0 preview

- Added streaming from Docker export to remote Docker load over SSH, with optional gzip and backpressure.
- Retained archive transfers, isolated temporary files and checked SCP completion responses.
- Enforced SSH host verification and removed unrestricted command and file-export methods from the desktop bridge.
- Added a bilingual queue, light and dark themes, task controls and selection of failed or cancelled images for retry.
- Added cross-platform build checks, loopback tests and contribution guidelines.

Existing Docker Mover profiles retain their storage locations. Unknown SSH keys now require independent verification. Stream mode requires Docker access without sudo.
