<p align="center"><img src="kubai-studio/mimo.png" width="80" alt="Mimo"></p>
<h1 align="center">Mimo</h1>
<p align="center">刚才电脑卡了一下，哪个进程在忙？</p>
<p align="center"><a href="#下载与启动">下载与启动</a> · <a href="#回看一次卡顿">回看一次卡顿</a> · <a href="#本机-mcp-接入">AI 接入</a> · <a href="#从源码构建">从源码构建</a></p>

Mimo 是一款桌面资源监控工具。运行期间每秒采样一次，在内存里保留最近五分钟的曲线和排行榜。即使负载已经回落，你仍可以点回峰值，查看当时占用最高的进程和线程。

![Mimo 锁定 CPU 峰值，同步展示这一秒的进程榜](docs/mimo-dashboard.png)

*图中使用示例数据。10:22:55 的 CPU 占用达到 84%，其中 Code.exe 占整机 CPU 的 39.06%。*

## 下载与启动

优先查看 [Releases](https://github.com/Rendegou/threadsmonitor/releases)。如果尚无发布版本，登录 GitHub，打开 [Desktop Release](https://github.com/Rendegou/threadsmonitor/actions/workflows/release.yml)，选择一次成功的运行，从页面底部 **Artifacts** 下载对应平台的测试包并解压。测试包有保留期限，也可[从源码构建](#从源码构建)。

| 平台 | 测试包 | 启动方式 |
| --- | --- | --- |
| Windows x64 | `ThreadsMonitor-windows-amd64` | 将 `Mimo.exe` 放在固定目录，双击运行。需要 WebView2 Runtime |
| macOS Apple Silicon / Intel | `Mimo-darwin-arm64` / `Mimo-darwin-amd64` | 解压内层 ZIP，打开 `Mimo.app`。目前仅临时签名，未经 Apple 公证 |
| Linux x64 | `Mimo-linux-amd64` | 解开 tar.gz，在图形会话运行 `./Mimo`。需要 GTK 4 和 WebKitGTK 6.0 |

**Windows 首次启动** 后看右下角通知区域，包括折叠的图标。单击 Mimo，滚轮切换资源卡片，点击中间卡片打开仪表盘。关掉主窗口后继续采样，右键托盘图标选择退出才会停止。macOS 和 Linux 直接打开仪表盘，关窗退出。

**更新与移除**　Windows 版免安装。退出后替换 EXE 即可更新。删除前如已开启自启动或 MCP，请先在设置中关闭，再退出并删除 EXE。语言偏好、WebView 缓存和关注列表可留在当前用户目录。移动 EXE 前请关闭自启动，在新位置重新开启。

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

- **GPU**　每秒一次查询同时记录各显卡。图下方显示型号，多卡时点击切换。首次显示当前较忙的卡，之后优先使用上次选择。曲线和进程榜按该卡最忙引擎计算，应用组取组内最大进程读数。GPU 温度和功耗由 NVIDIA NVML 提供，以对应页面标注的型号为准。
- **网络**　选中网络页面或网络排序时启动 TCP/UDP 进程追踪，停止请求约 5 秒后释放。计入系统上报的本机通信，因此与网卡总流量可能不同。仅在内存汇总 PID、时间和字节数，不保存地址或报文。未追踪或丢失事件的区间留空。若权限不足，整机流量仍可查看。点击「授权采集」后，由 Windows 弹出授权提示。仅临时采集进程以管理员身份运行，主窗口和 MCP 权限不变。采集器通过本机临时连接发送汇总计数，离开网络监控约 5 秒后退出。取消授权不会中断整机监控。
- **内存和 I/O**　同名进程的工作集或 RSS 求和可能重复计算共享页。线程共享进程内存。Windows 的进程 I/O 包含非磁盘读写，Linux 读取 `/proc/<pid>/io`，macOS 使用 `proc_pid_rusage`。这些计数与物理磁盘吞吐量口径不同。

侧栏底部可切换简体中文和 English。齿轮设置提供浅色、深色、跟随系统和五套配色。登录自启动默认关闭，开启后仅对当前用户生效。

## 本机 MCP 接入

在设置中打开「MCP · AI 接入」，点击「复制配置」，把配置交给支持 Streamable HTTP 和自定义 Authorization 请求头的本机客户端。地址为 `http://127.0.0.1:18762/mcp`。配置含访问密钥，请勿发到聊天或提交仓库。首次默认关闭。开启后密钥保存在当前用户配置目录的 `ThreadsMonitor/mcp.key`，重启后沿用。关闭会停止监听并删除密钥，再开启需重新复制配置。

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
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./kubai-studio
.\bin\desktop\Mimo.exe
```

普通启动默认不开端口。仅开发预览时传入 `-port 18761`，访问[本机页面](http://127.0.0.1:18761/live.html)。该端口可以访问本机采样与设置，日常使用请省略。MCP 使用独立端口。

macOS 需 Xcode 命令行工具。Linux 需 GTK 4、WebKitGTK 6.0 和 X11 开发包。在目标系统运行 `go build -tags production -trimpath -o Mimo ./kubai-studio`。Ubuntu 24.04 如遇 `bwrap: setting up uid map: Permission denied`，参见[构建工作流](.github/workflows/release.yml)中针对固定应用路径的 AppArmor 配置。

手动运行工作流生成各平台测试包。推送 `v*` 标签才会在构建通过后创建 GitHub Release，附 SHA-256 校验文件。普通分支推送不会发布版本。

<details>
<summary>命令行采集、性能复测与工程文档</summary>

## 命令行快速开始

在 Windows x64 上使用 Go 1.26 或更新版本和 PowerShell 7。从仓库根目录执行：

```powershell
New-Item -ItemType Directory -Force .\bin | Out-Null
go build -trimpath -ldflags '-s -w' -o .\bin\ ./cmd/...
.\bin\threadsmonitor.exe -duration 15s -show
```

省略 `-duration` 会持续运行，按 Ctrl+C 停止。`-show` 会在退出前打印最近五分钟的最高值和该时刻的进程榜。默认只保留内存历史。两次采样之间启动又退出的进程可能漏过，首次采样用于建立基线。

运行测试和桌面接入示例：

```powershell
go test -count=1 ./...
go vet ./...
go run ./examples/backend
```

## 采集与桌面接入

- 采集器优先使用 Process V2 批量读取，启动时校验读数，必要时回退到标准 NT 快照。切换来源时重建基线。实现细节见[采样核心与 MyGo 接入](06-采样核心与MyGo接入.md)。
- `backend.Service` 提供快照、增量订阅、历史锁定、峰值查询和按需导出。托盘快窗和主窗口可以共享同一个采集实例。见[前端接入与示例](13-前端接入与Agent交接.md)。
- 各候选采集路径的取舍见[全进程 CPU 采集实测](09-全进程CPU采集实测.md)，窗口和托盘设计见[窗口设计记录](04-Magpie与窗口设计.md)，其他实验按编号保存在仓库根目录。

## 性能复测

[最近一轮半小时实测](12-三毫秒目标与滚动窗口复测.md)中，采集器平均消耗 **4.028 ms CPU/s**，私有驻留峰值 **3.75 MiB**。1,741 个滚动一分钟窗口中有 24 个超过 5 ms CPU/s，最差为 5.469 ms CPU/s。数据来自一台机器上的命令行版本，不能代表桌面版开销。

用同一套工具重跑：

```powershell
$run = Join-Path $PWD ('run-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
.\bin\threadsmonitor.exe -duration 30m -measure $run -verify .\bin\verifycoverage.exe
.\scripts\Summarize-Run.ps1 -Directory $run
```

测量输出为匿名计数。覆盖验证器临时通过本机管道接收 PID 集合，输出不会保存进程名或 PID 清单。仓库中的报告保留复测摘要与方法，原始逐秒记录按机器单独生成。

Windows 扩展采集器的对照测试可用 `$env:MIMO_COST='1'` 配合 `go test -v -count=1 -run '^TestLocalCost$' .`。结果只包含采集器。网络状态为 `denied` 时不能用该组估算追踪成本。

</details>

## 设计与致谢

- [Pranav @ThatsPranav 的 Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) 提供了线程选择器的分层展开、弯折引导线与悬停动效参考。
- Stella Peng [@abtste11a](https://x.com/abtste11a) 的 *Autumn Japan Travel Stack* 为托盘卡片的层级、上下预览和滚动切换提供了灵感。
- [@wibus_wee](https://x.com/wibus_wee) 分享的侧栏设计提供了分组和悬停参考。动态图标使用 [Kubai Icons](https://icons.kubai.design)，见 [MIT 许可](kubai-studio/Kubai-LICENSE.txt)。
- 深色界面的层次与色彩参考 Codex Windows 客户端。托盘与主窗口的分工参考 [Magpie](https://github.com/yetone/magpie) 和[项目设计记录](04-Magpie与窗口设计.md)。
- 桌面窗口使用 [Wails v3](https://github.com/wailsapp/wails)，见 [MIT 许可](kubai-studio/Wails-LICENSE.txt)。
- MCP 服务使用 [官方 Go SDK](https://github.com/modelcontextprotocol/go-sdk)。macOS 和 Linux 的系统指标使用 [gopsutil](https://github.com/shirou/gopsutil)。

早期[交互原型](frontend-demos/index.html)、[三套界面探索](frontend-demos/directions.html)和[硬件视图](frontend-demos/hardware-cutaway.html)均使用模拟数据。
