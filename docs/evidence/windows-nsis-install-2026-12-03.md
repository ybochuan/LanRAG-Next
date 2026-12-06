# Windows NSIS 安装包与隔离安装验证（2026-12-03）

> 后续变更（2026-12-06）：卸载段新增默认不勾选的可选用户数据清理。本文记录的「卸载不触碰 `%LOCALAPPDATA%\LanRAG Lite` profile」是 2026-12-03 当时的事实，未改写；新行为与验证见 [卸载可选数据清理证据](windows-uninstall-data-purge-2026-12-06.md)。

2026-12-04 放行记录。候选 `1283639a` 经用户授权放行；干净 Windows 首装、Core／Host 就绪、WebView2、从 `b778fb4a` 覆盖升级及卸载保留 profile 仍待补验。干净 Windows 验收状态为未执行，下文保留当时的同机隔离安装证据。

## 目的与边界

- 目标：从冻结 TG-04A 提交 `1283639a9` 构建 NSIS 安装包，并验证安装、覆盖升级、卸载与 profile 保留。
- 本文记录的是**同一台 Windows、当前用户、隔离目录**下的安装验证，不是干净 Windows 首次安装。本机没有 Windows Sandbox，也没有可用的虚拟化后端，干净机门禁仍未关闭。
- 冻结提交 `1283639a912f7a775d88b512cda61f38bcdc638e` 未改动；TG-05 保持暂停；真实库与 `D:\LanRAG Lite` 安装未被写入。

## 工具链与产物

| 项 | 值 |
|---|---|
| NSIS | `makensis` v3.13（scoop extras 安装，`NSISDIR=C:\Users\ybochuan\scoop\apps\nsis\current`） |
| 打包脚本 | 冻结 worktree `tmp/wt-1283639a` 的 `deploy/windows-lite.nsi` |
| payload | `tmp/nsis-1283639a/payload/LanRAG Lite`，`resources/REVISION=1283639a912f7a775d88b512cda61f38bcdc638e`，`SOURCE_STATUS` 为空 |
| 安装包（1283639a） | `tmp/nsis-1283639a/LanRAG-Lite-windows-amd64-setup.exe`，217,731,850 字节，SHA-256 `cc89eb1cf996a882f013e5c0e6436626c72a3b2c63d0de400fae3d43e80fe0bc` |
| 升级包（145a93dab） | `tmp/nsis-1283639a/LanRAG-Lite-145a93dab-setup.exe`，217,738,773 字节，SHA-256 `6a379a84ab47276e6da403e3382a2ad88937130e72980bfc585c189a647f2b88` |

payload 构建命令（worktree 内，pwsh 7.7.0；PowerShell 5.1 会在 `llama-server --version` 写 stderr 时因 `NativeCommandError` 中止）：

```
pwsh -NoProfile -File scripts/build-windows-lite.ps1 \
  -OutputDirectory D:/LanRAG-Next/tmp/nsis-1283639a/payload \
  -LlamaRuntimeZip D:/LanRAG-Next/tmp/llama-b12431-win-vulkan-x64.zip \
  -PortableOnly
```

编译命令（两次均退出 0）：

```
cd tmp/wt-1283639a && makensis -V2 \
  -DPAYLOAD_DIR='D:/LanRAG-Next/tmp/nsis-1283639a/payload/LanRAG Lite' \
  -DINSTALLER_OUT='D:/LanRAG-Next/tmp/nsis-1283639a/LanRAG-Lite-windows-amd64-setup.exe' \
  deploy/windows-lite.nsi
```

安装器事实（`deploy/windows-lite.nsi:1-58`）：`RequestExecutionLevel user`、`InstallDir "$LOCALAPPDATA\Programs\LanRAG Lite"`、`InstallDirRegKey HKCU ... InstallLocation`；安装段写四个可执行文件、LICENSE、THIRD_PARTY_NOTICES.md、`resources`、`licenses`、`Uninstall.exe`、HKCU 卸载键与 `$SMPROGRAMS\LanRAG Lite.lnk`；卸载段只删除上述文件和目录、快捷方式与 HKCU 键，不触碰 `%LOCALAPPDATA%\LanRAG Lite` profile。

## 隔离安装验证

测试根 `tmp/nsis-1283639a/install-test`，安装目录 `install-test/app`，`LOCALAPPDATA` 重定向到 `install-test/LocalAppData`。安装前导出真实 HKCU 卸载键到 `tmp/nsis-1283639a/hkcu-uninstall-backup.reg`。

