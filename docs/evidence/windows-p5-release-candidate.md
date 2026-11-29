# Windows 单库发布候选验收（2026-11-28）

## P5-0 候选冻结通过

| 项目 | 记录 |
| --- | --- |
| 候选 | `p5-rc-20261128-01`，目录 `tmp/p5-rc-20261128-01` |
| 源码 | `sync/v0.9.1`，`c05942701540a780331205cbdbb812363a5398e1`，`batch6-127-gc05942701` |
| 版本 | 包内 `REVISION` 与 HEAD 一致。构建使用仓库 `VERSION` 的 `0.9.0` |
| 补丁 | `source/git-status.txt`、`source/working-tree.patch` 和 `source/changed-files.zip` 保存冻结时状态。共 50 个已有变更文件 |
| 产物 | `portable/LanRAG Lite` 保存原生桌面 Core、Host、启动器、模型进程管理器、已构建前端和资源。四个 Windows 可执行文件与前次验收候选的 SHA256 一致 |
| 备份 | 使用 SQLite Backup API 从同一套隔离合成升级夹具保存原双库及合并单库，附带对应文件目录。两份模式均有一个合成知识库，扩展迁移账本均有 41 个版本 |
| 校验 | `manifest.json` 记录构建与备份明细，`SHA256SUMS.txt` 的 713 项在冻结后和启动回归后均逐项核对。关键表计数、表级 `integrity_check` 和外键检查通过 |

运行时配置从快照复制到其他隔离目录，按桌面启动流程生成。冻结包包含合成 SQLite 快照，真实历史库及配套资源验收归 P5-D。

## P5-A 安装与升级待执行

| 检查 | 结果 |
| --- | --- |
| 旧包可读取 | `7z.exe t` 对本地两份 NSIS 安装包均退出 0。从归档读取 `resources/REVISION` 分别得到 `dea9fb11d8c64a7f845ba1b0f6682d9a00d14d45` 和 `e263b528e5fccbae438a32a14470e8747d5f8c1f` |
| 旧版起点 | `tmp/release-windows/LanRAG-Lite-windows-amd64-setup.exe` 的 SHA256 为 `7d45b783208f53141485da8af701f1b6a543954c858c875f5b4df70e532bc4b8`，与原校验清单一致。第一份旧包修订是当前 HEAD 的祖先 |
| 当前候选编译 | 系统及工作区无可用 Windows `makensis.exe`。NSIS 官方便携包下载因 DNS 解析失败退出 6；本地 Linux 工具候选所需的 WSL 返回 `E_ACCESSDENIED`，Docker 引擎管道不可用 |
| Windows 隔离 | 当前用户下存在 LanRAG Lite 卸载登记，读取其安装路径被沙箱拒绝。Hyper-V 查询返回 `VirtualizationException`，当前未获得可用的独立 Windows 用户或虚拟机 |
| 安装、覆盖与卸载 | 待在独立 Windows 用户或虚拟机中执行。安装脚本使用固定的 HKCU 卸载登记与开始菜单入口 |

静态核对确认安装程序写入安装目录，默认用户数据目录位于 `%LOCALAPPDATA%\LanRAG Lite`。卸载段删除登记、快捷方式和安装产物。安装覆盖后需核验 legacy 双库继续可读，再按正式离线命令 `--unify-database` 验证合库。配置、知识库、附件、索引和卸载数据保留均以真实安装过程验收。

## P5-B 桌面运行通过，控件交互待验

冻结包用桌面启动器拉起 Core、Host 和 WebView2 子进程。仓库探针 `scripts/test-windows-lite.ps1` 退出 0，报告 `Core=ok`、`Host=ready`、`StorageMode=shared`。限域凭据看到一个合成知识库，未知文档与匿名 MCP 调用均被拒绝。关闭窗口后启动器退出 0，Core 地址文件清除，Host 端口释放。进程文件句柄枚举受限，`RmStartSession` 返回 29。合成附件回归另在同一 `shared-storage/weknora.db` 内读取到 Core 的原生文档和 Host 的活动所有权记录。

