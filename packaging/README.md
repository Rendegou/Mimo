# Windows 分发清单（Scoop / Winget）

本目录保存 Mimo 的 Windows 包管理器清单模板，对应 GitHub Release 发布的单文件 `Mimo.exe` 与 `SHA256SUMS.txt`。

## 发布前检查

1. **补充仓库许可证** — 当前仓库根目录尚未添加 `LICENSE` 文件。如果希望收录到官方 `ScoopInstaller/Extras` 或 `microsoft/winget-pkgs`，建议先添加明确的开源协议（如 MIT），并把清单中的 `license` / `License` 同步改为对应 SPDX 标识（如 `MIT`）。
2. **推送版本标签** — 合并前后端改动后推送 `v0.2.0` 标签，等待 [Desktop Release](../.github/workflows/release.yml) 发布 `Mimo.exe` 和 `SHA256SUMS.txt`。
3. **填入校验和** — 从 Release 页面的 `SHA256SUMS.txt` 复制 `Mimo.exe` 的 SHA-256，替换下方两处占位值：
   - [scoop/mimo.json](scoop/mimo.json) 中的 `hash`（小写）
   - [winget/Rendegou.Mimo.installer.yaml](winget/Rendegou.Mimo.installer.yaml) 中的 `InstallerSha256`（大写）

## 提交到 Scoop

- **方式 A（最快，自建 Bucket）**：新建仓库 `Rendegou/scoop-mimo`，把 [scoop/mimo.json](scoop/mimo.json) 放进 `bucket/mimo.json`。用户即可执行：

```powershell
scoop bucket add mimo https://github.com/Rendegou/scoop-mimo
scoop install mimo/mimo
```

- **方式 B（提交官方 Extras）**：在本地验证安装后，将 [scoop/mimo.json](scoop/mimo.json) 提交 PR 到 `ScoopInstaller/Extras`（`bucket/mimo.json`）：

```powershell
scoop install .\packaging\scoop\mimo.json
```

## 提交到 Winget

先在本地使用 `winget validate` 校验清单，再向 `microsoft/winget-pkgs` 的 `manifests/r/Rendegou/Mimo/0.2.0/` 提交 PR（或使用 `wingetcreate submit`）：

```powershell
winget validate --manifest .\packaging\winget
winget install --manifest .\packaging\winget
```

后续发布新版本（例如 `v0.3.0`）时，可直接更新：

```powershell
wingetcreate update Rendegou.Mimo --version 0.3.0 --urls https://github.com/Rendegou/Mimo/releases/download/v0.3.0/Mimo.exe --submit
```
