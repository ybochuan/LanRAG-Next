# LanRAG Lite：本地补丁与安装版验收

供 Windows 本机 Codex/DSH 执行。补丁核对基线为 `sync/v0.9.1` / `2e4f03a55cbad97b6b41bbd46f4a75ee7a60f897`；这是比对点，不是让当前工作区退回该提交。本文不包含实测结果，也不授权安装、覆盖程序、提交或推送。

## 1. 先核对，再应用

在本机 `D:\LanRAG-Next` 运行：

```powershell
Set-Location 'D:\LanRAG-Next'
git branch --show-current
git rev-parse HEAD
git status --short --untracked-files=all
git diff --stat
git diff --cached --stat
```

分支不是 `sync/v0.9.1` 就停，不切换或清理工作区。读 `AGENTS.md` 和目标路径下的规则。核对当前提交、安装记录和待应用文件的哈希；如 HEAD 已变化，先确认补丁语义是否已存在。

| 应用顺序 | 补丁 |
| --- | --- |
| 先 | `lanrag-sidebar-wordmark.patch` |
| 后 | `lanrag-login-browser-brand.patch`（依赖前一个补丁加入的 SVG） |
| 分别检查 | `lanrag-product-copy.patch`、`lanrag-windows-lite-app-icon.patch`、`lanrag-workbench-relation-draft-guard.patch`、`lanrag-model-supervisor-action-isolation.patch` |
| 单文档重解析 | **只使用** `lanrag-workbench-single-reparse-v2.patch`；不叠加旧的 `lanrag-workbench-single-reparse.patch`。旧版已应用时，先核对现状，仅补 v2 缺失的语义。 |

逐份处理，不批量覆盖。把 `$patch` 设为该补丁的绝对路径：

```powershell
git apply --stat -- "$patch"
git -c core.whitespace=cr-at-eol apply --check -- "$patch"
# 只有正向检查通过、审核变更且确认未重复，才运行：
git -c core.whitespace=cr-at-eol apply -- "$patch"
# 正向检查失败时用下面命令辨别是否已应用；只检查，不实际反向应用：
git -c core.whitespace=cr-at-eol apply --reverse --check -- "$patch"
```

- 反向可检查且语义一致：记「已包含」，跳过。正反皆失败不一定是冲突，也可能已部分合入、上下文变化，或 CRLF/LF 不同。
- 查 `git ls-files --eol -- <路径>`、`git check-attr text eol -- <路径>`、`git diff -- <路径>`。补丁自身的 CRLF 上下文也要保留，尤其是含二进制的补丁；不经文本编辑器重存。只在临时副本排查换行差异；如确认为部分合入或上下文变化，按实际代码逐 hunk 补缺，保留现有改动及原文件换行。不要用 `--ignore-whitespace`、`--reject` 或全文件换行改写强行应用。
- 执行 `git diff --check`、`git diff --cached --check`、`git status --short --untracked-files=all`；逐份检查文件和二进制资源是否齐全。无法确认重叠时记录并停该份；不 reset、不覆盖已有编辑、不自动提交或推送，更不强推。

## 2. 生成候选，备份后原位升级

1. 在 `frontend/` 跑补丁定向测试、`npm run check-i18n`、`npm.cmd test`、`npm.cmd run type-check`；在仓库根目录按 [Windows Lite 构建步骤](Windows-Lite-Desktop.md) 运行 `scripts\build-windows-lite.ps1`，输出到新的 `tmp` 候选目录。记录前端构建、安装器 SHA-256、`resources\REVISION`、`resources\SOURCE_STATUS` 和 `resources\web\index.html` 的 SHA-256；工作区有补丁时，不能只报 HEAD。
2. 正式更新前先确认覆盖授权。正常退出 Lite，确认 Desktop/Core、Host 和模型管理器已退出；按 [发布与回滚](REL-04-发布与回滚.md) 备份旧安装目录、旧安装包和当前 profile（设置、Shared SQLite 与同一恢复点的 WAL/sidecar、profile 内文件），检查备份与数据库完整性。实际路径从当前安装核实，不按猜测复制。真实库只记只读基线（库数、文档数、设置）；仅复用已确认 ID 的验收库及合成数据，样本已存在就复用。
3. 不卸载、不清缓存/清库、不执行数据库迁移命令，直接用新候选覆盖安装。由开始菜单启动，核对安装目录中的版本、首屏实际引用的 Web 资源/哈希、Core 及 Host 就绪（Host `/bridge/healthz` 为 200、`status=ok`），再核对原 profile/设置和真实库只读基线。包错、哈希不符、启动或 profile 检查失败即停，不跑写入用例。若需回退，先保护当前状态并按运维文档验证配对的旧程序和备份副本；不擅自拿旧 profile 覆盖升级后的数据。
4. 本表安装版主验收必须从已安装的 **原生 WebView2** 执行。Chrome/Edge、mock、API 直打、单测、离线资源/图标提取均在证据中单列，不代替安装版界面和已安装实例的请求。没有 WebView2 调试入口时优先使用本机 Core/Host/模型管理器日志；无可靠请求计数时把该断言记为未验，不改正式实例以开放调试端口。

