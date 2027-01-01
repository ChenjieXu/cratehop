# CrateHop 中文快速入门

目标服务器连不上镜像仓库时，可以用 CrateHop 把工作站已有的 Docker 镜像通过 SSH 导入服务器。导入完成后，镜像会出现在目标机的 Docker 中。运行容器和迁移数据卷需要另行处理。

[下载 v0.4.0](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0){ .md-button .md-button--primary }
[下载离线清单检查器](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-planner.html){ .md-button }

!!! warning "先确认版本，再决定是否传输"
    v0.4.0 开启「跳过远端已有标签」后，如果无法读取或解析远端清单，会在发送前停止整批任务。旧版 v0.3.0 遇到同类错误仍可能发送并覆盖标签。依赖此选项时请先升级。

## 先离线试一遍

用支持 WebAssembly 的浏览器打开下载的 HTML，点「载入示例」。检查器在本机整理清单，无需启动 Docker 或连接服务器。

- 示例中两条 nginx 引用指向同一标签，`alpine` 自动补为 `alpine:latest`。结果应为 **3 个有效镜像、1 个重复项、0 个错误行**。
- 点「试试错误示例」，选择报错的行定位问题。重新载入正常示例，点「下载清单」保存 `images.txt`。
- 实际清单用 UTF-8 文本，每行一个镜像。建议明确填写标签。清单检查只验证格式，镜像是否存在还要在工作站确认。

## 选择安装包

