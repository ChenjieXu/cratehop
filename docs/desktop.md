# Your first desktop transfer

Start with one small local image whose tag is absent from a test destination. Choose an image built for its CPU and operating system. The destination needs a POSIX shell and a working Docker engine. CrateHop loads images into Docker. It does not start a container or copy volumes.

## Preview a list

Extract the [desktop package](index.md#get-the-right-package) and open CrateHop. In an empty queue, choose **Preview sample list**. Check the three unique images and one duplicate. Press **Esc** to leave the queue empty for your first transfer.

To use a real file, choose **Import list**. Enter one image reference per line in a UTF-8 text file. If the preview flags an invalid row, fix that line and reopen the file. New entries are selected when you confirm the import.

## Verify a destination

1. Choose **Add Host**. Enter a display name, SSH address, port and username for a machine you administer.
2. Use a private key path or password. Key paths must be absolute or begin with `~/`. The preview release has no interactive passphrase prompt for an encrypted key. Saved passwords use the system credential store.
3. If the server is already trusted through `~/.ssh/known_hosts`, leave the fingerprint field empty. Otherwise, choose **Preview key** and compare the SHA256 fingerprint with one supplied by a trusted administrator or server console before accepting it. Stop if they differ. A saved fingerprint takes precedence over the known-hosts file.
4. Save and select the host. **Test Connection** checks SSH and direct Docker access. It does not test sudo fallback or directory write access.

## Choose a transfer mode

| Situation | Choice | Check before starting |
| --- | --- | --- |
| You want to keep an archive or need a Docker sudo retry | **Archive** | A writable, existing absolute directory on the destination, sufficient temporary space at both ends and SCP for ordinary uploads |
| Your link drops during large uploads | **Archive** with **Resume interrupted uploads** | A private writable directory, compatible `stat` and either `sha256sum` or `shasum` on the destination |
| Temporary disk space is limited | **Stream** | The SSH account can run Docker directly. Interrupted streams restart from the beginning. |

Allow space for Docker layers in every mode. Archive mode can remove the transfer file after a successful load. Enabling gzip can save bandwidth at the cost of CPU time.

## Review and send one image

1. Start Docker on your workstation. Choose **Local images** and select just one row. Scanning leaves new rows unselected. A reference missing locally may trigger a registry pull on your workstation.
2. Clear any filters and check the selected count at the bottom. **Select all** spans all matching pages, and a hidden selection still transfers.
3. Refresh the **Remote** inventory. Check the destination, repository and tag. In the **0.3.1 source preview**, click the selected count to open **Review transfer**. You can choose **Deselect hidden images** to leave out anything outside the current filter.
4. Choose **Start Transfer**. In 0.3.1, hidden selections or turning off **Skip existing remote tags** trigger a review before sending. Check the proposed changes and confirm only the batch you intended. See **Tasks** for the result.

![Previewing the destination, tags and filtered selections in the 0.3.1 source build](screenshots/review-en.png)

!!! warning "A matching tag can point to different content"
    **Skip existing remote tags** compares names and tags only. In **v0.3.0**, a failed inventory can let the batch continue and replace existing tags. For a destination where this matters, use the [0.3.1 source preview](index.md). It stops on an incomplete inventory when skipping is enabled. Even a complete snapshot cannot account for a tag changed after the check.

## Check the result

Run [`docker image ls --no-trunc`](https://docs.docker.com/reference/cli/docker/image/ls/) on both machines. For your test image, compare the repository, tag and full image ID. A skipped transfer only tells you that the name and tag were present.

If a batch stops, check what loaded before trying again. **Tasks → Select unfinished images** prepares a new selection. In the **0.3.1 source preview**, changing the destination for unfinished images opens a review with the previous and current hosts. Check the account, address and port before confirming. If the task list is incomplete, CrateHop tries to refresh it and keeps your existing selection if results are still missing.

Editing a different host preserves your current selection. If you remove the selected destination, choose another one explicitly. When a second window changes the saved configuration, use **Settings → Reload** before continuing.

For partial archives and transfer logs, see [recovery](troubleshooting.md#recover-without-losing-data). For repeated transfers, use the same saved host from the [CLI](cli.md).
