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

## P5-A 安装与升级通过（当前用户隔离目录）

| 检查 | 结果 |
| --- | --- |
| 旧包可读取 | `7z.exe t` 对本地两份 NSIS 安装包均退出 0。从归档读取 `resources/REVISION` 分别得到 `dea9fb11d8c64a7f845ba1b0f6682d9a00d14d45` 和 `e263b528e5fccbae438a32a14470e8747d5f8c1f` |
| 旧版起点 | `tmp/release-windows/LanRAG-Lite-windows-amd64-setup.exe` 的 SHA256 为 `7d45b783208f53141485da8af701f1b6a543954c858c875f5b4df70e532bc4b8`，与原校验清单一致。第一份旧包修订是当前 HEAD 的祖先 |
| 当前候选编译 | 离线 NSIS 3.10-2 可用：`/home/ybochuan/nsis-root2/usr/bin/makensis -VERSION=v3.10-2`，`NSISDIR=/home/ybochuan/nsis-root2/usr/share/nsis`。以精确候选 `tmp/p5-rc-20261128-01/portable/LanRAG Lite` 为 `PAYLOAD_DIR` 编译退出 0，无警告。产物 `tmp/p5-1-20261128/LanRAG-Lite-windows-amd64-setup.exe` 为 217,752,670 字节，SHA256 `9963d8c1de08792106f0b69b6a94a00f1d3e08daf6b8a75d9863a006c6f287b0` |
| 安装验收环境 | 当前 Windows 用户会话，使用专用安装目录和隔离 `LOCALAPPDATA`；HKCU 卸载键与开始菜单为当前用户真实键。`execution_context.independent_windows_user_or_vm=false`，仍不构成独立 Windows 用户或虚拟机验收 |
| 安装、覆盖与卸载 | `tmp/p5-1-20261128/install-acceptance-flat.ps1` 退出 0。旧包 `/S /D` 安装退出 0，`resources/REVISION` 为 `dea9fb11d8c64a7f845ba1b0f6682d9a00d14d45`，694 个文件；复制 separate 快照后，新包覆盖安装退出 0，修订 `c05942701540a780331205cbdbb812363a5398e1`，794 个文件，四个二进制 SHA256 与 manifest 一致；`--unify-database` 退出 0，创建 `shared-storage/weknora.db`，SHA256 `dcb8d1a10fa9cc6dcf7547c76b6e30589d302c9417343d0163d87bd5d43e6828`；卸载退出 0，安装目录、卸载键和开始菜单消失，profile、sentinel、shared、legacy 双库均保留；clean install/uninstall 退出 0 |

结构化证据为 `tmp/p5-1-20261128/install-acceptance/evidence.json`（status=passed），原始阶段记录为同目录 `evidence-flat.tsv`。合库后 `shared-storage/weknora.db` 为 2,908,160 字节、180 张表（原生 89 + 扩展 92，重复的 `sqlite_sequence` 合并），表级 `integrity_check` 和外键检查通过；`knowledge_bases`、`auth_tokens`、`ext_schema_migrations`、`ext_review_subjects`、`ext_evidence_retention_runs` 等关键非零计数保留。安装程序写入安装目录，默认用户数据目录为 `%LOCALAPPDATA%\LanRAG Lite`；卸载不删除该 profile。独立 Windows 用户或虚拟机中的全新安装、真实旧版双库覆盖、卸载保留仍需另行执行，当前结果不能替代该门禁。2026-11-29 复核独立环境路径：当前会话为未提升管理员（UAC `EnableLUA=1`、`ConsentPromptBehaviorAdmin=5`、`PromptOnSecureDesktop=1`），`sudo.exe` 仅支持强制新窗口，Hyper-V `Get-VM` 权限不足，Windows Sandbox 未安装，`CodexSandboxOffline`／`CodexSandboxOnline` 账户无可用凭据；`independent_windows_user_or_vm=false` 保持，记录 `tmp/p5-1-20261128/independent-environment-probe.json`。

## P5-B 桌面运行与控件交互通过

