# <img src="frontend/src/assets/mark.svg" width="36" alt=""> CrateHop

**通过 SSH 把工作站上的 Docker 镜像传到内网服务器、NAS 或边缘设备。** 目标主机无需访问镜像仓库。可以直接写入远端 Docker，也可以先传归档，在网络中断后接着上传。

[English](README.md) · [中文手册](https://cratehop.xiaolaohu.space/zh/) · [下载 v0.4.0](https://github.com/ChenjieXu/cratehop/releases/tag/v0.4.0) · [命令行](docs/cli.md) · [故障排查](docs/troubleshooting.md#简体中文) · [架构与验证](docs/architecture.md) · [贡献指南](.github/CONTRIBUTING.md) · [安全反馈](.github/SECURITY.md) · [MIT 许可](LICENSE)

> **从 v0.3.0 升级**　旧版开启「跳过已有」后，远端清单读取失败仍可能继续发送。v0.4.0 开启跳过时，清单不可用或格式异常会停止整批发送。使用已保存的主机前请[核对版本变化](docs/CHANGELOG.md)。

![CrateHop 镜像队列与远端标签对照，使用示例主机和镜像](docs/screenshots/queue.png)

[按系统和芯片选择安装包](https://cratehop.xiaolaohu.space/#get-the-right-package) · [校验、升级与回退](docs/zh.md#升级或退回旧版)

## 用 Homebrew 安装命令行版

macOS 和 Linux 的 arm64、x86-64 工作站可直接从本仓库安装。最后一条命令离线检查两个标签，预期得到 1 个镜像和 1 个重复项。

```sh
brew tap chenjiexu/cratehop https://github.com/ChenjieXu/cratehop.git
brew install --formula chenjiexu/cratehop/cratehop
cratehop version
cratehop plan --json alpine alpine:latest
```

安装后将下文的 `./cratehop` 换成 `cratehop`。参见[升级与卸载](docs/zh.md#homebrew)。桌面版请使用上方的下载入口。

## 不启动 Docker 也能试用

**[下载离线检查器](https://github.com/ChenjieXu/cratehop/releases/download/v0.4.0/CrateHop-0.4.0-planner.html)** · [版本记录](docs/CHANGELOG.md) · [构建与校验发布包](docs/RELEASING.md)

| 入口 | 第一次可以这样试 |
| --- | --- |
| 桌面应用 | 空队列点「预览示例清单」，检查新增项和重复项。确认后才会加入队列，按 Esc 取消。 |
| 命令行 | 只需 Go 1.24 或更新版本。在源码根目录运行下面两条命令。 |
| [离线网页](docs/screenshots/planner.png) | 安装 Go 和 Python 3.10 或更新版本，执行 `make planner`，用浏览器打开 `build/bin/CrateHop-planner.html`。可直接粘贴、修改或下载清单。 |

```sh
go build -o cratehop ./cmd/cratehop
./cratehop plan --file examples/images.txt --json
```

```json
{"images":["nginx:1.27-alpine","redis:7.4","alpine:latest"],"duplicates":1,"issues":[]}
```

首次构建可能需要联网下载依赖。[示例文件](examples/images.txt)中两种写法指向同一个 nginx 标签，去重后保留三条，alpine 自动补上 `latest`。把文件名换成 [invalid.txt](examples/invalid.txt)，会看到第 3、4 行报错，退出码为 2。`plan` 只检查清单格式，不会拉取或传输镜像。

三种入口共用 Go 解析器。清单使用 UTF-8，每行一个镜像，最多 1 MiB、10,000 条。空行和以 `#` 开头的整行注释会被忽略。暂不支持摘要引用。离线网页内嵌 WebAssembly，打开后在本机处理，操作过程中无需联网。

<details>
<summary>查看桌面导入预览</summary>

![导入前可检查新增项、重复项、已有项和错误行](docs/screenshots/preview.png)

</details>

## 如何选择模式

| 场景 | 建议 |
| --- | --- |
| 远端临时空间有限，用户可以直接运行 Docker | 选择流式直传，导出数据通过 SSH 直接写入 docker load |
| 需要保留归档，或 Docker 需要 sudo | 选择默认归档模式，普通归档上传需要 SCP |
| 网络不稳定，镜像很大 | 选择归档传输，打开「断点续传」，中断时保留远端残片 |
| 带宽有限 | 可启用 gzip，注意两端 CPU 开销 |
| 同一个标签刚更新过 | 先确认本地版本，再关闭跳过已有标签，避免跳过旧内容 |

## 从源码构建

使用 Go 1.24 或更新版本、Node.js 22.12 或更新版本、npm、GNU Make 和 POSIX shell。根据 Wails 检查结果安装所需的系统组件。

```sh
go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0
wails doctor
make setup
make check build
```

首次构建需联网。应用生成在 `build/bin`。平台差异及单独命令见[贡献指南](.github/CONTRIBUTING.md)。

**源码导航**　桌面端入口是 `main.go` 和 `app.go`，Vue 界面位于 `frontend/src/`。命令行和网页检查器的入口位于 `cmd/`，共用的 Go 包位于 `internal/`。各包职责见[架构说明](docs/architecture.md)。

## 第一次传输

1. 启动本机 Docker 引擎，选择一张适配目标 CPU 架构的小镜像进行验证。
2. 添加目标主机，填写 SSH 地址、端口、用户和密码或私钥路径（绝对路径或以 `~/` 开头）。密码交给系统凭据库保存。暂不支持输入私钥解密口令。
3. 默认读取 `~/.ssh/known_hosts`，显式填写的 SHA256 主机指纹优先。新增或编辑主机时，可点「预览指纹」。预览只用地址与端口。请通过服务器控制台或管理员独立核对后再确认填入。遇到指纹变化请先查明原因。
4. 通过“本地镜像”合并清单，或直接输入名称和标签。文本导入前先核对预览，存在错误行时整批暂停导入。手工添加和导入的条目默认选中，本地扫描新增的条目需自行选择。缺失的镜像会尝试在本机拉取。
5. 按名称、标签或远端状态筛选。表头全选覆盖所有匹配页面。点「远程」旁的刷新图标更新清单，点底部已选数量[核对本次传输](docs/screenshots/review.png)。若有已选项被筛选隐藏，或关闭了「跳过已有」，开始前会自动弹出核对窗口，可一次取消选中所有隐藏项。归档目录必须已存在、可写且为绝对路径。“测试连接”不会请求 sudo。流式模式无法使用 sudo，两种模式都需要为 Docker 镜像层预留磁盘空间。
6. 在任务页查看进度。暂停在步骤之间生效。停止后可选中未完成项，复核目标并重新传输。历史记录仅保留在当前会话中。

“跳过已有”按每批开始时的仓库名和标签判断，不比较摘要。检查完成后，远端新增或变更的标签不会反映在本批快照中。中断时远端可能保留部分归档或仍在加载。

## 在终端复用已保存的主机

运行 `./cratehop doctor` 检查本机 Docker 连接，`./cratehop hosts` 查看主机 ID 和显示名称。`./cratehop send --help` 列出传输参数。发送需显式指定 `--yes`。命令行默认会加载同名标签，可能覆盖远端的旧标签。需要跳过已有项时加 `--skip-existing`。取消方式和退出码见[命令行手册](docs/cli.md)。

长批次可在 `send` 中加上 `--retry-file remaining-01.txt`，指定一个私有目录下尚不存在的文件。只有已完成或已跳过的镜像会变为注释。用 `./cratehop plan --file remaining-01.txt` 离线检查其余条目，再对照远端确认是否[需要补发](docs/zh.md#用清单补发未确认的镜像)。确认回执丢失时，清单可能仍包含已加载的镜像。

[依次发到多台主机](docs/zh.md#按顺序发到多台主机)时，每多一台就加一个 `--also-host`。发送前会检查整个目标列表，遇到失败或取消就停止。要分别保留补发清单，请每台单独发送。桌面端也可直接[复制未完成清单](docs/zh.md#核对镜像与恢复任务)，当前选择和筛选条件会保留。

## 断线后如何恢复

在归档模式开启「断点续传」。程序在导出时同步计算 SHA-256，断线后最多自动重连两次。再次上传前先核对远端已有部分的摘要，校验通过后只补传剩余字节。完整归档的长度和摘要都正确才会加载。此模式需要远端支持 `stat` 和 `sha256sum` 或 `shasum`，通过 SSH 写入，无需 SCP。

跨批次复用要求远端账户、目录和整份归档的字节完全一致。更换压缩选项或重新导出时内容发生变化，会从头传输。中断后，归档目录里的 `.cratehop-<摘要>/data.part` 会占用空间。确认没有任务在使用且不再需要恢复后，才可清理相应残片。流式直传中断后需重新传输。

![归档进度与分阶段状态，使用示例数据](docs/screenshots/progress.png)

## 从 Docker Mover 升级

沿用 `docker-mover` 配置目录和系统凭据服务名。旧版本曾接受未验证的主机密钥，升级后需确认主机身份。请避免新旧版本同时写入配置。若 `config.yaml` 读取失败，应用会暂停配置与凭据写入。修复文件后，到「设置」点「重新加载」。更多限制见[架构与验证](docs/architecture.md)。
