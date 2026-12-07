# 13 · ThreadsMonitor 前端接入与 Agent 交接

2026-12-05 · Windows x64 · 交付范围为 Go 后端和可运行示例

**前端只需导入 `threadsmonitor/backend`。** 应用启动时创建一个 `*backend.Service`，托盘快窗与主窗共享它。界面可以随时销毁，最近五分钟数据由采样器持有。当前采用同一 Go 进程，应用内直接调用，无 HTTP、端口、IPC、数据库或常驻前端定时器。旧的命令行程序仍可用于独立测试，桌面应用无需额外启动它。

## 给前端 Agent 的任务说明

> 请在项目根目录 接手 Windows x64 的 MyGo 原生前端。先读本文，执行 `go run ./examples/backend`，再读 [04 的快窗、主窗与定位设计](04-Magpie与窗口设计.md) 和 [06 的 MyGo 接入参考](06-采样核心与MyGo接入.md)。数据接口以本文和 `backend` 包为准。建议新增 `cmd/desktop` 作为桌面入口，保留现有命令行和验收工具。先做静态托盘、左键快窗、右键退出，再做点选峰值、锁定时间、带选中记录打开主窗、回到实时和按需导出。窗口不可见时取消订阅、释放视图和绘图资源。不要另开采样器，不要轮询系统进程，不要改 1 Hz、采集源、覆盖范围或历史长度。交付时实际验证 Windows 托盘输入、隐藏后继续采样、跨窗选中一致、退出无残留，并分开报告纯后台与打开窗口后的 CPU、私有驻留内存。

## 1. 先跑通接线

在项目根目录 用 PowerShell 7 执行。后端只用标准库，根模块为 `threadsmonitor`，最低 Go 1.25。项目尚未加入 MyGo 依赖。前期调研的 MyGo v0.11.1 使用 Go 1.27.3，前端选择版本时一并确认工具链。

```powershell
go run ./examples/backend
go test -count=1 ./...
go vet ./...
go doc threadsmonitor/backend.Service
go doc threadsmonitor/backend.View
```

[可运行示例](../../examples/backend/main_windows_amd64.go) 在约三秒内完成启动、订阅、增量读取、冻结、关闭面板、按序号找回最高点和退出。只打印统计摘要。示例的十秒超时和三帧退出只用于演示，正式应用传入应用生命周期的上下文。

| 实现位置 | 负责内容 |
| --- | --- |
| [服务与订阅](../../backend/service_windows_amd64.go) | 启动、状态、合并通知、取消、停止 |
| [前端数据和查询](../../backend/view_windows_amd64.go) | 快照、增量更新、榜单、百分比、历史选择、峰值、导出 |
| [生命周期测试](../../backend/service_windows_amd64_test.go) | 真实采样、慢读者、并发取消、无订阅时的分配检查 |
| [视图测试](../../backend/view_windows_amd64_test.go) | 数据有效性、过期、冻结、峰值与导出边界 |

## 2. 服务和窗口各自的生命周期

| 时机 | 调用 | 行为 |
| --- | --- | --- |
| 应用启动一次 | `svc, err := backend.Start(appCtx)` | 在后台协程做初始化和自检，调用者等到基线就绪才返回。别阻塞 UI 线程。失败时处理 err，成功后仍可能有非致命回退提示 |
| 第一个窗口可见 | `changes, stop := svc.Watch()`，再 `live := svc.Snapshot()` | 先订阅避免漏掉启动间隙的更新。无历史时 `live.Samples` 为空，显示「正在建立基线」 |
| 有更新 | `svc.Refresh(&live)` | 消费通知后在视图所属线程执行。按末序号补齐新帧、删除已过期帧。如果落后超过整环则自动替换，换服务自动清空旧会话。重复刷新无重复数据 |
| 面板或主窗选中 | `frozen := live.Clone()` | 克隆一次，保存 `frozen.Session` 和选中帧 `Sequence`。锁定曲线和榜单，最新读数仍从 live 取 |
| 进入主窗 | `frozen.Find(session, seq)` | 把固定视图与选择一起传过去。若 `live.Find(session, seq)` 已失败，标记「已超出实时范围」。会话切换应重置选择 |
| 回到实时 | `frozen = backend.View{}` | 释放固定视图，显示 live 最新帧 |
| 最后一个窗口隐藏 | `stop()`，释放 live 和 frozen | 结束 UI 监听和绘制。采样继续运行。再次打开时重新订阅和读快照 |
| 退出监控 | `svc.Close()` 或取消 appCtx 后等待 `<-svc.Done()` | Close 可重复调用并等待原生采集退出。结束后仍可读取持有的历史。应用退出后内存历史消失 |

**线程规则。** Service 可并发调用。View 由一个线程持有，`Refresh` 会原地更新它。只读使用 `Samples` 和 `Top`，普通赋值会共享切片。后台导出、独立回放或跨线程移交前使用 `Clone()`。如快窗和主窗同时可见，推荐共享一份实时视图和一个订阅。也支持各自创建订阅，共用同一 Service。