冻结包用桌面启动器拉起 Core、Host 和 WebView2 子进程。仓库探针 `scripts/test-windows-lite.ps1` 退出 0，报告 `Core=ok`、`Host=ready`、`StorageMode=shared`。限域凭据看到一个合成知识库，未知文档与匿名 MCP 调用均被拒绝。关闭窗口后启动器退出 0，Core 地址文件清除，Host 端口释放。进程文件句柄枚举受限，`RmStartSession` 返回 29。合成附件回归另在同一 `shared-storage/weknora.db` 内读取到 Core 的原生文档和 Host 的活动所有权记录。

同一冻结包重新执行检索和附件接口回归，退出 0。有效文档正常检索，失效文档同会话门禁生效。Host 中断时 Core 拒绝生成，Host 自动重启恢复就绪。八个并发规则保存只提交一个。附件回归覆盖上传、原件下载、改名搜索、解除关联和恢复。模型、Office 解析使用本地夹具。一般桌面权限与实际生产依赖归对应验收批次。

WebView2 子进程已验证；桌面自动化管道连接曾返回系统错误 2，页面渲染、路由、控件和安装版窗口后续由 P5-1.1 的调试端口与回环 CDP 补验通过。运行台账位于 `tmp/p5-rc-20261128-01-ui/startup-evidence.json`，接口记录位于 `tmp/p5-rc-20261128-01-regression/result.log`。

## 放行条件

当前继续适用冻结方案 v2.1。P5-C 的 B 组需要 P1 治理读模型和 P2 标签去投影，现状保留为待验。P6 继续以 P0–P5 通过为前提。P5-C 的混合负载和完整对照、P5-D 的真实历史恢复及 P5-E 的生产依赖联合测试均待执行。

## P5-1 环境定位和 P1 首批接线（2026-11-29）

| 工作流 | 实测结果 | 待验事项 |
| --- | --- | --- |
| A 安装环境 | 搜索工作区、系统安装目录、Scoop、WinGet 和构建缓存，未发现 Windows `makensis.exe`。现有 NSIS 缓存为 Debian 归档，Docker Linux 引擎管道不可用。GitHub、npm、SourceForge 和 Debian 域名探测均返回 curl 退出码 6。`winget.exe` 应用别名无法启动。 | 当前候选的 NSIS 编译。独立 Windows 用户或虚拟机中的全新安装、真实旧版双库覆盖升级及卸载保留。 |
| B 原生交互 | WebView2 158.0.4370.33 的浏览器及渲染进程使用隔离配置。原生窗口与测试进程处于同一会话，Core 和 Host 就绪，关闭窗口退出 0。调试参数未进入浏览器进程，未枚举到回环调试目标。 | 原生页面路由、控件操作已完成；应用内消息请求/响应与异常路径已完成，超时语义为无客户端超时（阻塞消息保持 pending，取消后恢复）。`CODEX_CLI_PATH` 仅由 `scripts/windows-lite-debug.py` 的测试控制入口设置，应用 Go/前端源码无该变量，不构成应用启动依赖；独立 Windows 用户/VM 仍待验。 |
| C 读模型和投影 | 独立双库候选走实际 Core／Host 完成列表、详情、保存后回读、未观测文档标记及跨租户拒绝。工作台与阅读中心历史侧栏通过共享 API 消费生命周期、有效日期和已确认业务族摘要。 | P1 其余事实来源和授权矩阵。P2 保存的筛选、会话和外部消费者核对及按类型退役。 |

