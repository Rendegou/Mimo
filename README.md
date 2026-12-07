# ThreadsMonitor

ThreadsMonitor 是 Windows x64 上的系统监控和回放工具。Go 采集器每秒采样，最近五分钟保存在内存中。Wails v3 主窗口、原生托盘卡片和前端资源编译进同一个 EXE。

## 桌面客户端

从 [Releases](https://github.com/Rendegou/threadsmonitor/releases) 下载 `ThreadsMonitor.exe`，需要 Windows WebView2 Runtime。运行后单击通知区域图标，滚轮切换总览、CPU、内存、GPU、磁盘和网络，点击中间卡片打开仪表盘。关窗后继续采样，右键托盘可退出。

- 选择资源、表盘和时间范围，拖动时间轴回看进程、线程、内存排名和采样质量。全部线程使用最新快照，可按名称、PID 或 TID 搜索。
- 温度与功耗依赖驱动和硬件支持，不可用时显示横线。JSON 导出包含本机进程信息，分享前请检查。
- 左下角切换简体中文和 English，选择保存在 `%APPDATA%\ThreadsMonitor\language`。演示原型保留原语言。
- 默认不开放网络端口。仅在开发预览时用 `-port 18761` 启用 [本机页面](http://127.0.0.1:18761/live.html)。

### 构建和发布

使用 PowerShell 7 和 Go 1.26 或更新版本，无需 Node.js 或单独安装 Wails CLI。

```powershell
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\ThreadsMonitor.exe ./kubai-studio
.\bin\desktop\ThreadsMonitor.exe
```

在 [Windows Release](https://github.com/Rendegou/threadsmonitor/actions/workflows/release.yml) 手动运行可下载测试构件。推送 `v*` 标签时，测试、静态检查与编译通过后才会创建 GitHub Release，提供单文件 EXE、SHA-256 校验和及许可声明。

### 设计与实现参考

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