**通知规则。** `changes` 是容量 1 的变化提示，慢窗口不会阻塞采样。用 `for range changes` 接收，关闭后退出。`stop()` 幂等，只影响当前订阅。UI 线程不能阻塞在接收循环里。接收协程只投递刷新请求，主线程里确认窗口仍在、调用 Refresh 并局部重绘。每次打开分配新的窗口代号，隐藏时使其失效。最多保留一次待处理的主线程任务，在读取前清除待处理标志，防止旧任务改到重开的窗口或漏掉刷新期间的新通知。

## 3. 字段与显示口径

| 内容 | 前端读取 | 处理方式 |
| --- | --- | --- |
| 实时状态 | `svc.Status()` | `Running`、`Source`、`Session`、`Sequence`。`StartupWarning` 是初始化提示，`SampleWarning` 仅对应当前序号，`Failure` 是异常终止原因。状态与快照独立读取，只有会话和序号都相同才把提示绑定到帧 |
| 实时曲线 | `live.Samples`、`live.Latest()` | 最多 300 帧，按序号递增。Latest 返回 (Sample, bool)，false 表示还没有区间。以 `ElapsedNS` 排布相对时间，以 `time.UnixMilli(s.UnixMS).Local()` 显示区间终点，`IntervalNS` 为实测跨度 |
| 整机 CPU | `s.Host.Valid`、`s.Host.Value` | Value 已是百分数，8.5 表示 8.5%。Valid 为 false 时断线并显示占位符。有效的 0% 需要正常显示 |
| 峰值 | `v.Highest()`、`v.Peaks()` | 最高值包含端点，并列取最近一帧。Peaks 只列左右都有有效对照的局部峰，等高平台合并，按 CPU 降序、时间从近到远排列。`StartUnixMS` 到 `Summit.UnixMS` 是峰顶区间，点击选择 `Summit.Sequence` |
| 当时的进程榜 | `s.RankingValid`、`s.Top` | 最多 5 行。有效空榜表示可比进程无正增量。无效时提示缺测或正在建基线。紧凑布局按现有行数最多显示前三项 |
| 进程身份 | `v.Session`、`s.Source`、`p.PID`、`p.Created` | 四者一起判断。Created 是来源内的不透明标记，不转日期。PID 可复用，V2 名称可能省略 .exe。`MissingName` 时用 PID，`TruncatedName` 时加省略提示。历史名称以当时保存的内容为准 |
| 进程 CPU | `p.CPU`、`p.CPUTimeNS` | 百分比同样以整机容量为分母。整机计数失效时进程差分仍可能有效，此时仅展示 CPU 时间，`CPU.Valid` 为 false。未入榜的进程不能推定为 0% |
| 榜单合计 | `s.TopTotal`、`s.Accounted`、`s.Unexplained` | 分别为前五合计、所有可比进程合计、整机占比减去所有可比进程占比。三项均带 Valid。差值可能因计时偏差为负，不能当成漏采率 |
| 采集质量 | `Processes`、`Compared`、`New`、`Invalid`、`Threads` | 当前枚举的非空闲进程、可差分数、新建基线数、计数回退数、线程数。Compared / Processes 反映本轮可比比例，无法证明独立覆盖率 |
| 诊断 | `Baseline`、`Gap`、`SystemUnavailable`、`ProcessesUnavailable`、`Skipped`、`CaptureUS` | 标记可同时存在。整机和榜单分别看 Valid 和 RankingValid。Skipped 为跳过的节拍，CaptureUS 是采集墙钟微秒，不能用它推算后台 CPU |

`Session` 只在同一次应用运行中区分采集会话。历史选择不跨应用重启复用。当前的实际来源名称为 `pcw-v2`、`perflib-v2`、`nt5`，来源切换会重建基线。

## 4. 导出和隐私

只在用户主动选择「导出当前快照」后调用 `view.WriteJSON(w)`。回放锁定时导出固定视图，实时模式先克隆当前视图。由前端选择路径、打开和关闭文件、处理写入和关闭错误。后端不会自动建文件或上传。

JSON 根字段是 `Version`（当前 1）、`Session`、`Samples`，字段大小写与 Go 一致。`Created` 以十进制字符串输出，避免丢失整数精度。数据含历史进程名和 PID，导出前要提示。匿名性能测量 CSV 与此文件用途不同。

## 5. 联调验收

- 刚启动显示等待。等三秒后查看快窗，最新值、最高值、峰值时间和同一秒的 Top 5 可对应。
- 选中峰值，观察实时读数继续更新，历史曲线和榜单保持不动。打开主窗后仍选中同一帧。超过五分钟给出过期提示，返回实时恢复最新数据。
- 模拟慢读者、关闭重开窗口、服务重新启动，不得串会话或重复追加。关闭所有窗口后不再更新 UI，重新打开能看到隐藏时段的数据。
- 用户显式导出后核对文件里的会话、序号和正在查看的视图。取消保存无需写文件。
- 实机检查隐藏图标区、Esc、失焦、右键、DPI 和多屏。区分后台未开窗、打开后再隐藏、持续可见三种资源数据。

本次已用真实 Windows 采样器验证接口和无界面示例。窗口行为、MyGo 构建与桌面端资源占用留给前端联调。此前的[半小时实测](12-三毫秒目标与滚动窗口复测.md)仅适用于原命令行采集版本。