冻结 Core 的 Go 构建信息为 `desktop,sqlite_fts5,production`。缓存依赖 `go-webview2 v1.0.22` 的 `webviewloader/env_create.go` 在初始化及创建环境时调用 `preventEnvAndRegistryOverrides`，清空 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` 和 `WEBVIEW2_PIPE_FOR_SCRIPT_DEBUGGER`。这解释了生产候选为何未收到测试调试参数。原生控制工具重试另返回 `Managed execution requires a usable CODEX_CLI_PATH`。两项诊断都发生在测试控制入口；业务消息桥接已由 `tmp/p5-1-next/webview-smoke-bridge.py` 与 `tmp/p5-1-next/webview-smoke-timeout.py` 观测。进程诊断见 `tmp/p5-1-20261128/webview/diagnostic.json`。

两个独立候选分别使用冻结 Windows 二进制和 P1 新 Host／前端。P1 的前端产物用隔离 Core 实际托管，API 回归脚本 `python -B tmp/p5-1-20261128/p1-gateway-smoke.py` 退出 0。冻结 RC 复验 713 项 SHA256 全部匹配。

扩展定向 `go test -mod=readonly ./management ./lifecycle ./taggov ./retrieval ./mcp ./host -count=1`、扩展构建、`go vet`、依赖边界和 58 项脚本测试均退出 0，脚本测试跳过 4 项。扩展全量测试退出 1，失败包仍为 Windows 基线中的 `business`、`corrections`、`parser`。前端 `npm run type-check`、`npm run build -- --outDir ../tmp/p5-1-20261128/p1-web` 和 98 项定向测试退出 0。`npm test` 全量退出 1，输出包括 MSYS Bash 的 `NtCreateDirectoryObject` 拒绝访问和 POSIX CLI 测试失败。

## 执行环境恢复验收（2026-11-29）

恢复时仓库 HEAD 为 `5d79fdce1`。独立调试包的清单对应冻结源码 `c05942701540a780331205cbdbb812363a5398e1`。原 RC `p5-rc-20261128-01` 的 713 项校验及调试包的 696 项校验在实机回归后退出 0。调试包路径为 `tmp/p5-1-next/debug-build`，源自冻结包和独立的 `go-webview2 v1.0.22` 模块副本。其 `debug-manifest.json` 记录源版本、正式与调试 Core 的 SHA256 及加载器差异。

### P5-1.1 原生窗口

`python -B tmp/p5-1-next/webview-smoke-ready.py` 退出 0。WebView2 子进程收到预留的调试端口和回环地址参数，测试通过同一回环端点连接唯一页面。验证范围包括 `GetAPIBaseURL()` 的 JS／Go 往返、工作台路由、评审页签点击和选中状态。等待 Host `/readyz` 后，原生页面通过实际 API 登录并查询知识库生命周期，两个请求均返回 200 并取得治理统计。应用通过 JS 请求原生退出，启动器退出 0，Core 地址文件清除，8090 端口重新可绑定。

第一次接口探测在 Host 就绪前返回 503。补入就绪等待后，同一流程通过。沙箱拒绝读取 Windows TCP 表，调试参数及回环连接由子进程命令行和实际端点核对。实机记录为 `tmp/p5-1-next/webview-run-ready/evidence.json`。

手动登录分支通过 `python -B tmp/p5-1-next/webview-smoke-login.py` 补验：阻断 `*auth/auto-setup*` 并清空浏览器存储后，`/login` 表单提交成功，token 持久化，登录 API 返回 200，Host ready、工作台路由及控件、窗口退出均通过，记录为 `tmp/p5-1-next/webview-run-login/evidence.json`。

安装版窗口通过 `tmp/p5-1-20261128/installed-window-smoke.ps1` 退出 0（status=passed）：安装包 SHA256 `9963d8c1de08792106f0b69b6a94a00f1d3e08daf6b8a75d9863a006c6f287b0`，安装退出 0、修订 `c05942701540a780331205cbdbb812363a5398e1`、697 个文件；启动 `LanRAG Lite.exe` 后主窗口标题 `LanRAG Lite` 可见，Core URL `http://127.0.0.1:49385` 的 `/health` 返回 200，Host `/readyz` 返回 200；关闭主窗口后启动器退出 0、Core 地址文件清除、8090 端口空闲；卸载退出 0，安装目录和卸载键消失，profile 保留。截图 `tmp/p5-1-20261128/installed-window/window-screen.png`（1280x800）与记录 `tmp/p5-1-20261128/installed-window/evidence-flat.tsv`。`CODEX_CLI_PATH` 仅测试控制入口使用，不是应用启动依赖；独立 Windows 用户/VM 验收仍待验证。应用内 Wails 桥接请求/响应与异常路径已通过 `python -B tmp/p5-1-next/webview-smoke-bridge.py`（记录 `tmp/p5-1-next/webview-run-bridge/evidence.json`）：`GetAPIBaseURL` 成功，`GetApprovalMode=auto`，`GetProjectDirs` 返回空值，非法/未发布审批模式、空文件名、负大小、非法下载块和未知下载会话均返回稳定错误，超限下载返回 fallback。阻塞/取消语义由 `python -B tmp/p5-1-next/webview-smoke-timeout.py` 探测（记录 `tmp/p5-1-next/webview-run-timeout/evidence.json`）：`PickProjectDir` 打开原生选择器后 1 秒仍 pending，第二次调用返回 `a folder picker is already open`，ESC 取消后 promise 返回空值，退出 0；JS 层无客户端超时封装。

