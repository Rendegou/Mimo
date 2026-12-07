<p align="center"><img src="cmd/mimo/web/mimo.png" width="80" alt="Mimo"></p>
<h1 align="center">Mimo</h1>
<p align="center">简体中文 · <a href="README.en.md">English</a></p>
<p align="center"><strong>刚才电脑卡了一下，哪个进程在忙？</strong></p>
<p align="center"><a href="#快速开始">快速开始</a> · <a href="#回看一次卡顿">回看一次卡顿</a> · <a href="#监控范围">监控范围</a> · <a href="#本机-mcp-接入">AI 接入</a> · <a href="#从源码构建">从源码构建</a></p>

<p align="center">
  <a href="https://github.com/Rendegou/Mimo/actions/workflows/release.yml"><img src="https://github.com/Rendegou/Mimo/actions/workflows/release.yml/badge.svg?branch=main" alt="跨平台构建"></a>
  <a href="https://github.com/Rendegou/Mimo/releases"><img src="https://img.shields.io/github/v/release/Rendegou/Mimo?display_name=tag" alt="最新版本"></a>
</p>

系统任务管理器只看当下，切过去时卡顿往往已经结束了。**Mimo** 是一款轻量桌面资源监控工具，每秒采样一次并在内存中保留最近 **30 分钟** 的历史曲线与进程、线程榜单（免持续写盘）。哪怕负载已经回落，也能一键跳回任意峰值，查清当时占用最高的进程、线程和命令行。

- **按秒回看峰值** — 点击曲线上的峰值圆点、峰值列表或拖动时间轴，锁定任意一秒；锁定期间后台持续采样不中断。
- **追到线程与命令行** — 同步展示 CPU、GPU、内存、磁盘 I/O 与网络进程榜，点击进程行即可只读查看文件路径、命令行并打开所在目录。
- **轻量常驻 + 只读 MCP** — Windows 托盘卡片采用原生 GDI 绘制，关闭主窗口后释放 WebView；内置可选的本机只读 MCP，可直接让 AI 助手排查近期峰值。

![Mimo 锁定 CPU 峰值，同步展示这一秒的进程榜](docs/mimo-dashboard.png)

*图中使用示例数据。10:22:55 的 CPU 占用达到 84%，其中 Code.exe 占整机 CPU 的 39.06%。*

## Windows 托盘卡片

单击右下角的 Mimo 图标，用滚轮或方向键切换系统总览、CPU、内存、GPU、磁盘和网络。点击上下预览切换卡片，点击中间卡片或按 **Enter** 打开主窗口，按 **Esc** 收起。

<p align="center"><img src="docs/tray-overview.png" width="32%" alt="系统总览和 CPU 实时趋势"> <img src="docs/tray-cpu.png" width="32%" alt="CPU 占用和进程排行"> <img src="docs/tray-gpu.png" width="32%" alt="显卡型号、温度和功耗"></p>

## 快速开始

