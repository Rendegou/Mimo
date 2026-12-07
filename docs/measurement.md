# Windows 采集与性能复测

[返回文档索引](README.md) · [桌面客户端](../README.md)

## 命令行快速开始

在 Windows x64 上使用 Go 1.26 或更新版本和 PowerShell 7。从仓库根目录执行：

```powershell
New-Item -ItemType Directory -Force .\bin | Out-Null
go build -trimpath -ldflags '-s -w' -o .\bin\ ./cmd/threadsmonitor ./cmd/verifycoverage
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

- 采集器优先使用 Process V2 批量读取，启动时校验读数，必要时回退到标准 NT 快照。切换来源时重建基线。实现细节见[采样核心与 MyGo 接入](research/06-采样核心与MyGo接入.md)。
- `backend.Service` 提供快照、增量订阅、历史锁定、峰值查询和按需导出。托盘快窗和主窗口可以共享同一个采集实例。见[前端接入与示例](research/13-前端接入与Agent交接.md)。
- 各候选采集路径的取舍见[全进程 CPU 采集实测](research/09-全进程CPU采集实测.md)，窗口和托盘设计见[窗口设计记录](research/04-Magpie与窗口设计.md)，其他实验见[文档索引](README.md)。

## 性能复测

[最近一轮半小时实测](research/12-三毫秒目标与滚动窗口复测.md)中，采集器平均消耗 **4.028 ms CPU/s**，私有驻留峰值 **3.75 MiB**。1,741 个滚动一分钟窗口中有 24 个超过 5 ms CPU/s，最差为 5.469 ms CPU/s。数据来自一台机器上的命令行版本，不能代表桌面版开销。

用同一套工具重跑：

```powershell
New-Item -ItemType Directory -Force .\.local\runs | Out-Null
$run = Join-Path $PWD ('.local/runs/run-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))
.\bin\threadsmonitor.exe -duration 30m -measure $run -verify .\bin\verifycoverage.exe
.\scripts\Summarize-Run.ps1 -Directory $run
```

测量输出为匿名计数。覆盖验证器临时通过本机管道接收 PID 集合，输出不会保存进程名或 PID 清单。仓库中的报告保留复测摘要与方法，原始逐秒记录按机器单独生成。

Windows 扩展采集器的对照测试只包含采集器。网络状态为 `denied` 时不能用该组估算追踪成本。

```powershell
$env:MIMO_COST = '1'
try { go test -v -count=1 -run '^TestLocalCost$' ./internal/monitor }
finally { Remove-Item Env:MIMO_COST }
```
