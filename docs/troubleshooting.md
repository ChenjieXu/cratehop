# Troubleshooting · 故障排查

[English](#english) · [简体中文](#简体中文) · [Architecture](architecture.md)

## English

**Check your version.** These steps describe v0.4.0. If you roll back to v0.3.0, an inventory failure may still allow transfers with skipping enabled.

### Narrow down the failure

From the source tree, with `cratehop` on your PATH, run these checks separately. None sends images.

```sh
cratehop version
cratehop plan --json --file examples/images.txt
cratehop doctor
```

The [offline example](https://github.com/ChenjieXu/cratehop/blob/main/examples/images.txt) yields **3 images, 1 duplicate, 0 issues**. The [invalid example](https://github.com/ChenjieXu/cratehop/blob/main/examples/invalid.txt) intentionally fails on lines 3 and 4 with exit code 2. Planning checks syntax only.

| Symptom | What to check |
| --- | --- |
| `Docker: unavailable` | Start the engine. Run `docker version` as the same user and check for a Server section. Compare the active Docker context with `DOCKER_HOST` and check socket permissions. `doctor` pings the local engine for up to 3 seconds. It skips non-local endpoints. |
| Manifest rejected | Use UTF-8, one reference per line, up to 1 MiB and 10,000 entries. Put comments on separate lines beginning with `#`. Use lowercase repository paths. Fix every reported line before `send`. Put flags before image names and choose either names or `--file`. |
| Wrong image or unexpected skip | In `registry.example.org:5000/team/app:v2`, 5000 is the registry port and `v2` is the tag. Set the destination SSH port separately. Both `alpine` and `alpine:` become `alpine:latest`. Digest references such as `app@sha256:…` are unsupported. Tag the intended image locally and check its ID. Skipping compares names and tags only. Disable it to replace a reused tag. |
| SSH fails | Use `cratehop hosts` to select a unique saved ID. Check the SSH account, port and key path. Encrypted private-key prompts are unsupported. For an unknown or changed server key, stop and verify **Preview key** with the administrator through a separate channel. An explicit fingerprint takes precedence over `~/.ssh/known_hosts`. |
| `remote inventory unavailable` | No images were sent. Use the same account to run `docker images` on the destination. Check permissions, shell startup output and the 4 MiB output limit, then refresh and retry. Turning off skip can replace existing tags. |
| SSH works but Docker fails | Check `docker info` on the destination as the same user and confirm Docker is on the noninteractive PATH. Desktop **Test Connection** checks direct access. Only archive mode allows sudo fallback. The account still needs direct write access to the archive directory. |
| Upload fails after SSH login | For ordinary archive transfers, check `command -v scp` in a noninteractive SSH session and confirm the account can write to the selected directory. For `--resume`, check `command -v sha256sum` or `command -v shasum` and wait for any active upload. A stream needs direct Docker access. |

### Recover without losing data

- **Cannot create or update `--retry-file`.** Use a new path in a writable private directory. A creation failure stops the batch before sending. An update error may leave acknowledged images active in the manifest. Compare the original list with the destination before [retrying](cli.md#retry-unconfirmed-images). Keep both lists private.
- **Interrupted upload.** Check destination disk space and whether Docker already loaded the image before retrying. Streams and ordinary SCP uploads start over. For verified resume, retry with the same account, directory and gzip setting. Reuse requires byte-identical exports. Inspect the exact `.cratehop-<digest>/data.part`, `lock`, `cratehop-*.tar` or `cratehop-*.tar.gz` involved. Never remove a lock while a writer might be active. See [verified resume](architecture.md#verified-resume).
- **Another window is saving.** Wait for it to finish, then retry. If the configuration changed, use **Settings → Reload** and verify the destination. The local `.config.lock` file can stay after closing the app. The operating system releases the lock on exit. For an invalid host ID, restore a backup containing a distinct nonempty ID for each host. A replacement ID will not find a password stored under the original one.
- **Changes disabled.** Back up `config.yaml` from the [configuration directory](architecture.md#local-storage). Check read permissions, ensure the file contains one YAML document and verify field types or restore a known-good copy. Choose **Settings → Reload**, then verify the host list before editing. Keep the original host IDs so saved credentials still match.

### Report a reproducible bug

Use the [bug template](https://github.com/ChenjieXu/cratehop/blob/main/.github/ISSUE_TEMPLATE/bug_report.md). Include the version, OS/CPU, Docker versions, mode and options, last stage, exit code, expected and actual results. Reduce the input to one synthetic example and include only a redacted error excerpt. Keep real hosts, registry names, configuration, keys, archives and full logs private. Follow [SECURITY.md](https://github.com/ChenjieXu/cratehop/blob/main/.github/SECURITY.md) for vulnerabilities.

<a id="简体中文"></a>

## 简体中文

**先确认版本。** 以下说明适用于 v0.4.0。若回退到 v0.3.0，启用跳过后清单读取失败仍有可能继续传输。

### 定位失败阶段

在源码根目录分别运行以下命令，确保终端能找到 `cratehop`。这些检查都不会发送镜像。

```sh
cratehop version
cratehop plan --json --file examples/images.txt
cratehop doctor
```

[离线样例](https://github.com/ChenjieXu/cratehop/blob/main/examples/images.txt)应得到 **3 个镜像、1 个重复项、0 个错误**。[错误样例](https://github.com/ChenjieXu/cratehop/blob/main/examples/invalid.txt)故意在第 3、4 行留错，退出码为 2。`plan` 只校验清单格式，镜像是否存在仍需另行确认。

| 现象 | 排查方法 |
| --- | --- |
| `Docker: unavailable` | 启动引擎，用运行 CrateHop 的账号执行 `docker version`，查看是否有 Server 部分。核对 Docker 当前上下文、`DOCKER_HOST` 和套接字权限。`doctor` 最多用 3 秒探测本地引擎，遇到非本地端点会跳过。 |
| 清单被拒绝 | 使用 UTF-8，每行一个镜像，文件不超过 1 MiB，最多 10,000 条。注释以 `#` 开头并独占一行。仓库路径用小写。修正所有报错行后再发送。命令行参数应放在镜像名前，镜像名与 `--file` 二选一。 |
| 镜像不对或被跳过 | `registry.example.org:5000/team/app:v2` 中，5000 是镜像仓库端口，`v2` 是标签。目标主机的 SSH 端口单独填写。`alpine` 和 `alpine:` 都会补为 `alpine:latest`。暂不支持 `app@sha256:…` 形式的摘要引用，请先在本地为目标镜像打标签并核对 ID。跳过已有镜像只比较名称与标签，替换同名标签时请关闭此选项。 |
| SSH 连接失败 | 用 `cratehop hosts` 找到唯一的主机 ID，核对账号、端口和私钥路径。暂不支持交互输入私钥口令。主机密钥未知或变化时先停止连接，使用“预览指纹”，通过独立渠道向管理员核验。手动配置的指纹优先于 `~/.ssh/known_hosts`。 |
| `remote inventory unavailable` | 本批未发送。用相同账号在目标机执行 `docker images`，检查权限、终端启动时的额外输出，以及清单是否超出 4 MiB。修复后刷新并重试。关闭「跳过已有」可能替换同名标签。 |
| SSH 正常但 Docker 不可用 | 用同一账号在目标机执行 `docker info`，确认非交互式终端的 PATH 可以找到 Docker。桌面端“测试连接”检查直接访问权限。仅归档模式可尝试 sudo，归档目录仍需当前账号直接可写。 |
| SSH 登录后上传失败 | 普通归档上传需要在非交互式 SSH 会话里执行 `command -v scp`，并确认目标目录可写。使用 `--resume` 时检查 `command -v sha256sum` 或 `command -v shasum`，同一归档仍在上传时请等待。流式传输需要当前账号能直接访问 Docker。 |

### 中断与配置恢复

- **无法创建或更新 `--retry-file`。** 在可写的私有目录指定新的文件名。创建失败时不会发送。更新失败时，已完成的条目可能仍未被注释，请先核对原始清单和远端镜像，再决定是否[补发](cli.md#retry-unconfirmed-images)。不要在公开问题中附上清单。
- **上传中断。** 重试前检查目标机剩余空间和镜像是否已加载。流式传输与普通 SCP 需要从头开始。启用校验续传后，重试时保持账号、目录与 gzip 设置一致，重新导出的字节完全相同才能复用残片。只检查本次任务对应的 `.cratehop-<digest>/data.part`、`lock`、`cratehop-*.tar` 或 `cratehop-*.tar.gz`。有进程可能仍在写入时不要移除锁。参见[续传机制](architecture.md#verified-resume)。
- **另一个窗口正在保存。** 等待保存完成后重试。如果配置已变化，点「设置 → 重新加载」，再次核对目标。应用退出后，系统会释放锁，无需删除本机的 `.config.lock` 文件。如果提示主机 ID 缺失或重复，请从备份恢复每台主机各自的原始 ID，随意更改会使已保存的密码失去关联。
- **配置无法保存。** 先备份[配置目录](architecture.md#local-storage)中的 `config.yaml`，检查读取权限和字段类型，确保文件只包含一份 YAML 文档，必要时恢复可用副本。选择“设置 → 重新加载”，核实主机列表后再编辑。保留原主机 ID，确保它与系统凭据库的记录一致。

### 提交可复现的问题

使用[问题模板](https://github.com/ChenjieXu/cratehop/blob/main/.github/ISSUE_TEMPLATE/bug_report.md)，注明版本、系统与 CPU 架构、两端 Docker 版本、传输模式和选项、最后阶段、退出码、预期及实际结果。尽量用一条虚构镜像引用复现，只附脱敏错误片段。请勿公开真实主机、私有仓库名、配置、密钥、归档或完整日志。安全问题请按 [SECURITY.md](https://github.com/ChenjieXu/cratehop/blob/main/.github/SECURITY.md) 私下报告。