### P5-1.2 离线安装

NSIS 离线编译已解除：`/home/ybochuan/nsis-root2/usr/bin/makensis -VERSION=v3.10-2`，`NSISDIR=/home/ybochuan/nsis-root2/usr/share/nsis`，编译退出 0，候选安装包 `tmp/p5-1-20261128/LanRAG-Lite-windows-amd64-setup.exe` 为 217,752,670 字节，SHA256 `9963d8c1de08792106f0b69b6a94a00f1d3e08daf6b8a75d9863a006c6f287b0`。`/home/ybochuan/nsis-debs/nsis-common_3.10-2ubuntu2_all.deb` 仅 1,689 字节，`dpkg-deb` 报 truncated/corrupt，不能作为有效发布哈希；实际可用编译器位于解包根目录，编译器 SHA256 `685c102ed01dede93ccf1d62533c31885702762b488a8364be98d7d162992c91`。安装、覆盖、合库、卸载和 clean 安装均由 `tmp/p5-1-20261128/install-acceptance-flat.ps1` 退出 0 完成，证据 `tmp/p5-1-20261128/install-acceptance/evidence.json`。独立 Windows 用户或虚拟机验收仍缺失。

### P5-1.3 历史标签消费者

`python -B tmp/p5-1-20261128/p5-1-3-consumer.py` 退出 0（status=passed_with_limitation），使用冻结候选和合成桌面夹具，创建 3 篇 manual 文档、一个 `gov:family:` 标签和一个人工标签。原生列表 `tag_ids` OR 过滤通过：全部 3 篇，gov 标签 2 篇，人工标签 1 篇，并集 2 篇。临时 Vite store 测试（一次性夹具，运行后删除）通过（记录 `tmp/p5-1-20261128/frontend-tag-persistence.txt`），确认 `addTag` 写入 `WeKnora_settings`、新 store 恢复 selectedTags、`getSuggestedQuestionsParams` 生成 `tag_scopes` 且 `knowledge_base_ids`/`knowledge_ids` 为空。带 `mentioned_items` 的 knowledge-chat 和裸 `tag_ids` 单 KB 请求均返回 200 SSE，但检索在 M2 桥接层被拒绝，assistant 内容为 `no authorized document IDs for the requested retrieval scope`；提示/重排/响应不含任何文档正文，`GET /sessions/{id}` 的 `last_request_state` 与 `messages.execution_context` 仍保留 tag_ids/tag_scopes。带同一标签的 Agent 搜索同样 fail-closed，`model.tool_outputs` 为空且不泄漏正文。MCP 带 TagIDs 的目标由 `related_mcp.go` 安全省略，定向 Go 测试通过。

关键限制：`internal/application/service/chat_pipeline/search_parallel.go:229-237` 的 `enumerateAuthorizedDocuments` 只展开无文档/标签范围的 plain whole-KB target，遇到 `SearchTargetTypeKnowledge` 或任何 `TagIDs`/`ScopeTagIDs` 直接返回 `no authorized document IDs for the requested retrieval scope`。因此原生标签筛选、保存筛选和会话回放虽保留 ID，受 M2 策略保护的问答/Agent 不能按标签检索，只能安全拒绝，无 whole-KB 回退。P5-1.3 因此为“安全 fail-closed 通过、功能兼容性未通过”；该限制已由 P5-2 修复（见下节）。

真实数据只读复核（2026-11-29）：当前 Windows profile 的 22 个会话、56 条消息及生产备份的 73 个会话、168 条消息中，`last_request_state`/`execution_context` 带非空 `tag_ids`/`tag_scopes` 的记录均为 0；精确标签 UUID 仅出现在标签目录、标签关联、审计目标 ID 和扩展映射。Windows profile 的 2 个标签、5 条关联属于已删除测试库及附件数据，不是 76 篇生产 KB。记录 `tmp/p5-1-20261128/real-tag-consumer-scan.json`。

### P5-2 标签范围检索兼容与治理标签显示（2026-11-29）

