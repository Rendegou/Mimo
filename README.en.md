<p align="center"><img src="cmd/mimo/web/mimo.png" width="80" alt="Mimo"></p>
<h1 align="center">Mimo</h1>
<p align="center"><a href="README.md">简体中文</a> · English</p>
<p align="center"><strong>Your computer just stuttered. Which process was busy?</strong></p>
<p align="center"><a href="#get-started">Get started</a> · <a href="#replay-a-spike">Replay a spike</a> · <a href="#coverage">Coverage</a> · <a href="#local-mcp-access">MCP</a> · <a href="#build-from-source">Build from source</a></p>

<p align="center">
  <a href="https://github.com/Rendegou/Mimo/actions/workflows/release.yml"><img src="https://github.com/Rendegou/Mimo/actions/workflows/release.yml/badge.svg?branch=main" alt="Desktop builds"></a>
  <a href="https://github.com/Rendegou/Mimo/releases"><img src="https://img.shields.io/github/v/release/Rendegou/Mimo?display_name=tag" alt="Latest release"></a>
</p>

By the time you open Task Manager, the stutter is already gone. **Mimo** samples system activity once a second and keeps up to **30 minutes** of charts and process/thread rankings in memory with zero continuous disk writes. Even after usage drops, you can jump back to any spike to inspect the exact processes, threads and command lines involved.

- **Per-second spike replay** — Click orange peak markers directly on the chart, pick from the notable peaks menu, or scrub the timeline to lock any second while live sampling keeps running in the background.
- **Threads, paths and command lines** — Inspect synchronized rankings across CPU, GPU, memory, disk I/O and network. Click any process row to view its live status, executable path and command line, or reveal it in Explorer (read-only).
- **Lightweight tray + local read-only MCP** — Windows tray cards are drawn with native GDI and closing the dashboard releases the WebView. Optional local MCP lets AI assistants inspect recent spikes.

![Mimo showing the processes active at a CPU peak](docs/mimo-dashboard.png)

*Sample data. At 10:22:55, CPU usage reached 84%. Code.exe accounted for 39.06% of total CPU capacity.*

## Windows tray cards

Click Mimo in the notification area, then scroll or use the arrow keys to browse Overview, CPU, Memory, GPU, Disk and Network. Click a preview to switch cards, click the center card or press **Enter** to open the dashboard, and press **Esc** to dismiss.

<p align="center"><img src="docs/tray-overview.png" width="32%" alt="System overview and live CPU trend"> <img src="docs/tray-cpu.png" width="32%" alt="CPU usage and top processes"> <img src="docs/tray-gpu.png" width="32%" alt="GPU model, temperature and power"></p>

## Get started