同一冻结包重新执行检索和附件接口回归，退出 0。有效文档正常检索，失效文档同会话门禁生效。Host 中断时 Core 拒绝生成，Host 自动重启恢复就绪。八个并发规则保存只提交一个。附件回归覆盖上传、原件下载、改名搜索、解除关联和恢复。模型、Office 解析使用本地夹具。一般桌面权限与实际生产依赖归对应验收批次。

WebView2 子进程已验证。桌面自动化管道连接返回系统错误 2，因此页面渲染、路由和控件交互仍待验。运行台账位于 `tmp/p5-rc-20261128-01-ui/startup-evidence.json`，接口记录位于 `tmp/p5-rc-20261128-01-regression/result.log`。

## 放行条件

当前继续适用冻结方案 v2.1。P5-C 的 B 组需要 P1 治理读模型和 P2 标签去投影，现状保留为待验。P6 继续以 P0–P5 通过为前提。P5-C 的混合负载和完整对照、P5-D 的真实历史恢复及 P5-E 的生产依赖联合测试均待执行。

## P5-1 环境定位和 P1 首批接线（2026-11-29）

| 工作流 | 实测结果 | 待验事项 |
| --- | --- | --- |
| A 安装环境 | 搜索工作区、系统安装目录、Scoop、WinGet 和构建缓存，未发现 Windows `makensis.exe`。现有 NSIS 缓存为 Debian 归档，Docker Linux 引擎管道不可用。GitHub、npm、SourceForge 和 Debian 域名探测均返回 curl 退出码 6。`winget.exe` 应用别名无法启动。 | 当前候选的 NSIS 编译。独立 Windows 用户或虚拟机中的全新安装、真实旧版双库覆盖升级及卸载保留。 |
| B 原生交互 | WebView2 158.0.4370.33 的浏览器及渲染进程使用隔离配置。原生窗口与测试进程处于同一会话，Core 和 Host 就绪，关闭窗口退出 0。调试参数未进入浏览器进程，未枚举到回环调试目标。 | 原生页面路由、控件操作，以及应用内消息请求、响应、超时和异常路径。 |
| C 读模型和投影 | 独立双库候选走实际 Core／Host 完成列表、详情、保存后回读、未观测文档标记及跨租户拒绝。工作台与阅读中心历史侧栏通过共享 API 消费生命周期、有效日期和已确认业务族摘要。 | P1 其余事实来源和授权矩阵。P2 保存的筛选、会话和外部消费者核对及按类型退役。 |

冻结 Core 的 Go 构建信息为 `desktop,sqlite_fts5,production`。缓存依赖 `go-webview2 v1.0.22` 的 `webviewloader/env_create.go` 在初始化及创建环境时调用 `preventEnvAndRegistryOverrides`，清空 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` 和 `WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER`。这解释了生产候选为何未收到测试调试参数。原生控制工具重试另返回 `Managed execution requires a usable CODEX_CLI_PATH`。两项诊断都发生在测试控制入口，尚未观测到业务消息桥接的运行结果。进程诊断见 `tmp/p5-1-20261128/webview/diagnostic.json`。

两个独立候选分别使用冻结 Windows 二进制和 P1 新 Host／前端。P1 的前端产物用隔离 Core 实际托管，API 回归脚本 `python -B tmp/p5-1-20261128/p1-gateway-smoke.py` 退出 0。冻结 RC 复验 713 项 SHA256 全部匹配。

扩展定向 `go test -mod=readonly ./management ./lifecycle ./taggov ./retrieval ./mcp ./host -count=1`、扩展构建、`go vet`、依赖边界和 58 项脚本测试均退出 0，脚本测试跳过 4 项。扩展全量测试退出 1，失败包仍为 Windows 基线中的 `business`、`corrections`、`parser`。前端 `npm run type-check`、`npm run build -- --outDir ../tmp/p5-1-20261128/p1-web` 和 98 项定向测试退出 0。`npm test` 全量退出 1，输出包括 MSYS Bash 的 `NtCreateDirectoryObject` 拒绝访问和 POSIX CLI 测试失败。