| 步骤 | 命令要点 | 结果 |
|---|---|---|
| 静默安装 | `setup.exe /S /D=D:\LanRAG-Next\tmp\nsis-1283639a\install-test\app` | 退出 0；9 个顶层条目齐全；HKCU 键指向测试目录；开始菜单快捷方式已创建 |
| 安装后溯源 | 读 `resources/REVISION`，对五个文件做 SHA-256 | `1283639a912f7a775d88b512cda61f38bcdc638e`；五个哈希与 payload 逐一相等 |
| 首次启动建 profile | 以重定向的 `LOCALAPPDATA` 启动 `LanRAG Lite.exe` | 3 秒内生成 `weknora.db`、`core.log`、`agentrag-desktop.json`、`desktop.lock`、`webview`、`jwt.key` 等 |
| 覆盖升级 | `LanRAG-Lite-145a93dab-setup.exe /S /D=同目录` | 退出 0；`resources/REVISION` 变为 `145a93dab35ed216706d0f6cfee85ea91d38e4b7`；`LanRAG Desktop.exe` `c3ed5f8b…`、`extension-host.exe` `063596fd…` 与新 payload 一致 |
| 卸载 | 测试目录内 `Uninstall.exe /S` | 退出 0；程序目录整体消失；HKCU 键被删除；开始菜单快捷方式被删除 |
| profile 保留 | 卸载后检查重定向 profile | `weknora.db` 1,708,032 字节（23:36:35）、`agentrag-desktop.json` 321 字节（23:36:34）、`core.log` 109,944 字节仍在 |

安装后哈希（与 payload 完全一致）：

```
9efc70b781ab4f34fceac5374e3cdd28535c91c507ffe63be9811f3270e826e3  LanRAG Desktop.exe
a560c6761acd2c421ad07f30148def5e28710d64457e2a5d4c494bcc8ee0b654  extension-host.exe
f3ce7a0a04a3c6be18f8b544a09cfebaff5d87faf30166672d5f9cd7dc4d30af  model-supervisor.exe
bbc4e662d4a6c63ebc9b11cfdfe6cfd9241e3ccb321fad6f32269ccaf9a831f6  LanRAG Lite.exe
f122026db591d218a744d5b69875d7437561e5d3e671c80ea6d23c694b7fb2de  resources/web/index.html
```

## 环境副作用与恢复

- 测试卸载删除了同名开始菜单快捷方式，而真实安装 `D:\LanRAG Lite` 使用同一名称。已重建 `%APPDATA%\Microsoft\Windows\Start Menu\Programs\LanRAG Lite.lnk`，目标为 `D:\LanRAG Lite\LanRAG Lite.exe`，并回读确认。
- HKCU 卸载键已从备份导入，`InstallLocation` 恢复为 `D:\LanRAG Lite`。
- 真实安装未被改动：`D:\LanRAG Lite\resources\REVISION=b778fb4aad466ee79a35470ab0a97ce615721304`；真实 profile 的 `weknora.db`（3,854,336 字节，2026-11-29T20:03:14）与 `agentrag_ext.db`（19,050,496 字节，2026-11-29T19:57:10）时间戳未变。

## 未覆盖与限制

- **不是干净 Windows**：本机无 `WindowsSandbox.exe`；`HypervisorPresent=True` 但 `VirtualizationFirmwareEnabled=False`；无 VirtualBox/VMware/Parallels 命令行。干净机首次安装、卸载仍未验证，该门禁保持打开。
- 升级路径是 `1283639a → 145a93dab`（同分支相邻构建），不是从已发布版本 `b778fb4a` 覆盖升级；旧包缺失，未测跨发布版本升级。
- 未验证安装包代码签名、SmartScreen 拦截、非管理员账户、含空格/中文的安装路径、默认 `$LOCALAPPDATA\Programs\LanRAG Lite` 路径（本次用 `/D` 指定）。
- 首次启动只用于生成 profile，未做界面或功能断言；`extension-host.exe` 在该次启动的进程列表中未出现，Host 功能状态未评估。
- 卸载器只删除其显式列出的文件；本次是全新安装目录，未覆盖“用户手工放入文件的残留”场景。
- 本次卸载测试使用了日常账户；后续安装验收应在干净机或 VM 的专用账户上进行，避免影响同机已安装版本与快捷方式。