按**运行 CrateHop 的工作站**选择[桌面或命令行压缩包](index.md#get-the-right-package)，对照[同版校验文件](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/SHA256SUMS)核对下载内容。

桌面版支持 Apple 芯片的 macOS 13 及以上、Windows x64 和 Linux x64。macOS 包采用临时签名，未经 Apple 公证。Windows 包未签名。Linux 需要 GTK 3 和 WebKitGTK 4.1。命令行版另提供 Intel Mac、Windows ARM64 和 Linux ARM64 压缩包。

### Homebrew

macOS 和 Linux 的 arm64、x86-64 工作站可以通过 Homebrew 安装命令行版。

```sh
brew tap chenjiexu/cratehop https://github.com/ChenjieXu/cratehop.git
brew install --formula chenjiexu/cratehop/cratehop
cratehop version
cratehop plan --json alpine alpine:latest
```

离线检查应得到一个 `alpine:latest` 和一条重复记录。下文请用 `cratehop` 替换 `./cratehop`，用自己的清单路径替换源码或压缩包内的 `examples/images.txt`。

升级时依次运行 `brew update` 和 `brew upgrade chenjiexu/cratehop/cratehop`。卸载用 `brew uninstall --formula chenjiexu/cratehop/cratehop`，不再使用时可运行 `brew untap chenjiexu/cratehop` 移除仓库。

## 用一个镜像验证传输

1. **添加主机。** 选择一台有权管理的测试机，确认它能运行 Docker 和 POSIX shell。填写 SSH 地址、端口、用户和认证方式。已有可信的 `~/.ssh/known_hosts` 记录时可留空指纹。也可点「预览指纹」，通过服务器控制台或管理员独立核对后再确认。指纹不符时请停止。
2. **测试连接。** 保存并选中目标主机，点「测试连接」。这里检查的是当前账号直接访问 Docker 的能力。归档目录的写入权限需要单独确认。
3. **只选一个镜像。** 启动本机 Docker，点「本地镜像」，选择一项适合目标机架构且远端尚无同名标签的小镜像。用「导入清单」确认导入的新条目默认选中。清除筛选后核对底部数量，隐藏的已选项也会传输。
4. **选模式并开始。** 按下表设置传输选项，刷新远端清单，复核目标主机和已选镜像后点「开始传输」。在「任务」中查看结果。

点击底部已选数量可以打开「核对本次传输」。如果有筛选条件隐藏了已选项，或已关闭「跳过远端已有标签」，开始前会自动弹出此窗口。核对主机、模式和可能被替换的标签。点击「取消选中这些镜像」可以一次排除筛选外的项目。

![批次核对窗口与筛选外镜像提示](screenshots/review.png)

| 场景 | 建议 |
| --- | --- |
| 想保留文件或需要在远端重试 sudo | 选「归档传输」，指定已存在、可写的绝对路径。普通上传需要 SCP。 |
| 网络容易中断 | 在归档模式打开「断点续传」。远端需要兼容的 `stat` 和 `sha256sum` 或 `shasum`。 |
| 没有空间存放临时归档 | 选「流式直传」。账号须能直接运行 Docker，中断后需要从头再传。 |

## 核对镜像与恢复任务

在两台机器分别运行 [`docker image ls --no-trunc`](https://docs.docker.com/reference/cli/docker/image/ls/)，对照仓库、标签和完整镜像 ID。**跳过远端已有标签**只比较仓库名和标签。同名标签可能对应不同镜像，清单也无法反映检查后发生的变化。

编辑其他主机不会改变当前目标。删除已选主机后，需要重新选择目标。如果另一个窗口已修改配置，请在「设置」中点「重新加载」并核对主机。

遇到中断，先检查远端是否已加载镜像。在「任务」中点「选中未完成的镜像」，核对后重新开始。新版在改发到另一台主机时会同时显示上次和本次的目标。如果任务结果不全，会尝试重新读取，仍不完整时保留当前选择。

只有两次导出的归档字节完全一致，且账号和目录相同，才有机会复用远端残片。具体处理见[故障排查](troubleshooting.md#简体中文)。

想保留队列和筛选条件，可以在任务结束后点「复制未完成清单」。只复制失败和已取消的镜像，按任务顺序去重。任务结果仍不完整时会停止复制。镜像名可能包含内部仓库地址，请把清单保存在私有目录。

![一项已完成、一项已跳过，复制失败和取消的两项](screenshots/retry-zh.png)

图中只会复制下面两行。保存为 UTF-8 文本 `remaining.txt` 后，可运行 `./cratehop plan --file remaining.txt` 离线核对。清单不带主机信息，补发前请另行确认目标。

```text
registry.example/team/api:2.3
redis:7.4
```

## 在终端复现清单结果

解压命令行包，在解压目录执行下面的命令。Windows 将 `./cratehop` 换为 `.\cratehop.exe`。

```sh
./cratehop plan --file examples/images.txt --json
```

`plan` 不连接 Docker 或服务器。实际发送需要桌面端保存的主机和显式确认参数 `--yes`。详见[命令行手册](cli.md)。

<a id="用清单补发未确认的镜像"></a>

## 按顺序发到多台主机

先用 `./cratehop hosts` 确认已保存的目标。下面的命令会先发往 `lab`，再发往 `edge`，每台分别检查现有标签。

```sh
./cratehop send --host lab --also-host edge --skip-existing --file examples/images.txt --yes
```

`--host` 只能写一次。旧版重复写时只使用最后一个值，新版会报错。每加一台请写一个 `--also-host`。发送前会检查全部目标，拒绝无法唯一匹配的主机，以及地址、端口和用户名都相同的重复目标。不同域名可能指向同一台机器，登录权限要等实际连接才能验证。

`--concurrency` 只控制当前主机的镜像并发数。某台失败或取消，后面的目标不会继续发送，已经加载的镜像会保留。需要分机器补发时，请每台单独运行，用不同的 `--retry-file` 路径。

## 用清单补发未确认的镜像

在已有目标主机上执行第一条命令会**实际发送**镜像。请先核对示例清单和目标，把 `lab` 换成已保存的主机 ID。输出路径必须是私有目录中的新文件，不能与输入同名，也不会覆盖已有文件。

```sh
./cratehop send --host lab --file examples/images.txt --retry-file remaining-01.txt --skip-existing --yes
```

只有收到 `completed` 或 `skipped` 的条目才会加上 `#`。失败、取消、尚未处理或未收到确认的条目仍保留。运行 `./cratehop plan --file remaining-01.txt` 离线检查。若全是注释，`plan` 会按空清单退出，此时无需重发。清单含镜像名称，不要贴到公开工单。

网络断开时，远端可能已加载但回执未到。先核对主机、标签和镜像 ID，排除已完成的条目。确认需要补发时，才把上一轮输出传给 `--file`，并另选新的记录文件。

```sh
./cratehop send --host lab --file remaining-01.txt --retry-file remaining-02.txt --skip-existing --yes
```

清单记录哪些镜像尚未确认。`--resume` 处理单份归档的字节续传。启用后，导出时每 64 MiB 在内存记录一个校验状态，累积到 2,048 个时保留每隔一个的状态，间隔翻倍。重连时只需从最近可用的检查点重读本地前缀剩余部分。无法恢复状态时会从头校验，远端始终验证完整归档。

<a id="升级或退回旧版"></a>

## 升级或退回旧版

1. 等待传输结束，关闭桌面和命令行程序。将新包解压到单独目录，保留旧程序。核对同一版的 `SHA256SUMS`，macOS 可用 `shasum -a 256 文件名`，Linux 用 `sha256sum 文件名`，Windows PowerShell 用 `Get-FileHash 文件名 -Algorithm SHA256`。
2. 桌面和命令行共用主机配置。先在本机备份 `config.yaml`。macOS 位于 `~/Library/Application Support/docker-mover/`，Linux 位于 `~/.config/docker-mover/`，Windows 位于 `%APPDATA%\docker-mover\`。系统钥匙串中的密码需要另行管理，切勿把配置放到公开问题里。
3. 在新目录中运行 `./cratehop version` 和 `./cratehop plan --file examples/images.txt --json`。Windows 请用 `.\cratehop.exe`。桌面版可直接预览示例。确认示例结果符合预期，再复核保存的目标主机。
4. 如果新程序无法启动，先退出再切回保留的旧程序。回退程序不会撤销已执行的远端加载，也不会恢复已覆盖的镜像标签。使用 v0.3.0 时请留意本页开头的限制。