## 3. 一次点验清单

| 项目 | 操作与通过条件 |
| --- | --- |
| 品牌与图标 | 原生窗口中侧栏展开/折叠切换，浅/深色均保持已定稿流线 `LanRAG` 字标和小 `Lite` 徽标，不把独立机器人图标放回侧栏；窄窗不裁切。测试账号/独立 profile 核对登录页及中英文产品文案，不改真实登录设置。网页标签/favicon 与 embed 入口另用同产物浏览器辅助检查，不折算为原生标签验收。核对安装文件中 `LanRAG Lite.exe`、`LanRAG Desktop.exe`、安装器、卸载器和 Windows 开始菜单、任务栏、应用列表的蓝橙小助手图标；看卸载器图标不必执行卸载。外观出入先区分 PE 资源和系统缓存。不得改 WeKnora Cloud 等真实上游名称或历史存储键。 |
| 模型并发隔离 | 准备未被正常问答/索引使用的 A/B 两个测试实例，独立回环端口并用可用的小模型或受控测试夹具。A 操作尚在途时立即对 B 启停（如先让 A、B 同时启动，再让二者先后反向启停）；同实例忙碌时不可重复发起，另一实例仍可操作。确认两实例状态、错误提示、日志/连通性不串；记录各实例标识和请求时间，结束只停止此次测试实例。没有两实例、在途重叠或可信日志就逐项注明未验。 |
| 关联 ↔ 业务族草稿保护 | 用同一验收库的既有关联和同族旧版，分别从关联详情、业务族关系详情制造未保存条款草稿，再朝另一侧跳转。两方向分别验：有草稿时跳转被拦住并提示，仍在原位置且草稿完整、没有被保存；先用页面现有方式保存或放弃，再重新点击并核对目标记录。没有草稿时正常直达。再次点固定版本入口，核对端点/记录/版本 ID 仍为指定旧版，不静默切到当前版；旧版原件不可读按现有提示，不能写成正文通过。缺任一方向的可编辑入口或样本，记录实际角色与未验项。 |
| 单文档失败重解析 v2 | 在验收库复用一份实际 `failed` 的合成样本；操作前记录原知识 ID、状态和同库其他文档 ID/状态。打开该失败详情，仅对该文档触发重解析并在请求未结束时重复点击。证据应只有一次 `POST /api/v1/knowledge/<原ID>/reparse`，不新建/重传文档、不切库、不触发批量请求；比较其他文档及队列无本次操作的副作用。动作被接受与最终解析成功分列（没有可用解析器就记录真实终态）。 |
| 重解析负例 | 仅在受控夹具模拟请求超时/响应不明：不得自动再发 POST 或提前报成功；先通过原 ID 回读状态，记录是否仍未知。仅在可控条件验证非 failed、无原件等边界的实际行为；没有安装版可安全控制的样本就记为「自动化」或「未验证」，不在真实库找失败样本。 |

Lite 是单用户模式；注明实际本地账号角色。第二账号撤权、多人角色差异记「不适用（Lite）」，不是通过。不抓取或保存 token、真实文档正文、模型密钥；需要人工操作的项目集中完成，不逐步截图。

## 4. 证据和结论

在 `docs/evidence/` 新建本次本地记录，并把实际状态回填本地 `TASK_BACKLOG.md`（不改旧结论、不提交、不推送）。建议每行「用例｜安装版 / 同源浏览器 / 自动化｜通过 / 失败 / 跳过 / 未验 / 不适用｜样本/实际角色｜关联日志、请求计数或失败原因」，附候选哈希、版本、备份路径、回滚条件、测试命令和退出码。不要把夹具、只读检查或无样本写成安装版通过。
