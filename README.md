# Mimo · ThreadsMonitor

Mimo 是 ThreadsMonitor 的桌面客户端，面向 Windows x64、macOS（Apple Silicon 和 Intel）及 Linux x64，支持系统监控和回放。Go 采集器每秒采样，最近五分钟保存在内存中。Wails v3 主窗口和前端资源随 Go 程序一起打包。

## 桌面客户端

**Windows** 从 [Releases](https://github.com/Rendegou/threadsmonitor/releases) 下载 `Mimo.exe`，需要 Windows WebView2 Runtime。运行后单击通知区域图标，滚轮切换总览、CPU、内存、GPU、磁盘和网络，点击中间卡片打开仪表盘。关窗后继续采样，右键托盘可退出。

**macOS 和 Linux** 启动后直接显示仪表盘，使用系统窗口栏，关闭窗口退出。macOS 解压对应架构的 ZIP 后打开 Mimo.app，构建产物仅作临时签名，未经 Apple 公证。Linux 解压 tar.gz 后运行 `./Mimo`，需要 GTK 4、WebKitGTK 6.0 和图形会话。托盘菜单是否可见取决于桌面环境。Ubuntu 24.04 若出现 `bwrap: setting up uid map: Permission denied`，需要为固定安装路径配置允许 `userns` 的 AppArmor 规则，见工作流中仅针对 Mimo 的示例。

两端通过 [gopsutil](https://github.com/shirou/gopsutil) 读取系统 CPU、内存、磁盘和网络计数器，通过 Linux procfs 或 macOS libproc 读取进程和线程。系统权限可能限制可见范围，macOS 使用 XNU 的线程 ID 查询，系统拒绝时仍可关注进程。GPU、温度、功耗、进程图标和滚轮托盘卡片目前仅支持 Windows。

- 选择资源、表盘和时间范围，拖动时间轴回看进程、线程、内存排名和采样质量。桌面热榜最多显示 15 项。点击加号按应用、进程（PID）或线程（TID）逐级选择，支持搜索和多选。应用按同名映像聚合，PID 和 TID 绑定创建时间。关注列表保存在当前客户端，已退出的实例保留到手动移除。关注数据只在客户端实时查看期间记录，历史缺失处显示横线。
- 点击列表右侧的指标名称选择榜单，旁边的箭头切换升降序。进程可按 CPU、驻留内存、线程数排名，Windows 还支持按进程 I/O 读取和写入速率排名（包含非磁盘 I/O）。名称、PID、TID 等字段只对当前列表排序。线程数在 macOS 和 Linux 上只统计能读取的线程。筛选按钮可按名称、PID、TID 和非零读数过滤当前榜单。加号可在全部可见进程中查找。曲线悬停停稳后预览对应样本，点击锁定。
- Windows 进程榜与关注列表支持 GPU、网络下载和上传。选中对应资源或排序字段时采集，停止请求约 5 秒后释放；未采集的历史区间不会补零。GPU 按 Windows GPU Engine 的进程最忙引擎取值，应用组取组内最大值。顶部 NVIDIA 整卡读数与多显卡进程榜的统计口径不同。
- 网络按 Microsoft-Windows-Kernel-Network 的 TCP/UDP 事件统计进程收发字节，包含本机通信，与网卡吞吐量不同。只在内存聚合 PID、时间和字节数，不保存地址或报文。若 Windows 拒绝访问，请从托盘退出后以管理员身份运行 Mimo；程序不自动提权。事件丢失的区间显示缺口。macOS、Linux 目前只提供整机网络数据。
- 本机开销对照可在 PowerShell 中设置 `$env:MIMO_COST='1'` 后执行 `go test -v -count=1 -run '^TestLocalCost选择内存可查看工作集或 RSS，同名应用按进程求和，可能重复计算共享页。单个线程共享进程内存，不单独归属。除上述联动指标外，关注列表默认显示 CPU，可手动选择其他指标，列头注明单位。关注中的 CPU 和内存条形以整机容量为基准，线程数和 I/O 条形以当前最大值为基准。
- 温度与功耗依赖驱动和硬件支持，不可用时显示横线。JSON 导出包含本机进程信息，分享前请检查。
- 点击侧栏齿轮打开设置。外观可跟随系统，或固定浅色和深色，五套配色即时生效并保存在当前 WebView。开机自启动默认关闭，主动开启后按当前用户登录启动（Windows Run、macOS LaunchAgent、Linux XDG Autostart）。移动安装位置后请重新开启。
- 左下角切换简体中文和 English，选择保存在系统用户配置目录下的 `ThreadsMonitor/language`。演示原型保留原语言。
- 默认不开放网络端口。仅在开发预览时用 `-port 18761` 启用 [本机页面](http://127.0.0.1:18761/live.html)。

### 构建和发布

Windows 使用 PowerShell 7 和 Go 1.26 或更新版本，无需 Node.js 或单独安装 Wails CLI。

```powershell
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./kubai-studio
.\bin\desktop\Mimo.exe
```

macOS 安装 Xcode 命令行工具，Linux 安装 GTK 4、WebKitGTK 6.0 和 X11 开发包。在目标系统执行 `go build -tags production -trimpath -o Mimo ./kubai-studio`。完整打包步骤见工作流。

在 [Desktop Release](https://github.com/Rendegou/threadsmonitor/actions/workflows/release.yml) 手动运行可下载测试构件。推送 `v*` 标签时，测试、静态检查与编译通过后才会创建 GitHub Release，提供 Windows EXE、macOS 应用包、Linux 压缩包、SHA-256 校验和及许可声明。

### 设计与实现参考

- [Pranav @ThatsPranav 的 Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) 提供了线程选择器的分层展开、弯折引导线与悬停动效参考。

- Stella Peng [@abtste11a](https://x.com/abtste11a) 的 *Autumn Japan Travel Stack* 为托盘卡片的层级、上下预览和滚动切换提供了灵感。
- [@wibus_wee](https://x.com/wibus_wee) 分享的侧栏设计提供了分组和悬停参考。动态图标使用 [Kubai Icons](https://icons.kubai.design)，见 [MIT 许可](kubai-studio/Kubai-LICENSE.txt)。
- 深色界面的层次与色彩参考 Codex Windows 客户端。托盘与主窗口的分工参考 [Magpie](https://github.com/yetone/magpie) 和[项目设计记录](04-Magpie与窗口设计.md)。
- 桌面窗口使用 [Wails v3](https://github.com/wailsapp/wails)，见 [MIT 许可](kubai-studio/Wails-LICENSE.txt)。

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

## 界面原型

| 原型 | 打开后能做什么 |
| --- | --- |
| [热力回放与托盘快查](frontend-demos/index.html) | 点热点逐秒放大，追踪进程、对照两个时刻，或展开托盘的五秒区间 |
| [三套整机监控界面](frontend-demos/directions.html) | 比较进程诊断、三层资源路径和 CPU/GPU 双轨回放 |
| [拟物整机剖面](frontend-demos/hardware-cutaway.html) | 点选主板上的 CPU/GPU、系统分组和应用图标 |

双击本地 HTML 即可体验，无需 Node.js 或本地服务。

![进程诊断、资源路径和峰值回放](frontend-demos/directions-preview.png)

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

测量输出为匿名计数。覆盖验证器临时通过本机管道接收 PID 集合，输出不会保存进程名或 PID 清单。仓库中的报告保留复测摘要与方法，原始逐秒记录按机器单独生成。 .`。结果仅覆盖扩展采集器，网络状态为 denied 时不代表正常追踪开销。
- 关注应用和 PID 时，选择内存可查看工作集或 RSS，同名应用按进程求和，可能重复计算共享页。单个线程共享进程内存，不单独归属。其他整机指标下的关注列表默认显示 CPU，可手动选择其他指标，列头注明单位。关注中的 CPU 和内存条形以整机容量为基准，线程数和 I/O 条形以当前最大值为基准。
- 温度与功耗依赖驱动和硬件支持，不可用时显示横线。JSON 导出包含本机进程信息，分享前请检查。
- 点击侧栏齿轮打开设置。外观可跟随系统，或固定浅色和深色，五套配色即时生效并保存在当前 WebView。开机自启动默认关闭，主动开启后按当前用户登录启动（Windows Run、macOS LaunchAgent、Linux XDG Autostart）。移动安装位置后请重新开启。
- 左下角切换简体中文和 English，选择保存在系统用户配置目录下的 `ThreadsMonitor/language`。演示原型保留原语言。
- 默认不开放网络端口。仅在开发预览时用 `-port 18761` 启用 [本机页面](http://127.0.0.1:18761/live.html)。

### 构建和发布

Windows 使用 PowerShell 7 和 Go 1.26 或更新版本，无需 Node.js 或单独安装 Wails CLI。

```powershell
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./kubai-studio
.\bin\desktop\Mimo.exe
```

macOS 安装 Xcode 命令行工具，Linux 安装 GTK 4、WebKitGTK 6.0 和 X11 开发包。在目标系统执行 `go build -tags production -trimpath -o Mimo ./kubai-studio`。完整打包步骤见工作流。

在 [Desktop Release](https://github.com/Rendegou/threadsmonitor/actions/workflows/release.yml) 手动运行可下载测试构件。推送 `v*` 标签时，测试、静态检查与编译通过后才会创建 GitHub Release，提供 Windows EXE、macOS 应用包、Linux 压缩包、SHA-256 校验和及许可声明。

### 设计与实现参考

- [Pranav @ThatsPranav 的 Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) 提供了线程选择器的分层展开、弯折引导线与悬停动效参考。

- Stella Peng [@abtste11a](https://x.com/abtste11a) 的 *Autumn Japan Travel Stack* 为托盘卡片的层级、上下预览和滚动切换提供了灵感。
- [@wibus_wee](https://x.com/wibus_wee) 分享的侧栏设计提供了分组和悬停参考。动态图标使用 [Kubai Icons](https://icons.kubai.design)，见 [MIT 许可](kubai-studio/Kubai-LICENSE.txt)。
- 深色界面的层次与色彩参考 Codex Windows 客户端。托盘与主窗口的分工参考 [Magpie](https://github.com/yetone/magpie) 和[项目设计记录](04-Magpie与窗口设计.md)。
- 桌面窗口使用 [Wails v3](https://github.com/wailsapp/wails)，见 [MIT 许可](kubai-studio/Wails-LICENSE.txt)。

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

## 界面原型

| 原型 | 打开后能做什么 |
| --- | --- |
| [热力回放与托盘快查](frontend-demos/index.html) | 点热点逐秒放大，追踪进程、对照两个时刻，或展开托盘的五秒区间 |
| [三套整机监控界面](frontend-demos/directions.html) | 比较进程诊断、三层资源路径和 CPU/GPU 双轨回放 |
| [拟物整机剖面](frontend-demos/hardware-cutaway.html) | 点选主板上的 CPU/GPU、系统分组和应用图标 |

双击本地 HTML 即可体验，无需 Node.js 或本地服务。

![进程诊断、资源路径和峰值回放](frontend-demos/directions-preview.png)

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
