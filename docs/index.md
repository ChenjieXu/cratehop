# CrateHop

Move Docker images from your workstation to a server that can accept SSH connections but cannot reach a registry. Start by checking an image list offline, then choose how to deliver it.

[Download v0.4.0](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0){ .md-button .md-button--primary }
[中文快速入门](zh.md){ .md-button }

!!! warning "Check your version before relying on Skip existing"
    In **v0.4.0**, skipping stops the batch if the remote inventory cannot be read or parsed. In **v0.3.0**, the same failure can allow images to be sent and overwrite matching tags. Upgrade before relying on this option.

![CrateHop showing selected local images and remote tags for an example destination](screenshots/dark.png)

## Pick a starting point

| Goal | Tool | What you need |
| --- | --- | --- |
| Clean up a list before sharing it | [Offline planner](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-planner.html) | A browser with WebAssembly support |
| Select local images and set up a destination | [Desktop](desktop.md) | A matching desktop build, Docker and an SSH account on the destination |
| Check a list in a script or reuse a saved host | [CLI](cli.md) | [Homebrew](cli.md#homebrew) or a CLI archive. Only transfers need a host. |

## Try the offline planner

1. Download the [single HTML file](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-planner.html). Open it locally and choose **English** if necessary.
2. Choose **Sample**. The planner keeps **3 unique images**, removes **1 duplicate** and reports **0 invalid rows**. Two spellings refer to the same nginx tag. The missing tag on `alpine` becomes `latest`.
3. Choose **Try invalid input**. Select an error to find its line. Restore the sample and choose **Download list** to save `images.txt`.

![The offline planner with the input list and normalized image references](screenshots/planner.png)

The planner checks syntax locally. It cannot tell whether a tag exists or whether the image will run on the destination. Use explicit version tags when preparing a real batch.

## Get the right package

Choose the operating system and CPU of the computer **running CrateHop**. The destination only needs the tools required by your [transfer mode](desktop.md#choose-a-transfer-mode).

| Workstation | Desktop | CLI |
| --- | --- | --- |
| macOS on Apple silicon | [macOS 13+](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-desktop-darwin-arm64.zip) | [ARM64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-darwin-arm64.zip) |
| macOS on Intel | — | [x64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-darwin-amd64.zip) |
| Windows | [x64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-desktop-windows-amd64.zip) | [x64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-windows-amd64.zip) · [ARM64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-windows-arm64.zip) |
| Linux | [x64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-desktop-linux-amd64.zip) | [x64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-linux-amd64.zip) · [ARM64](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-cli-linux-arm64.zip) |

Compare the downloaded file with the [release checksums](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/SHA256SUMS) before opening it. The macOS desktop app is ad hoc signed and has no Apple notarization. The Windows desktop app is unsigned. Linux desktop requires GTK 3 and WebKitGTK 4.1.

Developers can also download the [source ZIP](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-source.zip) and [release metadata](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/release.json) for the same commit.

See [what changed](CHANGELOG.md), [how transfers work](architecture.md) or [how to recover an interrupted upload](troubleshooting.md#recover-without-losing-data).

## Upgrade and roll back

Finish active transfers and close both clients. Keep the old executable and unpack the new version into a separate directory. Compare the archive digest with the matching entry in that version's `SHA256SUMS`. Use `shasum -a 256 FILE` on macOS, `sha256sum FILE` on Linux or `Get-FileHash FILE -Algorithm SHA256` in PowerShell.

The desktop and CLI share `config.yaml`. Keep a private backup before changing versions. Its directory is `~/Library/Application Support/docker-mover/` on macOS, `~/.config/docker-mover/` on Linux or `%APPDATA%\docker-mover\` on Windows. Credentials in the system keyring are separate.

In the new directory, [run the CLI sample](cli.md#try-an-offline-plan) or preview the desktop sample before using a saved host. Check the selected destination again. If startup fails, close the new client and return to the previous executable. A rollback cannot undo remote loads or restore overwritten tags. Review the v0.3.0 limitation above before sending.