P5-2 已修复 P5-1.3 的标签范围检索缺口。问答和 Agent 共用范围解析：`internal/application/service/session_knowledge_qa.go:474` 在本地 SQLite 模式下设置 `localTagScope`，`:662` 的 `resolveLocalTagDocuments` 先在当前租户和知识库内解析显式文档范围，再调用 `internal/extensionbridge/tag_scope.go` 的 `ResolveTagScope`。Host 侧 `extensions/taggov/retrieval_scope.go` 的 `ExcludedDocumentIDs` 按人工标签 OR、`gov:state:*` 生命周期、业务族和关系事实匹配，未知、跨租户、跨库、未映射及空候选均返回不兼容；`extensions/bridge/retrieve.go` 的 `NewTagScopeHandler` 注册于 `extensions/bridge/server.go` 的 `POST /bridge/resolve-tag-scope`。搜索桥接在 `internal/application/service/chat_pipeline/search_parallel.go:231` 增加 `hasResolvedTagTargets`，`enumerateAuthorizedDocuments` 接受同租户、无 `TagIDs`、已有非空 `KnowledgeIDs` 的已解析 `SearchTargetTypeKnowledge`，因此标签范围可进入既有 M2 门禁，安全边界不扩大。

回归证据：`tmp/p5-2-20261129/core-p5-2-targeted.log` 覆盖 `internal/application/service/chat_pipeline` 和 `internal/extensionbridge`，退出 0；`tmp/p5-2-20261129/service-targeted.log` 的标签目标子集测试退出 0；`tmp/p5-2-20261129/ext-full.log` 的扩展全量 38 行全部为 `ok` 或 `[no test files]`，退出 0；模块边界 333 个导入通过，脚本测试 58 项通过、4 项跳过。根模块全量 `core-full.exit` 为 1，失败集中在与 P5-2 功能无关的 Windows 环境基线（TempDir 清理、`/bin/bash` 路径、file URI 和 SSRF 等，另含仓库内 tmp scratch 包），摘要见 `tmp/p5-2-20261129/core-regression-summary.txt`，不冒充全量通过。

合成桌面 E2E：`python -B tmp/p5-2-20261129/p5-2-tag-consumer.py` 退出 0，日志 `tmp/p5-2-20261129/p5-2-e2e-final.log` 输出 `PASS: tag scopes resolve; unknown and empty scopes fail closed`，`tmp/p5-2-20261129/evidence.json` 为 `status=passed`。原生列表 OR 过滤全部 3 篇、state 2 篇、人工标签 1 篇、并集 2 篇；state 问答 prompt 17,065 字符；历史会话回放 17,339 字符；人工标签 16,639 字符；混合标签 17,021 字符；Agent 搜索工具输出 1,900 字符；未知标签和空授权分别返回含 tag-scope 拒绝的 1,301／1,272 字节响应。执行上下文同时保留 `tag_ids` 与 `tag_scopes`。

标签显示层按用户要求保持在数据库之外：`frontend/src/utils/tagDisplay.ts` 的 `describeTag`／`tagDisplayName`／`tagDisplayTitle` 保留业务标签原名，将 `gov:state:*` 映射到现有 `workbench.states` 中文状态，将 `gov:family:*`、`gov:relation:*`、`gov:domain:*`、`gov:parse:*` 映射到独立字典，未知治理值显示原始名并标记未配置映射。六个 locale 已加入 `knowledgeBase.tagDisplay`，已接入文档卡片、文档列表、标签管理、筛选、选择器、FAQ、上传确认、知识库、文档内容和输入框等显示点；`tagDisplay.test.ts` 6/6、`npm run check-i18n` 16/16、`npm run type-check` 与 `npm run build` 均退出 0；全量 `npm test` 共 2,662 项，2,657 通过、3 个已知 POSIX shell 环境失败、2 跳过，日志 `tmp/p5-2-20261129/frontend-test-final.log`。

