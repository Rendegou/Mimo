<p align="center"><img src="cmd/mimo/web/mimo.png" width="80" alt="Mimo"></p>
<h1 align="center">Mimo</h1>
<p align="center">简体中文 · <a href="README.en.md">English</a></p>
<p align="center">刚才电脑卡了一下，哪个进程在忙？</p>
<p align="center"><a href="#下载与启动">下载与启动</a> · <a href="#回看一次卡顿">回看一次卡顿</a> · <a href="#本机-mcp-接入">AI 接入</a> · <a href="#从源码构建">从源码构建</a></p>

[![跨平台构建](https://github.com/Rendegou/Mimo/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/Rendegou/Mimo/actions/workflows/release.yml)

Mimo 是一款桌面资源监控工具。运行期间每秒采样一次，在内存里保留最近五分钟的曲线和排行榜。即使负载已经回落，你仍可以点回峰值，查看当时占用最高的进程和线程。

![Mimo 锁定 CPU 峰值，同步展示这一秒的进程榜](docs/mimo-dashboard.png)

*图中使用示例数据。10:22:55 的 CPU 占用达到 84%，其中 Code.exe 占整机 CPU 的 39.06%。*

## Windows 托盘卡片

单击右下角的 Mimo 图标，用滚轮或方向键切换系统总览、CPU、内存、GPU、磁盘和网络。点击上下预览可切换卡片，点击中间卡片或按 **Enter** 打开主窗口，按 **Esc** 收起卡片。

<p align="center"><img src="docs/tray-overview.png" width="32%" alt="系统总览和 CPU 实时趋势"> <img src="docs/tray-cpu.png" width="32%" alt="CPU 占用和进程排行"> <img src="docs/tray-gpu.png" width="32%" alt="显卡型号、温度和功耗"></p>

## 下载与启动

优先查看 [Releases](https://github.com/Rendegou/Mimo/releases)。如果尚无发布版本，登录 GitHub，打开 [Desktop Release](https://github.com/Rendegou/Mimo/actions/workflows/release.yml)，选择一次成功的运行，从页面底部 **Artifacts** 下载对应平台的测试包并解压。测试包有保留期限，也可[从源码构建](#从源码构建)。

| 平台 | 测试包 | 启动方式 |
| --- | --- | --- |
| Windows x64 | `Mimo-windows-amd64` | 将 `Mimo.exe` 放在固定目录，双击运行。需要 WebView2 Runtime |
| macOS Apple Silicon / Intel | `Mimo-darwin-arm64` / `Mimo-darwin-amd64` | 解压内层 ZIP，打开 `Mimo.app`。目前仅临时签名，未经 Apple 公证 |
| Linux x64 | `Mimo-linux-amd64` | 解开 tar.gz，在图形会话运行 `./Mimo`。需要 GTK 4 和 WebKitGTK 6.0 |

**Windows** 双击 `Mimo.exe` 直接打开仪表盘。关窗后继续在托盘采样，再次双击会唤起原进程并保留历史。右键托盘图标选择「退出监控」才会停止。登录自启动默认关闭，启用后登录时只显示托盘图标。也可以手动运行 `Mimo.exe -background` 静默启动。macOS 和 Linux 直接打开仪表盘，关窗退出。

**旧版升级** 请先从托盘退出旧版，再运行新版。首次启动会迁移旧版 ThreadsMonitor 配置，保留语言、单位、显卡选择和 MCP 密钥。Windows 的 WebView 数据保存在 `%APPDATA%\Mimo\WebView`，原有关注列表会继续使用。若新旧配置目录同时存在，优先使用新版配置。旧登录项在新版首次运行后更新为静默启动。

**应用内更新（Windows x64）**　在设置底部点击「检查更新」，选择「下载更新」。Mimo 仅在你操作时访问本仓库的 GitHub Releases，校验稳定版 EXE 的大小、SHA-256 和架构。校验通过后可以取消，或确认重启并更新。重启会清空五分钟回放，保留设置和关注列表。安装目录需要可写，旧版会保存在同目录的 `.mimo-update-*.tmp.bak`。校验依赖 GitHub 提供的摘要，不含独立代码签名。开发版可以切换到正式版，正式版只接受更高版本。

**手动更新与移除**　Windows 版免安装。退出后替换 EXE 即可更新。删除前如已开启自启动或 MCP，请先在设置中关闭，再退出并删除 EXE。语言与单位偏好、WebView 缓存和关注列表可留在当前用户目录。移动 EXE 前请关闭自启动，在新位置重新开启。

## 回看一次卡顿

1. **找时间**　选择 CPU，切到 5 分钟，点击曲线下方的山峰图标。也可以拖动曲线，松手锁定任意一秒。
2. **找进程**　查看下方同步更新的进程榜。点击指标名切换排名依据，箭头切换升降序。筛选器支持名称、PID、TID 和非零读数。
3. **追到线程**　查看线程榜，或点右侧 **＋**，按应用 → 进程（PID）→ 线程（TID）逐级展开。选择整个应用可以跟踪后续新开的同名进程。选择具体 PID 或 TID 会同时校验创建时间。
4. **保留现场**　点击右上角导出 JSON，或点播放回到实时。退出应用会清空内存历史。支持压缩的浏览器会分组压缩较早的榜单，回放和导出时按需还原。导出文件含进程信息，分享前请检查。

榜单最多保留 15 项，筛选只作用于当前榜单。要查找未上榜的进程，请使用 **＋**。关注列表会保存，关注读数仅在客户端实时查看时记录，无法补录添加前的历史。短于一次采样间隔的进程可能漏过。

## 监控范围

| 指标 | Windows x64 | macOS / Linux |
| --- | --- | --- |
| CPU、进程与线程排名、内存 | 支持 | 支持，受系统权限限制 |
| 整机磁盘读写、网络收发 | 支持 | 支持 |
| 进程读写速率 | 进程 I/O，包含非磁盘操作 | 支持系统允许读取的进程磁盘 I/O |
| 进程网络上下行 | 支持，可能需要授权 | 暂不支持 |
| 多显卡利用率和逐卡进程榜 | 需要 GPU Engine 计数器 | 暂不支持 |
| 温度、功耗 | 取决于驱动与硬件 | 暂不支持 |

- **GPU**　每秒一次查询同时记录各显卡。图下方显示型号，多卡时点击切换。首次显示当前较忙的卡，之后优先使用上次选择。Windows 托盘与主窗口共用显卡选择，托盘始终显示实时读数。选中显卡缺少匹配的温度或功耗传感器时，托盘显示横线。曲线和进程榜按该卡最忙引擎计算，应用组取组内最大进程读数。GPU 温度和功耗由 NVIDIA NVML 提供，以对应页面标注的型号为准。
- **网络**　选中网络页面或网络排序时启动 TCP/UDP 进程追踪，停止请求约 5 秒后释放。计入系统上报的本机通信，因此与网卡总流量可能不同。仅在内存汇总 PID、时间和字节数，不保存地址或报文。未追踪或丢失事件的区间留空。若权限不足，整机流量仍可查看。点击「授权采集」后，由 Windows 弹出授权提示。仅临时采集进程以管理员身份运行，主窗口和 MCP 权限不变。采集器通过本机临时连接发送汇总计数，离开网络监控约 5 秒后退出。取消授权不会中断整机监控。
- **内存和 I/O**　同名进程的工作集或 RSS 求和可能重复计算共享页。线程共享进程内存。Windows 的进程 I/O 包含非磁盘读写，Linux 读取 `/proc/<pid>/io`，macOS 使用 `proc_pid_rusage`。这些计数与物理磁盘吞吐量口径不同。

侧栏底部可切换简体中文和 English。齿轮设置提供浅色、深色、跟随系统和五套配色。登录自启动默认关闭，开启后仅对当前用户生效。

### 速率单位

在齿轮设置里分别选择磁盘和网络单位。默认「自动」按 1024 进位。磁盘可固定为 KB/s、MB/s、KiB/s 或 MiB/s，网络可固定为 MB/s、MiB/s、Mbps 或 Gbps。主窗口、进程榜和 Windows 托盘共用设置，重启后保留。导出和 MCP 仍使用原始字节速率。

对比宽带套餐用 Mbps，对比文件下载速度用 MB/s。例如 100 Mbps 相当于 12.5 MB/s，约 11.92 MiB/s。

## 本机 MCP 接入

在设置中打开「MCP · AI 接入」，点击「复制配置」，把配置交给支持 Streamable HTTP 和自定义 Authorization 请求头的本机客户端。地址为 `http://127.0.0.1:18762/mcp`。配置含访问密钥，请勿发到聊天或提交仓库。首次默认关闭。开启后密钥保存在当前用户配置目录的 `Mimo/mcp.key`，重启后沿用。关闭会停止监听并删除密钥，再开启需重新复制配置。

- `mimo_snapshot` 读取最近一次采样和进程、线程排名。
- `mimo_peak` 查询最近 1 至 300 秒内的峰值帧。参数 `metric` 可选 `cpu`、`gpu`、`memory`、`download`、`upload`。可选 `seconds` 默认为 300，`gpu` 可指定快照中的显卡 ID。

两个工具只读取已有采样，不会启动网络追踪或操作进程。结果含进程名和 PID。使用云端模型时，AI 客户端可能将工具结果发送给模型服务商。

例如可以问 AI「过去三分钟 CPU 峰值是多少？列出那一秒排名前三的进程，并说明采样有没有缺口。」峰值帧只能说明同一时刻的负载，无法单独证明卡顿原因。

## 从源码构建

Go 版本见 [go.mod](go.mod)。桌面端使用 Wails v3，HTML、CSS、JavaScript 随 Go 程序嵌入，无需 Node.js 或 Wails CLI。Windows x64 在仓库根目录用 PowerShell 7 执行以下命令。

```powershell
go test -count=1 ./...
go vet ./...
New-Item -ItemType Directory -Force .\bin\desktop | Out-Null
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./cmd/mimo
.\bin\desktop\Mimo.exe
```

普通启动默认不开端口。仅开发预览时传入 `-port 18761`，访问[本机页面](http://127.0.0.1:18761/live.html)。该端口可以访问本机采样与设置，日常使用请省略。MCP 使用独立端口。

macOS 需 Xcode 命令行工具。Linux 需 GTK 4、WebKitGTK 6.0 和 X11 开发包。在目标系统运行 `go build -tags production -trimpath -o Mimo ./cmd/mimo`。Ubuntu 24.04 如遇 `bwrap: setting up uid map: Permission denied`，参见[构建工作流](.github/workflows/release.yml)中针对固定应用路径的 AppArmor 配置。

提交到 `main`、向 `main` 发起 PR 或手动运行工作流时会检查并打包各平台版本。推送 `v*` 标签才会在构建通过后创建 GitHub Release，附 SHA-256 校验文件。普通分支推送不会发布版本。

## 项目导航

| 入口 | 内容 |
| --- | --- |
| [桌面客户端](cmd/mimo) · [仪表盘](cmd/mimo/web) | Wails 窗口、托盘、设置、MCP 与嵌入式页面 |
| [采集核心](internal/monitor) · [跨平台后端](backend) | 系统计数器、时间序列、进程归因和订阅接口 |
| [文档索引](docs/README.md) · [性能复测](docs/measurement.md) | 命令行工具、测量口径、历史测试和交互原型 |
| [贡献指南](CONTRIBUTING.md) · [问题反馈](https://github.com/Rendegou/Mimo/issues/new/choose) | 本地验证、提交说明和问题复现 |

## 贡献者

- [Rendegou](https://github.com/Rendegou) · 项目发起、产品设计与维护
- [OpenAI Codex](https://openai.com/codex/) · AI 辅助开发、测试与文档编写

## 设计与致谢

- [Pranav @ThatsPranav 的 Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) 提供了线程选择器的分层展开、弯折引导线与悬停动效参考。
- Stella Peng [@abtste11a](https://x.com/abtste11a) 的 *Autumn Japan Travel Stack* 为托盘卡片的层级、上下预览和滚动切换提供了灵感。
- [@wibus_wee](https://x.com/wibus_wee) 分享的侧栏设计提供了分组和悬停参考。动态图标使用 [Kubai Icons](https://icons.kubai.design)，见 [MIT 许可](cmd/mimo/web/Kubai-LICENSE.txt)。
- 深色界面的层次与色彩参考 Codex Windows 客户端。托盘与主窗口的分工参考 [Magpie](https://github.com/yetone/magpie) 和[项目设计记录](docs/research/04-Magpie与窗口设计.md)。
- 桌面窗口使用 [Wails v3](https://github.com/wailsapp/wails)，见 [MIT 许可](cmd/mimo/web/Wails-LICENSE.txt)。
- MCP 服务使用 [官方 Go SDK](https://github.com/modelcontextprotocol/go-sdk)。macOS 和 Linux 的系统指标使用 [gopsutil](https://github.com/shirou/gopsutil)。

早期[交互原型](docs/prototypes/concepts/index.html)、[三套界面探索](docs/prototypes/concepts/directions.html)和[硬件视图](docs/prototypes/concepts/hardware-cutaway.html)均使用模拟数据。
