# ThreadsMonitor

ThreadsMonitor 是一个面向 Windows x64 的 CPU 回放工具。它每秒记录整机 CPU 占用和占用最高的五个可比较进程，在内存里保留最近五分钟。发生短时卡顿后，可以回看当时的采样和进程榜。

目前可运行的是 Go 采集核心、命令行程序、覆盖验证器和桌面接入包。HTML 原型使用模拟数据，可离线体验。MyGo 桌面客户端、GPU 采集和系统分组归因仍处于设计阶段。

## 快速开始

在 Windows x64 上使用 Go 1.25 或更新版本和 PowerShell 7。从仓库根目录执行：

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