新候选位于 `tmp/p5-2-20261129/new-candidate/LanRAG Lite`，清单 `tmp/p5-2-20261129/new-candidate/manifest.json` 和校验 `SHA256SUMS.txt`（699 项）；前端资源已用当前 `frontend/dist` 重建并同步到生产 `web/` 与候选 `resources/web`（保留 Lite 产品标志与阅读引擎配置），部署记录见 `tmp/p5-2-20261129/frontend-deploy.json`。候选 GUI 烟测亦通过：启动器拉起 `LanRAG Desktop.exe`，窗口标题 `LanRAG Lite`、可见且为 1280x800，Core HTTP 200、Host readyz 200，关闭后 launcher 退出 0、8090 释放；证据 `tmp/p5-2-20261129/candidate-window/evidence.json` 与截图 `tmp/p5-2-20261129/candidate-window/window-screen.png`。候选构建时的源码基线为 `5d79fdce1785402bc57d627078f0e08c4d17794c`，`resources/REVISION` 同步为该值；四个二进制 SHA256 为 `LanRAG Desktop.exe 23b6f1cd36f6729a63852c57dfb25191fca9e9cff6d35ccf7adf956362e43776`、`LanRAG Lite.exe ca29c66849a4a1cbf7f9993e660343fc667553d4f262a8362905838bf986a4ed`、`extension-host.exe 7c8adc238b81f8e82b5c467b420db9364cec32ecb9273b69d15c114903c4ba43`、`model-supervisor.exe cc02bb7fbec61939a48d8706eb099cf27e32248df69e7c5b454a6e0a22a4c1c1`。构建脚本 `tmp/p5-2-20261129/build-p5-2-candidate.sh` 退出 0，差异记录见 `tmp/p5-2-20261129/new-candidate/diff-from-frozen.txt`。构建会话的独立环境探测见 `tmp/p5-2-20261129/independent-environment-probe.json`（`Get-VM` 无 VM 返回、Hyper-V 目录访问拒绝、Hyper-V Administrators 无成员、C:/D: 未发现 VHDX/VHD/VMX/QCOW2/ISO、Windows Sandbox 不存在、无替代用户凭据）。独立环境验收结论见下文用户确认；冻结性能对照的进展见 [SQLite 验收](sqlite-driver-compatibility.md)。

### 全量基线差异

| 日志 | 对照结果 | 验收状态 |
| --- | --- | --- |
| 冻结源码／候选前端 | 两次均退出 1，各 2,656 项测试，2,651 通过、3 失败、2 跳过。三个失败的测试名、错误码和系统签名一致，涉及 MSYS Bash `0xC0000022` 与 POSIX 命令测试状态 `3221225794`。 | 已完成现有日志的错误签名对照。 |
| 冻结源码／候选 Go | 基线退出 1；候选全量回归退出 0，`tmp/p5-1-next/test-signatures/go-candidate-full.log` 共 38 行全部为 `ok` 或 `[no test files]`，同目录 `go-candidate-full.exit` 内容为 0。基线日志的 24 个失败名（含子测例）涉及 `business`、`corrections`、`parser`，属既有环境差异，不再作为候选缺完整退出记录。 | 候选全量通过；基线差异保留说明。 |

原始日志保留于 `tmp/p5-1-next/test-signatures`。恢复验收摘要位于 `tmp/p5-1-next/restored-acceptance-comparison.json`。

## P5-2 用户独立 Windows 验收（2026-11-29）

用户在会话中确认已自行完成 P5-2 独立 Windows 验收，结论为实际可行、可靠，并授权推进后续任务。P5-2 据此结项。当前工作区复核本阶段 NSIS 安装包 `tmp/p5-2-20261129/LanRAG-Lite-windows-amd64-setup.exe` SHA256 为 `48c945fd1a9559f0bceae5681f79aff22649867b7058bd1ff440c1081929a035`。标签端到端、Core 定向和扩展全量测试的退出记录均为 0。独立环境的逐项原始日志未附在会话中，证据来源记录为用户验收确认。

用户随后接受 P5-3 单库性能结论，取消 P5-4 历史数据回测，授权进入 P5-5。P5 继续待放行。

## P5-5 真实文件与生产依赖初验（2026-11-29）

在用户指定的本地目录清点到 1 份 PDF 和 18 份 DOCX。使用 P5-2 候选的 Extension Host，SHA256 为 `7c8adc238b81f8e82b5c467b420db9364cec32ecb9273b69d15c114903c4ba43`。MinerU 4.0.1 实例、凭证、解析状态和文件存储均在本地隔离目录中。原始样本以固定测试文件名发送到回环服务，报告仅保留格式、计数、校验值和状态码。测试结束后清理自有进程和隔离文件。

