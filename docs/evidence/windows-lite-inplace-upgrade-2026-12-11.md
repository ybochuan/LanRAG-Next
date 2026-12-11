# Windows Lite 日用原位升级与原生验收（2026-12-11）

## 原位安装

本次在同一 Windows 用户、原目录、原 profile 上，从日用版本 `b731e0dc762af692ad7032302712fb941494155b` 原位升级到 `e61fc3bf6b70ce3766cf702ea3b54aec23dfa5c3`。候选来自 `sync/v0.9.1` 的该 HEAD 加原始工作区源码，来源清单包含未暂存与未跟踪的构建相关文件。现场无旧程序或日用模型进程，解析队列中活动文档为 0。[候选、有效载荷与源码来源](windows-nsis-candidate-2026-12-11.md)

| 项目 | 核验 |
| --- | --- |
| 候选 | `tmp/wle-nsis-20261211/nsis-release/LanRAG-Lite-windows-amd64-setup.exe`，218,933,429 字节，SHA-256 `bce6e6420b824edb78ed5032b7cefac156d5ba22eebae918d4d40a33afd0d6f9` |
| 安装位置 | 当前 Windows 用户的 `%LOCALAPPDATA%/Programs/LanRAG Lite`，原卸载注册项路径与程序目录匹配 |
| 安装执行 | 官方候选静默原位安装，NSIS 退出 `0`，REVISION 和清单所列 **882 个**文件全部匹配 |
| 启动前数据 | 未运行新版 Launcher 前，日用 profile 的逐文件树哈希与备份完全相同 |
| 核心就绪 | 启动正式 `LanRAG Lite.exe`，确认 Core、Host、Bridge 就绪，Core 送出的首页匹配安装版 Web 载荷 |
| 启动后数据 | SQLite 副本 `quick_check=ok`，仍为 2 库、56 篇文档，18 篇解析完成、38 篇原先失败、0 篇进行中。已登记的 `.env.lite` 与 `model-supervisor-state.json` 哈希前后一致 |
| 日用模型 | 升级前、首次启动后及夹具验收重返日用版后，均无日用模型启动或停止。Supervisor 随桌面启动 |

本次是现有安装原位升级，干净 Windows 首装待验。暂存区保持为空，未重复构建、应用补丁、卸载、清理用户数据、提交、推送或发布。

## 原生 WebView2 与验收样本

| 层级 | 实测和待验 |
| --- | --- |
| 正式安装／日用 profile | 原生 UIA 在与正式安装路径匹配的 `LanRAG Lite` 窗口找到 WebView2 文档，左下角铃铛可见并打开面板。打开前已核对无待同步或未读下载记录。本机现有数据无到期复核提醒、无本地下载历史记录。 |
| 同一安装包的解包载荷／独立合成 profile | 原生铃铛面板显示已投递的到期复核通知。用同一 profile 重启，数据库仍为同一条通知，提醒 ID、代次和投递时间一致。实际 Core 通知记录为 1 条。 |
| 同一安装包的解包载荷／原生下载面板夹具 | 种入的旧版历史项显示正确文件名及 `FIXTURE-V1` 标识。点击打开缺失本地文件出现明确错误提示。真实旧、新同名原件按固定 ID 下载、旧件缺失时回绝新版替换，已在同一候选的真实桌面 Core HTTP 验过；固定版本关联比较亦有定向测试。 |
| 同一安装包的解包载荷／流式 HTTP | 已有候选桌面 Core 的本机模型夹具结果，收齐两段相隔 399.6 ms 的 SSE 文本及终态。新版日用 WebView2 中的逐段显示和正常收尾仍待实际模型验证。 |
| MCP | 本次无可用真实测试模型，现行、历史、有效关联／附件三题保留待验。 |

正式 Launcher 的首次健康探测早于 UIA 文档暴露，嵌套 UIA 探针退出 `1`，重复针对同一已就绪窗口的 UIA 探测退出 `0`。本轮合成原生夹具回归退出 `0`，测试 Launcher 正常关闭，日用 Launcher 随后重新启动，Core、Host、Bridge 恢复就绪。未向主库写入测试文档、通知或下载记录。日志在 `tmp/wle-inplace-20261211` 下的 `backup.log`、`upgrade.log`、`installed-probe.log`、`native-bell.log`、`sample-inventory.log` 与 `native-fixture.log`。

## 本次回滚点

新回滚点为 `tmp/wle-inplace-20261211/rollback-b731e0dc7`。包含升级前程序目录 5,002 个文件、当时 profile 1,155 个文件（含 SQLite、WAL 与配置）、4 个快捷方式、卸载注册信息，以及匹配的 `prior-setup.exe`。备份与当前源文件逐项比较及复查均一致，程序备份 REVISION 为 `b731e0dc7`，独立 SQLite/WAL 验证副本 `quick_check=ok`。两次 Robocopy 均返回 `1`（成功复制文件），备份与校验命令返回 `0`。

| 恢复凭据 | SHA-256 |
| --- | --- |
| `manifest.json` | `1882cbb10dfc1a71e082d264c3419332d4b936a62dadae6d97246f872ebedb3e` |
| `prior-setup.exe` | `523d2996bd63170f0ef21522bcb748fdd585ead0f0bdfa36cd8df69f9a110625` |

需要恢复时先正常结束桌面及其 Host。在原位置运行已核验的 `prior-setup.exe` 恢复程序，核对 REVISION，并复核原快捷方式目标和注册路径。先保全升级后 profile，只有确认需要恢复数据时才按当时的写入状况决定恢复方案。本轮未触发回滚。
