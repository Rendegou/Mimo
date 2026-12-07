# Mimo 文档索引

[使用与下载](../README.md) · [开发与验证](../CONTRIBUTING.md) · [命令行与性能复测](measurement.md)

## 代码从哪里读起

1. [桌面入口](../cmd/mimo/main.go) 启动一个 Dashboard，窗口、托盘和只读 MCP 共用已有采样。
2. [Windows 后端](../backend/resources_windows_amd64.go) 将扩展读数和 CPU 帧按序号配对。[macOS 与 Linux 后端](../backend/dashboard_unix.go) 生成相同的[帧结构](../backend/types.go)。
3. [仪表盘](../cmd/mimo/web/live.js) 读取新增帧，按选中时刻同步曲线和榜单。[历史压缩](../cmd/mimo/web/history.js) 保留近期读数，按需解压更早的榜单。
4. [MCP 工具](../cmd/mimo/mcp.go) 只读现有帧。密钥、JSON 快照和本机测量记录请留在仓库外或忽略目录中。

## 离线原型

下载完整源码后双击 HTML 即可预览。原型使用模拟数据，部分样式和图标与正式界面共享。正式客户端不打包这些演示页面。

| 方向 | 入口 |
| --- | --- |
| 早期探索 | [热力回放](prototypes/concepts/index.html) · [三种布局](prototypes/concepts/directions.html) · [硬件视图](prototypes/concepts/hardware-cutaway.html) |
| 仪表盘迭代 | [总览](prototypes/studio/index.html) · [进程对比](prototypes/studio/compare.html) · [峰值回放](prototypes/studio/replay.html) · [融合版](prototypes/studio/fusion.html) |

## 研究与历史测量

下列文档按原编号保留。早期的架构候选、性能数字和待办反映当时版本。当前构建入口与平台支持以[项目首页](../README.md)为准。

### 方案与设计

- [01-A-常驻轻量版](research/01-A-常驻轻量版.md)
- [02-B-批量快照版](research/02-B-批量快照版.md)
- [03-C-独立查看器版](research/03-C-独立查看器版.md)
- [04-Magpie与窗口设计](research/04-Magpie与窗口设计.md)
- [05-开源项目对照](research/05-开源项目对照.md)
- [06-采样核心与MyGo接入](research/06-采样核心与MyGo接入.md)

### 实验与接口

- [07-本机测量与验收](research/07-本机测量与验收.md)
- [08-D-短时调度追踪版](research/08-D-短时调度追踪版.md)
- [09-全进程CPU采集实测](research/09-全进程CPU采集实测.md)
- [10-采集核心半小时实测](research/10-采集核心半小时实测.md)
- [11-内核态热点与批量采集优化](research/11-内核态热点与批量采集优化.md)
- [12-三毫秒目标与滚动窗口复测](research/12-三毫秒目标与滚动窗口复测.md)
- [13-前端接入与Agent交接](research/13-前端接入与Agent交接.md)
