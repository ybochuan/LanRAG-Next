# Windows Lite 卸载可选数据清理（2026-12-06）

## 目的与边界

- 目标：为 `deploy/windows-lite.nsi` 的交互卸载增加默认不勾选的可选用户数据清理；覆盖升级、静默卸载和未勾选的普通卸载一律保留数据。
- 边界：只处理当前用户的默认数据目录 `%LOCALAPPDATA%\LanRAG Lite`。不触碰外部原件、外部模型服务、其他账户、目录内备份与程序安装目录。
- 本轮未在日常账户执行任何真实删除。真实 profile 只做只读比对：`weknora.db` 的 `LastWriteTimeUtc` 在全部用例前后均为 `639315502307195135`。
- 本机没有 Windows Sandbox、当前用户非管理员、没有其它可用 Windows 账户，因此专用测试账户或 VM 上的交互流程与真实删除验收记为待验。

## 改动

| 文件 | 改动 |
|---|---|
| `deploy/windows-lite-purge-user-data.ps1` | 新增清理脚本，声明 `SupportsShouldProcess`，支持 `-WhatIf` 只读运行。 |
| `deploy/windows-lite.nsi` | 新增 `nsDialogs` 卸载页、默认不勾选的复选框、标签跳转式二次确认、`Function un.onInit`、`Function un.PurgeUserData`；安装段打包脚本，卸载段调用后删除脚本。 |
| `docs/operations/Windows-Lite-Desktop.md` | 卸载说明由「卸载程序保留用户数据目录」改为默认保留加可选清理。 |

卸载自定义页位于 `MUI_UNPAGE_CONFIRM` 与 `MUI_UNPAGE_INSTFILES` 之间。勾选后二次确认框显示实际路径 `$LOCALAPPDATA\LanRAG Lite`，说明将删除知识库、会话和设置且不可撤销，并说明程序文件与目录内备份不删除；取消时保留数据。清理在删除任何程序文件之前执行。界面文案为中英双语，安装器语言仍为 `MUI_LANGUAGE "English"`。

## 守卫与退出码

清理脚本按顺序执行以下检查，任一不满足即停止且不删除任何内容：

1. `LOCALAPPDATA` 非空、非 UNC、存在、自身不是重解析点，并且位于 `USERPROFILE` 之下。
2. 数据目录存在、是目录、自身不是重解析点；安装目录与数据目录互不包含。
3. 进程、用户、机器环境变量与数据目录内 `.env.lite` 的 `LOCAL_STORAGE_BASE_DIR`、`DB_PATH`、`LOG_PATH`、`XDG_CONFIG_HOME` 均未指向数据目录之外；否则提示手动处理。
4. `desktop.lock` 可以 `FileShare::None` 独占打开；`LanRAG Lite`、`LanRAG Desktop`、`extension-host`、`model-supervisor` 中路径位于安装目录或数据目录下、或路径不可读的进程视为程序仍在运行。不强杀进程。
5. 预扫描整棵目录树，先判定 `FileAttributes::ReparsePoint`，发现目录联接或符号链接即停止，不跟随。
6. 逐文件删除（先清除只读属性），目录按路径段数降序以 `[IO.Directory]::Delete($dir, $false)` 删除，不递归、不跟随。
7. 名称匹配 `*.bak*` 或 `*backup*` 的备份保留并列入报告；删除后复核残留，残留或失败即不报成功。

| 退出码 | 含义 |
|---|---|
| 0 | 完成 |
| 2 | 完成，但保留了备份 |
| 10 | 数据目录不存在 |
| 20 | 自定义数据位置，需手动处理 |
| 21 | 路径异常或发现重解析点 |
| 22 | 程序仍在运行或配置锁被占用 |
| 30 | 部分失败（文件被占用） |
| 40 | 环境失败（含报告无法写入） |
| 1 | 未预期错误 |

报告为 ASCII 键值行（`STATUS`、`EXIT`、`PROFILE`、`WHATIF`、`DELETED_FILES`、`DELETED_DIRS`、`PRESERVED`、`FAILED`、`REMAINING`、`PLANNED` 及 `*_ITEM`、`NOTE`），UTF-8 无 BOM。脚本运行时自行读取数据目录内 `.env.lite`，报告只记录上述四个键解析出的路径，不记录文件其它内容。

## 验证

### 编译

