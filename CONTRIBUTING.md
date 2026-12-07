# 参与 Mimo 开发

先看[项目导航](docs/README.md)。仓库和桌面应用均名为 Mimo。Go 模块为 `github.com/Rendegou/Mimo`，旧项目请将 `threadsmonitor` 和 `threadsmonitor/backend` 分别替换为 `github.com/Rendegou/Mimo` 和 `github.com/Rendegou/Mimo/backend`。

## 本地验证

Windows x64 使用 PowerShell 7 和 [go.mod](go.mod) 指定的 Go 工具链。以下命令在仓库根目录运行。历史回放测试需要 Node.js 22 或更高版本，无需 npm 安装依赖。

```powershell
go mod verify
go vet ./...
go test -count=1 ./...
node --test scripts/history.test.cjs scripts/paths.test.cjs
go run ./cmd/mimo -port 18761
```

开发预览打开 [live.html](http://127.0.0.1:18761/live.html)。端口仅供本机调试，可访问采样与设置。验证后从托盘退出。生产构建见[首页](README.md#从源码构建)。

- **采集改动** 请覆盖 PID 复用、首次基线、读数缺失和时间间隔。性能数据注明系统、测量时长、采集范围及窗口状态，参见[复测方法](docs/measurement.md)。
- **界面改动** 关注深浅色、中英文、暂停回放和无数据状态。嵌入资源在 [web](cmd/mimo/web)，动态英文词条在 [en.json](cmd/mimo/en.json)。改图标后运行 `./scripts/Build-Icon.ps1` 同步 PNG、ICO 和 Windows 资源。
- **平台改动** Windows 原生网络验证会访问 GitHub 并需要 ETW 权限，常规测试默认跳过。平台原生检查与桌面构建见 [Actions](.github/workflows/release.yml)。

## 提交前

说明改动解决的问题、实际运行的测试和未验证的平台。截图请遮盖用户名、进程名和私人路径。不要提交 MCP 配置、令牌、原始采样或构建产物。测量目录使用 `.local/runs/`，程序构建到 `bin/`。

第三方图标和窗口框架的许可声明随包保留，参考来源见[设计与致谢](README.md#设计与致谢)。