Download the latest build from [Releases](https://github.com/Rendegou/Mimo/releases) (or grab the newest artifact from a [Desktop Release run](https://github.com/Rendegou/Mimo/actions/workflows/release.yml), or [build from source](#build-from-source)). Windows Scoop and Winget manifest templates live under `packaging/`.

| Platform | Package | Launch |
| --- | --- | --- |
| Windows x64 (primary) | `Mimo.exe` | Keep in a permanent folder and double-click. Portable, requires WebView2 Runtime |
| macOS Apple Silicon / Intel | `Mimo-darwin-arm64.zip` / `Mimo-darwin-amd64.zip` | Extract and open `Mimo.app`. Ad hoc signed, without Apple notarization |
| Linux x64 | `Mimo-linux-amd64.tar.gz` | Extract and run `./Mimo` in a desktop session. Requires GTK 4 and WebKitGTK 6.0 |

**Background sampling on Windows**: closing the dashboard keeps sampling active in the tray; launching `Mimo.exe` again restores the same instance and history. Right-click the tray icon to quit. Launch at login is off by default and starts quietly in the tray when enabled (or run `Mimo.exe -background`). On macOS and Linux, closing the window quits Mimo.

<details>
<summary>In-app updates, legacy migration and removal</summary>

- **In-app updates (Windows x64)**: open Settings and click **Check for updates** → **Download update**. Mimo contacts GitHub Releases only on demand and verifies size, SHA-256 and architecture (without an independent code signature). Confirming restart clears in-memory history while preserving settings and watches. The folder must be writable; the previous EXE is kept as `.mimo-update-*.tmp.bak`.
- **Upgrading from ThreadsMonitor**: quit the legacy build from the tray first. Mimo migrates language, unit, GPU, MCP key and WebView watch list data (stored in `%APPDATA%\Mimo\WebView`) on first launch and updates the Windows login item to background mode.
- **Manual updates and removal**: quit Mimo and replace or delete `Mimo.exe`. Turn off launch at login and MCP in Settings before moving or removing the binary.

</details>

## Replay a spike

1. **Find the moment** — Pick a time span (1 / 5 / 15 / 30 min), click an orange peak marker on the chart, open the peak list next to the mountain icon, or scrub the timeline to lock any second. Live sampling continues while locked, and sidebar sparklines with a synchronized hairline let you spot correlated spikes across resources at a glance.
2. **Find the process** — Read the synchronized ranking below. Click the metric to change the sort key, click the arrow to reverse order, or filter by name, PID, TID or nonzero readings.
3. **Inspect command lines and threads** — Click a process row to check its live status, executable path and command line, copy them, or reveal the executable in its folder. Switch to **Threads** or click **＋** to watch an entire app, specific PID or TID (checked against creation time).
4. **Keep the snapshot** — Export the current time span as JSON from the top right or click play to resume live view. Supported browsers gzip-compress older ranking batches and restore them on demand during replay or export. Review process names before sharing exports.

Rankings keep up to 15 entries per frame; filters apply to the visible list. Use **＋** to watch processes outside the top 15. Watch history records only while running, exiting clears in-memory history, and processes shorter than the 1-second interval can be missed.

## Coverage

| Metric | Windows x64 | macOS / Linux |
| --- | --- | --- |
| CPU, process & thread rankings, memory | Yes | Subject to permissions |
| Process path & command line (read-only) | Yes (subject to permissions) | Supported or gracefully degraded |
| System disk and network rates | Yes | Yes |
| Process read/write rates | Process I/O (includes non-disk I/O) | Disk I/O where permitted |
| Per-process network rates | Yes, on-demand elevation | Unavailable |
| Multi-GPU utilization & per-GPU rankings | Requires GPU Engine counters | Unavailable |
| Temperature and power | Hardware/driver dependent (NVML) | Unavailable |

<details>
<summary>Measurement notes, permissions and units</summary>

- **GPU**: one query samples all adapters each second; click the model below the chart to switch. The dashboard and Windows tray share the selected GPU, and the tray always displays live readings. Utilization uses the busiest engine; NVIDIA NVML provides temperature and power.
- **Network**: viewing or sorting by network starts per-process TCP/UDP tracing and stops about 5 seconds after leaving. Only PIDs, timestamps and byte counts are aggregated in memory (no addresses or packets). System totals stay available without elevation; clicking **Allow collection** elevates only the temporary collector while the dashboard and MCP keep standard privileges.
- **Memory and I/O**: summing working sets or RSS can double-count shared pages. Windows process I/O includes non-disk operations; Linux reads `/proc/<pid>/io` and macOS uses `proc_pid_rusage`.
- **Units and appearance**: switch between English and Simplified Chinese at the bottom of the sidebar. Settings provides light, dark and system themes, five palettes, and independent disk (`KB/s`, `MB/s`, `KiB/s`, `MiB/s`) and network (`MB/s`, `MiB/s`, `Mbps`, `Gbps`) units shared across dashboard and tray. Exports and MCP always emit raw bytes per second.

</details>

## Local MCP access

Enable **MCP · AI access** in Settings and click **Copy config** for any local client supporting Streamable HTTP and custom `Authorization` headers at `http://127.0.0.1:18762/mcp`. The configuration contains a local secret; keep it out of chats and repositories. The key persists under `Mimo/mcp.key` while enabled and is deleted when disabled.

- `mimo_snapshot` — returns the latest sample with process and thread rankings.
- `mimo_peak` — returns a peak frame for `metric` (`cpu`, `gpu`, `memory`, `download`, `upload`), optional `seconds` (defaults to 300, up to 1800 with extended history) and optional `gpu` adapter ID.

Both tools are strictly read-only and never trigger elevation or control processes. Note that cloud AI clients may send process names and PIDs from tool results to model providers.

> Example prompt: “When did CPU usage peak in the last 15 minutes? List the top three processes at that second and check for sampling gaps.”

## Build from source

See [go.mod](go.mod) for the Go version. Wails v3 embeds the web UI directly into the binary — **neither Node.js nor the Wails CLI is required**. On Windows x64 in PowerShell 7:

```powershell
go test -count=1 ./...
go vet ./...
New-Item -ItemType Directory -Force .\bin\desktop | Out-Null
go build -tags production -trimpath -ldflags '-s -w -H windowsgui' -o .\bin\desktop\Mimo.exe ./cmd/mimo
.\bin\desktop\Mimo.exe
```

No port is opened by default. For local development only, pass `-port 18761` and open `http://127.0.0.1:18761/live.html`.

<details>
<summary>macOS / Linux prerequisites and release workflow</summary>

- **macOS**: install Xcode Command Line Tools and run `go build -tags production -trimpath -o Mimo ./cmd/mimo`.
- **Linux**: install GTK 4, WebKitGTK 6.0 and X11 development packages. On Ubuntu 24.04, if you hit `bwrap: setting up uid map: Permission denied`, see the scoped AppArmor profile in [release.yml](.github/workflows/release.yml).
- **Release pipeline**: pushes to `main` and pull requests build test artifacts; only a passing `v*` tag build publishes a GitHub Release with `SHA256SUMS.txt`.

</details>

## Repository map

- [Desktop](cmd/mimo) and [dashboard](cmd/mimo/web) — Wails window, native tray, settings, MCP and embedded UI
- [Sampling core](internal/monitor) and [backend](backend) — OS counters, ring history, attribution and process inspection
- [Documentation](docs/README.md) and [measurements](docs/measurement.md) — CLI tools, benchmarks and prototypes
- [Contributing](CONTRIBUTING.md) and [issue forms](https://github.com/Rendegou/Mimo/issues/new/choose) — local verification and bug reports

## Credits

- [Rendegou](https://github.com/Rendegou) · Creator, product design and maintainer
- AI-assisted engineering, testing and documentation

**Design references & open-source dependencies**:
- [Pranav's Sidebar sub menu](https://x.com/ThatsPranav/status/2091478053025468727) (thread picker hierarchy and guides)
- Stella Peng's [@abtste11a](https://x.com/abtste11a) *Autumn Japan Travel Stack* (tray card stack and scroll switching)
- [@wibus_wee](https://x.com/wibus_wee) (sidebar grouping), [Kubai Icons](https://icons.kubai.design) ([MIT](cmd/mimo/web/Kubai-LICENSE.txt))
- Codex Windows client (dark palette), [Magpie](https://github.com/yetone/magpie) and [tray/window design notes](docs/research/04-Magpie与窗口设计.md)
- [Wails v3](https://github.com/wailsapp/wails) ([MIT](cmd/mimo/web/Wails-LICENSE.txt)), [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk), [gopsutil](https://github.com/shirou/gopsutil)

The [early prototype](docs/prototypes/concepts/index.html), [three design studies](docs/prototypes/concepts/directions.html) and [hardware view](docs/prototypes/concepts/hardware-cutaway.html) use simulated data.