前往 [Releases](https://github.com/Rendegou/Mimo/releases) 下载对应平台版本（如需最新构建，可从 [Desktop Release](https://github.com/Rendegou/Mimo/actions/workflows/release.yml) 底部 Artifacts 下载，或[从源码构建](#从源码构建)）。Windows 包管理器（Scoop / Winget）清单模板位于 `packaging/`。

| 平台 | 文件 | 启动方式 |
| --- | --- | --- |
| Windows x64（主力平台） | `Mimo.exe` | 放到固定目录直接双击运行，免安装。需要 WebView2 Runtime |
| macOS Apple Silicon / Intel | `Mimo-darwin-arm64.zip` / `Mimo-darwin-amd64.zip` | 解压后打开 `Mimo.app`。目前仅临时签名，未经 Apple 公证 |
| Linux x64 | `Mimo-linux-amd64.tar.gz` | 解压后在图形会话运行 `./Mimo`。需要 GTK 4 和 WebKitGTK 6.0 |

**Windows 后台常驻**：关闭主窗口后继续在托盘采样，再次双击 `Mimo.exe` 会直接唤起原进程并保留内存历史；右键托盘选择「退出监控」才会彻底停止。登录自启动默认关闭，开启后静默启动到托盘（也可手动运行 `Mimo.exe -background`）。macOS 和 Linux 关窗即退出。

<details>
<summary>应用内更新、旧版迁移与移除说明</summary>

- **应用内更新（Windows x64）**：在设置底部点击「检查更新」→「下载更新」。仅在你手动操作时访问 GitHub Releases，校验 EXE 的大小、SHA-256 与架构（不含独立代码签名）。确认重启后会清空内存回放，保留设置和关注列表。安装目录需要可写，旧版会暂存为 `.mimo-update-*.tmp.bak`。
- **从 ThreadsMonitor 升级**：请先从托盘退出旧版再运行新版。首次启动会自动迁移语言、单位、显卡选择、MCP 密钥和 WebView 关注列表（保存于 `%APPDATA%\Mimo\WebView`），并将旧登录项更新为静默启动。
- **手动更新与移除**：退出后替换或删除 `Mimo.exe` 即可。移动或删除前如已开启开机自启动或 MCP，请先在设置中关闭。

</details>

## 回看一次卡顿

1. **找时间** — 切换时间范围（1 / 5 / 15 / 30 分钟），直接点击曲线上的橙色峰值圆点，或点山峰旁的下拉按钮从显著峰值列表跳转，也可以拖动曲线锁定任意一秒。锁定期间实时采样仍在继续，左侧资源栏的迷你曲线与定位线可横向对照同一时刻各资源的起伏。
2. **找进程** — 查看下方同步更新的进程榜。点击指标名切换排序依据，箭头切换升降序，打开筛选器按名称、PID、TID 或非零读数过滤。
3. **查命令行与线程** — 点击榜单中的具体进程行，可只读查看实时运行状态、可执行文件路径、命令行并一键打开文件位置或复制命令。切到「线程」页，或点右侧 **＋** 按应用 → 进程（PID）→ 线程（TID）加入关注列表。选择应用会自动跟踪后续新开的同名进程，选择具体 PID 或 TID 会同时校验创建时间。
4. **保留现场** — 点击右上角导出当前范围的 JSON 快照，或点播放回到实时。支持压缩的浏览器会按块 gzip 压缩较早的榜单，回放和导出时按需还原。导出文件包含进程信息，分享前请检查。

榜单每帧最多保留 15 项，筛选仅作用于当前榜单；未上榜进程可通过 **＋** 添加关注。关注读数仅在客户端存活期间实时记录，退出应用会清空内存历史，短于 1 秒采样间隔的进程可能漏过。

## 监控范围

| 指标 | Windows x64 | macOS / Linux |
| --- | --- | --- |
| CPU、进程与线程排名、内存 | 支持 | 支持，受系统权限限制 |
| 进程路径与命令行（只读详情） | 支持（受系统权限限制） | 支持或按权限降级 |
| 整机磁盘读写、网络收发 | 支持 | 支持 |
| 进程读写速率 | 进程 I/O（含非磁盘操作） | 支持系统允许读取的进程磁盘 I/O |
| 进程网络上下行 | 支持，按需提权 | 暂不支持 |
| 多显卡利用率和逐卡进程榜 | 需要 GPU Engine 计数器 | 暂不支持 |
| 温度、功耗 | 取决于驱动与硬件（NVML 等） | 暂不支持 |

<details>
<summary>采集口径、权限与单位说明</summary>

- **GPU**：每秒单次查询记录全部显卡，多卡时可点击图表下方型号切换。主窗口与 Windows 托盘共用显卡选择，托盘始终显示实时读数。利用率和进程榜按该卡最忙引擎计算；温度与功耗由 NVIDIA NVML 提供。
- **网络**：切到网络页面或按网络排序时启动逐进程 TCP/UDP 追踪，离开约 5 秒后自动停止。仅在内存汇总 PID、时间与字节数，不记录地址或报文。若权限不足，整机流量仍可正常查看；点击「授权采集」仅临时提权独立采集器，主窗口和 MCP 权限不变。
- **内存与 I/O**：同名进程工作集或 RSS 求和可能重复计算共享页；Windows 进程 I/O 包含非磁盘读写，Linux 读取 `/proc/<pid>/io`，macOS 使用 `proc_pid_rusage`，与物理磁盘吞吐口径不同。
- **速率单位与外观**：侧栏底部切换简体中文 / English；设置面板支持浅色、深色、跟随系统与五套配色，并可独立配置磁盘（KB/s、MB/s、KiB/s、MiB/s）与网络（MB/s、MiB/s、Mbps、Gbps）单位。主窗口、进程榜与 Windows 托盘共用单位设置，导出 JSON 和 MCP 始终保留原始字节速率。

</details>

## 本机 MCP 接入

在设置中开启「MCP · AI 接入」并点击「复制配置」，填入支持 Streamable HTTP 与自定义 `Authorization` 请求头的本机客户端（地址 `http://127.0.0.1:18762/mcp`）。配置含本机访问密钥，请勿分享或提交仓库。开启后密钥保存在用户配置目录的 `Mimo/mcp.key`，关闭时停止监听并删除密钥。

- `mimo_snapshot` — 读取最近一次采样与进程、线程排名。
- `mimo_peak` — 查询历史峰值帧。参数 `metric` 可选 `cpu`、`gpu`、`memory`、`download`、`upload`，`seconds` 可指定回溯秒数（默认 300，随历史上限支持至 1800），`gpu` 可指定快照中的显卡 ID。

两个工具均严格只读，不会触发网络提权或操作进程。注意使用云端大模型时，AI 客户端可能将包含进程名与 PID 的工具结果发送给模型服务商。

> 示例提问：「过去 15 分钟 CPU 峰值是多少？列出那一秒排名前三的进程，并说明当时有没有采样缺口。」

## 从源码构建

Go 版本要求见 [go.mod](go.mod)。桌面端基于 Wails v3，前端资源随二进制内嵌，构建**无需 Node.js 或 Wails CLI**。Windows x64 在仓库根目录使用 PowerShell 7 执行：

```powershell
go test -count=1 ./...
go vet ./...
New-Item -ItemType Directory -Force .\bin\desktop | Out-Null
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./cmd/mimo
.\bin\desktop\Mimo.exe
```

日常启动默认不开放任何 HTTP 端口；仅开发调试时可传入 `-port 18761` 访问 `http://127.0.0.1:18761/live.html`。

<details>
<summary>macOS / Linux 构建依赖与发布工作流</summary>

- **macOS**：安装 Xcode Command Line Tools，运行 `go build -tags production -trimpath -o Mimo ./cmd/mimo`。
- **Linux**：安装 GTK 4、WebKitGTK 6.0 与 X11 开发包。Ubuntu 24.04 若遇到 `bwrap: setting up uid map: Permission denied`，参考 [release.yml](.github/workflows/release.yml) 中的按路径 AppArmor 配置。
- **发布触发**：推送到 `main` 或发起 PR 会运行检查并产出测试构建；推送 `v*` 标签且构建通过后才会创建正式 GitHub Release 并附带 `SHA256SUMS.txt`。

</details>

## 项目导航

| 入口 | 说明 |
| --- | --- |
| [桌面客户端](cmd/mimo) · [前端界面](cmd/mimo/web) | Wails 窗口、原生托盘、设置、MCP 与嵌入式仪表盘 |
| [采集核心](internal/monitor) · [跨平台后端](backend) | 系统计数器、环形历史、进程归因与只读详情接口 |
| [文档索引](docs/README.md) · [性能复测](docs/measurement.md) | 命令行工具、测量口径、历史实测与早期原型 |
| [贡献指南](CONTRIBUTING.md) · [问题反馈](https://github.com/Rendegou/Mimo/issues/new/choose) | 本地验证、提交规范与问题复现 |

## 贡献与致谢

- [Rendegou](https://github.com/Rendegou) · 项目发起、产品设计与维护
- AI 辅助开发、测试与文档编写

**设计参考与开源依赖**：
- [Pranav @ThatsPranav 的 Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727)（线程选择器分层展开与引导线）
- Stella Peng [@abtste11a](https://x.com/abtste11a) 的 *Autumn Japan Travel Stack*（托盘卡片堆叠与滚轮切换）
- [@wibus_wee](https://x.com/wibus_wee)（侧栏分组与悬停参考）、[Kubai Icons](https://icons.kubai.design)（[MIT](cmd/mimo/web/Kubai-LICENSE.txt)）
- Codex Windows 客户端（深色层次）、[Magpie](https://github.com/yetone/magpie) 与[窗口设计记录](docs/research/04-Magpie与窗口设计.md)
- [Wails v3](https://github.com/wailsapp/wails)（[MIT](cmd/mimo/web/Wails-LICENSE.txt)）、[MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk)、[gopsutil](https://github.com/shirou/gopsutil)

早期[交互原型](docs/prototypes/concepts/index.html)、[三套界面探索](docs/prototypes/concepts/directions.html)和[硬件视图](docs/prototypes/concepts/hardware-cutaway.html)均使用模拟数据。