| 检查 | 结果 | 证据 |
| --- | --- | --- |
| 真实 PDF，经候选 Host | 17 页原件和 1 页派生副本都返回 HTTP 422 `pdf_preflight_failed` | `pdf-parser-evidence.json`、`pdf-first-page-evidence.json` |
| 真实 PDF，MinerU 依赖对照 | 本地 `flash/txt` 对原件生成 17 页、1 份 Markdown、schema 2.0 的 ZIP，对派生副本生成 1 页。Python 网络审计的非回环尝试为零 | 同上，诊断脚本退出 0 |
| PDF 预检排查 | 原件页内容至少含 249,459 项操作符和操作数，超过代码总预算 200,000。首页副本也失败，具体失败分支仍待确认 | `pdf-preflight-budget-diagnostic.json` |
| 合成 PDF 正负控 | Host 上传 204、解析任务完成，跨文档和跨租户均为 403。归档返回 503 `artifact_commit_failed`。重启 Host 复用同一任务，停 MinerU 后查询返回 503，恢复后代理健康检查通过 | `pdf-control-evidence.json` |
| DOCX 组件预检 | 16 份读出正文或表格，其中 13 份含表格。1 份扩展名为 DOCX、文件头为 OLE，另 1 份正文无文字、表格或绘图。DocReader 50051 未监听，Docker Desktop API 返回权限拒绝 | `docx-component-evidence.json` 与文件结构检查 |
| 本地模型依赖 | 使用候选内 llama.cpp 和本地 GGUF，CPU 模式回环探测。Qwen3 Embedding 返回 2,560 维向量，Qwen3 Reranker 返回两条有效评分 | `local-model-evidence.json`，探测退出 0 |

证据保存在 `tmp/p5-5-20261129`。Core 无界面构建和 PDF 预检定向诊断被自动审批以潜在 Visual Studio 遥测外发风险拒绝。已有 P5-2 归档中，基线与候选的 23 个 Core 失败包及 481 个测试名一致。候选前端有 2,657 个通过、3 个失败，失败涉及 Git for Windows POSIX Shell。该次比较属于 P5-2。P5-5 当前卡在真实 PDF 入库和 DocReader 服务，索引、RAG、Agent、MCP、反馈和治理联合验收待继续。

### P5-5 真实 PDF 修复复测（2026-11-29）

初验的两份样本均在内容扫描前失败。它们声明 PDF 1.3，图形状态字典使用了 PDF 1.4 的透明度字段 `ca`。Host 针对 `ca` 和 `CA` 的明确版本错误在内存中按 1.4 重新执行严格校验，保留原件字节。兼容路径须检测到文本才可路由 `flash/txt`。内容扫描上限由 200,000 个 token 提至 500,000，保留 3 秒、解码大小及深度限制。原件 17 页及派生副本 1 页均检出文本层。

Windows 归档测试复现了 `os.Root.Rename` 返回 `ERROR_INVALID_HANDLE`。Windows 路径通过根目录句柄定位，使用同一目录内禁止覆盖的 `MoveFile` 发布。归档确认仍须等文件发布和 SQLite 登记成功。

| 检查 | 结果 |
| --- | --- |
| 原件与解析产物 | 隔离端口的 Windows Host 使用相同的 `host.Serve` 运行时。真实原件上传返回 204，经真实 MinerU 4.0.1 生成 17 页及 1 份 Markdown，归档下载返回 200。 |
| 持久化与权限 | `middle.json` 与 ZIP 中的原始字节一致，manifest 的 SHA256 匹配，SQLite 有 1 条归档记录。跨文档、跨租户均为 403。Host 重启后复用同一任务并返回相同归档。 |
| 服务中断 | MinerU 停机期间 Host 返回 503。重启后代理健康检查通过。该 MinerU 进程使用内存任务状态，旧任务在 MinerU 返回 404，Host 返回 503。Python 非回环网络尝试为零。 |

机器记录为 `tmp/p5-5-20261129/pdf-real-final-repair-evidence.json`，复测退出码 0。以 `16601c14c` 和当前修复构建的正式入口 Host 产物为 `tmp/p5-5-20261129/extension-host.exe`，SHA256 为 `da4ce386e7d625ba080dd0be7b6021ba3d8010a3c334aa0f7511858ddbad54cc`。原冻结安装包未覆盖。用户报告已安装环境的 DocReader healthy。桌面整链路尚待升级后验收，包括重新解析、索引、RAG、Agent、MCP、反馈和治理。P5 继续待放行。