| 项 | 值 |
|---|---|
| 工具 | WSL `makensis` v3.10-2，`NSISDIR=/home/ybochuan/nsis-root2/usr/share/nsis` |
| 命令 | `makensis -V2 -DPAYLOAD_DIR=/mnt/d/LanRAG-Next/tmp/nsis-payload -DINSTALLER_OUT=/mnt/d/LanRAG-Next/tmp/nsis-probe/LanRAG-Lite-test-setup.exe deploy/windows-lite.nsi`（仓库根目录） |
| 结果 | 退出 0，警告 0 行，产物 189,839 字节（假 payload，仅用于编译校验） |
| 备注 | NSIS `MessageBox` 没有 `MB_ICONWARNING`，须用 `MB_ICONEXCLAMATION`；`File` 路径相对脚本所在目录解析。 |

### 清理脚本（合成数据，11 项全部通过）

合成根为 `tmp/purge-test/user`，`LOCALAPPDATA` 指向其 `AppData\Local`，`-InstallDir` 为 `tmp/purge-test/install`。

| 用例 | 退出码 | 结果 |
|---|---|---|
| `-WhatIf` 不删除 | 2 | 清单前后一致，`STATUS=whatif`，报告不含 `.env.lite` 中的凭据值 |
| 删除数据并保留备份 | 2 | `DELETED_FILES=17`、`DELETED_DIRS=7`、`PRESERVED=2`、`REMAINING=0` |
| 含只读文件的完整删除 | 0 | 数据目录整体删除 |
| 数据目录不存在 | 10 | 未删除任何内容 |
| `.env.lite` 指向外部位置 | 20 | 未删除，提示手动处理 |
| 环境变量指向外部位置 | 20 | 未删除，提示手动处理 |
| 目录联接 | 21 | 停止，外部目标完好 |
| `desktop.lock` 被占用 | 22 | 拒绝，未删除 |
| 同名进程在运行 | 22 | 拒绝，未删除 |
| 文件被占用 | 30 | `FAILED=1`、`REMAINING=1`、`STATUS=failed`，其余文件已删 |
| 真实 profile | — | `weknora.db` 时间戳前后一致 |

### 卸载器（测试变体，15 项全部通过）

本机不得安装真实 `deploy/windows-lite.nsi`，否则会覆盖真实安装的 HKCU 卸载项与开始菜单快捷方式。因此在 `tmp/nsis-test/` 生成两个测试变体，去掉 `WriteRegStr`、`CreateShortcut`、`DeleteRegKey` 与快捷方式删除，编译时传入绝对 `-DPURGE_SCRIPT`。变体 B 额外在 `un.onInit` 强制 `$PurgeUserData 1` 并去掉卸载段的勾选与静默门禁，仅用于验证调用链。

| 变体 | 断言 | 结果 |
|---|---|---|
| A（默认，静默） | 安装退出 0、清理脚本已安装、静默卸载退出 0、安装目录连同清理脚本被删除、未生成清理报告、真实 profile 未变 | 6 项通过 |
| B（强制勾选，合成 profile） | 安装退出 0、`-WhatIf` 预检目标为合成目录、卸载退出 0、报告 `PROFILE` 为合成目录、`STATUS=completed`、数据已删、备份保留、安装目录被删除、真实 profile 未变 | 9 项通过 |

变体 B 的报告为 `STATUS=completed`、`EXIT=2`、`DELETED_FILES=18`、`DELETED_DIRS=5`、`PRESERVED=1`、`FAILED=0`、`REMAINING=0`。运行前由测试进程独占持有真实 profile 的 `desktop.lock` 作为保护，并在强制勾选前用 `-WhatIf` 确认目标为合成目录。

### 待验

- 交互界面流程：复选框默认不勾选、勾选后二次确认、取消后保留数据。本机无法自动化图形界面，须在专用 Windows 测试账户或 VM 上人工验收。
- 独立环境真实删除验收：默认保留、确认后清理、取消保留、静默卸载、覆盖升级保留，以及自定义路径、目录联接、文件占用不误删。逻辑已用合成数据覆盖，但未在独立账户的真实安装版上端到端执行。
- 本机已安装版本未执行本轮卸载流程；本轮编译、安装与卸载均使用 `tmp/` 下的假 payload 与测试变体。

## 临时产物

`tmp/nsis-probe/`、`tmp/nsis-payload/`、`tmp/nsis-test/`、`tmp/purge-tests.ps1`、`tmp/purge-uninstall-tests.ps1`、`tmp/purge-test/`、`tmp/purge-uninstall-test/`，以及 `%TEMP%\nsis-probe*.txt` 与 `%TEMP%\nsis probe dir\`。均为合成数据或探针产物，不含用户数据。
