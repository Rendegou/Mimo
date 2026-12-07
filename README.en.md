<p align="center"><img src="cmd/mimo/web/mimo.png" width="80" alt="Mimo"></p>
<h1 align="center">Mimo</h1>
<p align="center"><a href="README.md">简体中文</a> · English</p>
<p align="center">Your computer just stuttered. Which process was busy?</p>
<p align="center"><a href="#get-started">Get started</a> · <a href="#replay-a-spike">Replay a spike</a> · <a href="#local-mcp-access">MCP</a> · <a href="#build-from-source">Build from source</a></p>

[![Desktop builds](https://github.com/Rendegou/Mimo/actions/workflows/release.yml/badge.svg?branch=main)](https://github.com/Rendegou/Mimo/actions/workflows/release.yml)

Mimo samples system activity once a second and keeps five minutes of charts and rankings in memory. Click a spike to see which processes and threads were busy at that second, even after usage has dropped.

![Mimo showing the processes active at a CPU peak](docs/mimo-dashboard.png)

*Sample data. At 10:22:55, CPU usage reached 84%. Code.exe accounted for 39.06% of total CPU capacity.*

## Windows tray cards

Click Mimo in the notification area, then scroll or use the arrow keys to browse Overview, CPU, Memory, GPU, Disk and Network. Click a preview to switch cards. Click the center card or press **Enter** to open the dashboard. **Esc** dismisses the cards.

<p align="center"><img src="docs/tray-overview.png" width="32%" alt="System overview and live CPU trend"> <img src="docs/tray-cpu.png" width="32%" alt="CPU usage and top processes"> <img src="docs/tray-gpu.png" width="32%" alt="GPU model, temperature and power"></p>

## Get started

Check [Releases](https://github.com/Rendegou/Mimo/releases) first. If no release is available, sign in to GitHub, open a successful [Desktop Release run](https://github.com/Rendegou/Mimo/actions/workflows/release.yml) and download your platform's package under **Artifacts**. Extract the archive. Test builds expire, so you can also [build from source](#build-from-source).

| Platform | Artifact | Launch |
| --- | --- | --- |
| Windows x64 | `Mimo-windows-amd64` | Keep `Mimo.exe` in a permanent folder and double-click it. Requires WebView2 Runtime. |
| macOS Apple Silicon / Intel | `Mimo-darwin-arm64` / `Mimo-darwin-amd64` | Extract the inner ZIP and open `Mimo.app`. Ad hoc signed, without Apple notarization. |
| Linux x64 | `Mimo-linux-amd64` | Extract the tar.gz and run `./Mimo` in a desktop session. Requires GTK 4 and WebKitGTK 6.0. |

**On Windows**, double-clicking `Mimo.exe` opens the dashboard. Closing the window keeps sampling active in the tray. Launch again to restore the same process and history. Right-click the tray icon to quit. Launch at login is off by default. When enabled it starts quietly in the tray, as does `Mimo.exe -background`. On macOS and Linux the dashboard opens directly and closing it quits Mimo.

**Upgrading from ThreadsMonitor**. Quit the old version from the tray first. Mimo migrates the legacy preferences, GPU selection and MCP key on first launch. On Windows, WebView data moves to `%APPDATA%\Mimo\WebView`, preserving the watch list. An existing Mimo configuration takes precedence. On first run, Mimo updates its previous Windows login entry to use background mode.

**In-app updates (Windows x64)**. Select **Check for updates** in Settings, then **Download update**. Mimo contacts this repository's GitHub Releases only on request and verifies the stable EXE's size, SHA-256 and architecture. Cancel or confirm a restart. Restarting clears the five-minute history and keeps settings and watches. The folder must be writable. The previous EXE remains alongside it as `.mimo-update-*.tmp.bak`. Verification relies on GitHub's digest without an independent code signature. Development builds can switch to a stable release. Stable builds only accept newer versions.

**Manual updates and removal**. Quit the portable Windows app and replace or delete the EXE. Disable launch at login before moving it, then enable it again at the new location. Before removing Mimo, switch off launch at login and MCP if enabled. Preferences, WebView cache and watch lists may remain in your user profile.

## Replay a spike

1. Select CPU and **5 min**, then click the mountain icon under the chart to find the peak. You can also drag across the chart and release to lock a specific second.
2. Read the process ranking for that second. Click the metric to change the sort key and the arrow to reverse the order. Filter by name, PID, TID or nonzero readings.
3. Switch to threads or click **＋** to expand an app into processes (PID) and threads (TID). Watching an app includes future processes with the same name. Individual PID and TID selections also check creation time.
4. Export JSON from the top right or click play to go live. Review process information before sharing exports. Exiting clears history. Where supported, Mimo compresses older rankings in batches and restores them on replay or export.

Rankings retain up to 15 entries. Filters apply to that list. Use **＋** to find other processes. Your watch list persists, but watch readings are recorded only during live viewing and cannot be backfilled. Processes shorter than one sample interval can be missed.

## Coverage

| Metric | Windows x64 | macOS / Linux |
| --- | --- | --- |
| CPU, process and thread rankings, memory | Yes | Subject to permissions |
| System disk and network rates | Yes | Yes |
| Process reads and writes | Includes non-disk I/O | Disk I/O where permitted |
| Per-process network rates | May require approval | Unavailable |
| Multiple GPUs and per-GPU rankings | Requires GPU Engine counters | Unavailable |
| Temperature and power | Hardware and driver dependent | Unavailable |

- **GPU**. One query samples all adapters each second. Click the model below the chart to switch. Mimo starts with the busiest adapter and remembers explicit choices. The Windows tray follows the dashboard selection and always shows live readings. A dash indicates missing matching sensors. Utilization uses the busiest engine. App groups show the highest process reading. NVIDIA NVML supplies temperature and power for the model shown on each sensor page.
- **Network**. Viewing or sorting by network activity starts per-process TCP/UDP tracing. It stops about five seconds after the last request. Local traffic can make totals differ from adapter counters. Mimo aggregates only PIDs, timestamps and byte counts in memory. It stores no addresses or packets. Missing intervals stay blank. System totals remain available if you decline elevation. Only the temporary Windows collector runs elevated and sends aggregate counts over a local connection. The dashboard and MCP retain their existing privileges.
- **Memory and I/O**. Summing working sets or RSS can count shared pages more than once. Threads share process memory. Windows counts non-disk I/O too. Linux reads `/proc/<pid>/io` and macOS uses `proc_pid_rusage`. Process counters can differ from physical disk throughput.

Switch between English and Simplified Chinese at the bottom of the sidebar. Settings offers light, dark and system appearance and five palettes. Launch at login is off by default and applies only to the current user.

### Rate units

Set disk and network units independently in Settings. **Auto** scales by 1024. For disk, choose KB/s, MB/s, KiB/s or MiB/s. For network, choose MB/s, MiB/s, Mbps or Gbps. The dashboard, process rankings and Windows tray share these preferences across restarts. Exports and MCP keep raw bytes per second.

Use Mbps to compare broadband plans and MB/s for file transfers. For example, 100 Mbps equals 12.5 MB/s or about 11.92 MiB/s.

## Local MCP access

Enable MCP in Settings and select **Copy configuration**. Use a local client that supports Streamable HTTP and custom Authorization headers at `http://127.0.0.1:18762/mcp`. The configuration contains a secret. Keep it out of chats and repositories. MCP starts disabled. Once enabled, the key persists under `Mimo/mcp.key` in your user configuration directory. Turning MCP off stops the listener and deletes the key. Copy a fresh configuration when re-enabling it.

- `mimo_snapshot` returns the latest sample and process and thread rankings.
- `mimo_peak` returns a peak frame. Choose `cpu`, `gpu`, `memory`, `download` or `upload` for `metric`. Optional `seconds` ranges from 1 to 300 and defaults to 300. Pass an adapter ID from the snapshot as `gpu` to select a GPU.

Both tools read existing samples only. They cannot start tracing or control processes. Responses include process names and PIDs. Your AI client may forward results to a cloud provider.

Try asking “When did CPU usage peak in the last three minutes? List the top three processes at that second and check for a sampling gap.” Concurrent activity alone cannot prove what caused a stutter.

## Build from source

See [go.mod](go.mod) for the Go version. Wails v3 embeds HTML, CSS and JavaScript in the binary. Building requires neither Node.js nor the Wails CLI. On Windows x64, run these commands from the repository root in PowerShell 7.

```powershell
go test -count=1 ./...
go vet ./...
New-Item -ItemType Directory -Force .\bin\desktop | Out-Null
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./cmd/mimo
.\bin\desktop\Mimo.exe
```

By default, no port opens on first launch. For development only, pass `-port 18761` and open the [local dashboard](http://127.0.0.1:18761/live.html). This grants access to samples and settings. MCP uses a separate port.

On macOS install Xcode Command Line Tools. On Linux install GTK 4, WebKitGTK 6.0 and X11 development packages. Run `go build -tags production -trimpath -o Mimo ./cmd/mimo` on the target platform. For Ubuntu 24.04 errors such as `bwrap: setting up uid map: Permission denied`, see the per-path AppArmor profile in the [build workflow](.github/workflows/release.yml).

Pushes to main, pull requests targeting main and manual workflow runs check and package desktop builds. Only a successful `v*` tag build publishes a GitHub Release with SHA-256 checksums.

## Repository map

- [Desktop](cmd/mimo) and [dashboard](cmd/mimo/web) contain the window, tray, settings, MCP and embedded UI.
- [Sampling core](internal/monitor) and [backend](backend) cover counters, history, attribution and subscriptions.
- [Documentation](docs/README.md) and [measurements](docs/measurement.md) cover CLI tools, benchmarks and prototypes.
- [Contributing](CONTRIBUTING.md) and [issue forms](https://github.com/Rendegou/Mimo/issues/new/choose) cover validation and bug reports.

## Contributors

- [Rendegou](https://github.com/Rendegou) · Project creator, product designer and maintainer
- [OpenAI Codex](https://openai.com/codex/) · AI-assisted development, testing and documentation

## Design and acknowledgments

- [Pranav's Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) inspired the thread picker's hierarchy, curved guides and hover effects.
- Stella Peng's [@abtste11a](https://x.com/abtste11a) *Autumn Japan Travel Stack* inspired the tray cards, adjacent previews and scroll interaction.
- [@wibus_wee](https://x.com/wibus_wee) shared the sidebar reference. Animated icons come from [Kubai Icons](https://icons.kubai.design) under the [MIT license](cmd/mimo/web/Kubai-LICENSE.txt).
- The Codex Windows client inspired the dark palette. [Magpie](https://github.com/yetone/magpie) informed the [tray and window design](docs/research/04-Magpie与窗口设计.md).
- [Wails v3](https://github.com/wailsapp/wails) provides the desktop window. See its [MIT license](cmd/mimo/web/Wails-LICENSE.txt).
- MCP uses the [official Go SDK](https://github.com/modelcontextprotocol/go-sdk). macOS and Linux metrics use [gopsutil](https://github.com/shirou/gopsutil).

The [early prototype](docs/prototypes/concepts/index.html), [three design studies](docs/prototypes/concepts/directions.html) and [hardware view](docs/prototypes/concepts/hardware-cutaway.html) use simulated data.