### P5-5 安装包重建、升级与桌面联合验收（2026-11-29）

| 项目 | 结果 |
| --- | --- |
| NSIS 安装包 | 以 P5-2 候选为基线，替换为本轮修复构建的 Host 和前端构建产物，保留原 `config.js`。最终包 `tmp/p5-5-20261129/LanRAG-Lite-windows-amd64-setup.exe`，217,677,183 字节，SHA256 `7cf48b667afb050b9857e7f38c82c8a053cb195d94e02e10b3107d504758c365`，`nsis-build.exit=0`。宿主 Host 为 `tmp/p5-5-20261129/extension-host-final.exe`，SHA256 `d5b83edf0f91e2d3be647d478329280edb5b9ce0a917ec73ed436f3e20601058`；桌面二进制未重编，`REVISION` 仍为 `5d79fdce1785402bc57d627078f0e08c4d17794c`。 |
| 版本与测试记录 | 扩展 gofmt、build、test、vet、模块边界门禁及 unittest 均退出 0（58 tests、4 skipped）；前端 i18n、type-check、build 退出 0；`npm test` 在补入 Git for Windows `usr/bin` 后重跑退出 0（2663 tests、2661 pass、0 fail、2 skipped）。`git diff --check` 退出 0，工作区仍有 19 个已修改文件且无 `internal/` 改动。 |
| 已安装版升级 | 升级前完整备份 profile 到 `tmp/p5-5-20261129/backup-before-upgrade`；静默升级 `INSTALL_EXIT=0`，已安装 Host SHA256 与候选一致，其他三个二进制与 `REVISION` 未变，profile 数据库完整。工作区 `web` 与安装包 `resources/web` 的入口 SHA256 均为 `893ee4d802298b30553d425cb766b094bcc2cc113dae9ac3e05390dfbc294f49`。 |
| DeepSeek 连接 | Clash fake-ip 将 `api.deepseek.com` 解析到受限段 `198.18.0.145`；已在 `%LOCALAPPDATA%/LanRAG Lite/.env.lite` 追加 `SSRF_WHITELIST_EXTRA=api.deepseek.com`，重启后 core.log 确认白名单生效，定向 Go 校验通过。用户随后确认 UI「测试连接」已成功。证据见 `docs/evidence/ssrf-deepseek-whitelist-2026-11-29.md`。 |
| 真实 PDF 重新解析与索引 | 首次重解析因 8081 Embedding 未启动而失败；以候选内 llama-server 和 `Qwen3-Embedding-4B-Q6_K.gguf` 在 8081 启动 Embedding 后重试，`POST /api/v1/knowledge/48f9ee46…/reparse` 返回 200。终态 `parse_status=completed`、`enable_status=enabled`、`summary_status=completed`、`storage_size=51407`；`chunks` 48 条且 `index_status=ready`；`lite_embeddings` 165 条，维度均为 2560。生命周期仍为 active，事件 85/86 为 `lifecycle_initialize` 与 `lifecycle_parse_completed`。 |
| 桌面联合验收 | `scripts/test-windows-lite.ps1` 经 PowerShell 7 退出 0：Core `ok`、Host `ready`、`StorageMode=separate`、知识库 1、机器密钥 ID 4、未知文档拒绝、MCP 工具可见、匿名 MCP 401。KB 范围语义检索返回 5 条命中；显式 `knowledge_ids` 因机器密钥权限被 403（能力限制，不作通过）。MCP `query_related_docs` / `search_archived_documents` 均安全拒绝且无正文泄漏。`correction-sources` 返回 200、`sources=[]`。`before_retrieve`：active PDF 允许 1、stale 跨库/跨租户 403、未知文档 `deny_all=true`。反馈写入路径因无原生登录 JWT 未触发，`ext_qa_feedback/ext_feedback_events/ext_feedback_corrections` 均为 0。 |

证据副本在 `tmp/p5-5-20261129/post-reparse-db`，脚本与日志包括 `start-embedding-direct.ps1`、`reparse-pdf.ps1`、`final-joint-acceptance.ps1`、`lite-acceptance.log`。P5 仍待正式放行；P6/P7 未开始。
