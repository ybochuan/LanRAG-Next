# 重解析后立即刷新“文档不存在”误提示：复现与修复（2026-12-10）

## 1. 结论

“文档不存在或已不在当前知识库中”是**界面映射错误**，不是原生读取链路空窗。

- 重解析接口返回 200 后，原生文档始终存在：同一 id、同一 knowledge_base_id、`deleted_at` 为 null，状态从 `pending` 在 7 ms 内变为 `processing`。
- 治理记录查询返回 404：`extensions/management/lifecycle.go:68-75` 在 `snap.Current.State == ""` 时返回 `errNotFound`，`extensions/management/server.go:221-223` 映射为 HTTP 404、code=`document_not_found`。404 表示治理记录缺失，不表示原生文档不存在。
- 修复前的 `frontend/src/views/lifecycle/LifecycleView.vue` 在 `loadDocument` 的 catch 中只把 404 当作“原生解析失败”来二次确认；当原生文档处于 `processing` / `pending` 时返回 false，随后落到 `errorMessage` 的通用 404 文案，显示成“文档不存在”。修复后按原生状态区分：`failed` 仍进入“原生解析失败”，`processing` / `pending` 显示“原生知识库正在解析该文档，请稍后重新载入。”。

## 2. 复现环境与数据

- 候选 payload：`tmp/release-windows-a02a343cb-02/LanRAG Lite`，核心 URL `http://127.0.0.1:53311`。
- 专用夹具 profile：`tmp/acc/fix/profile`（从日常 profile 备份生成，仅测试数据）。
- 文档：`6cbe9c9e-cdbd-4b61-9763-1df835081f93`（`WB-Sample-01.txt`），知识库：`468bdeb9-67f6-4211-98b6-7919ccde7bda`。
- 复现脚本：`tmp/acc/repro_reparse_refresh.py`；原始记录：`tmp/evidence/reparse-refresh-race-2026-12-10.json`；脱敏摘录：`docs/evidence/windows-lite-reparse-refresh-race-2026-12-10.json`。

## 3. 时间线

| 时刻 | 原生文档 | 治理记录 | 说明 |
|---|---|---|---|
| 重解析前 | GET 200，parse_status=`failed`，deleted_at=null | GET 404 `not_found` | 文档一直存在，只是没有治理 current 记录 |
| POST `/api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse` | 200，响应 parse_status=`pending` | — | request_body={}，原 id / 原库 |
| +7 ms | GET 200，parse_status=`processing`，同 id / 同库 / deleted_at=null | GET 404 `not_found` | 读取链路正常；治理记录仍缺失 |
| 之后再次读取 | GET 200，parse_status=`processing` | GET 404 `not_found` | 不是瞬时传输空窗 |

## 4. 代码修复

- `frontend/src/views/lifecycle/LifecycleView.vue:1390-1398`：新增 `nativeParseStatus(scope,id)`，返回 `isSameNativeDocument` 成立时的 `parse_status`；`nativeParseFailed` 复用该函数，仅当状态为 `failed` 时返回 true。
- `frontend/src/views/lifecycle/LifecycleView.vue:1449-1457`：404 时先读取原生状态；`failed` 设置原生解析失败目标；`processing` / `pending` 设置 `workbench.errors.nativeParseProcessing`；其他错误仍走 `errorMessage`。
- 六个 locale 新增 `workbench.errors.nativeParseProcessing`：zh-CN“原生知识库正在解析该文档，请稍后重新载入。”，zh-TW/en-US/ru-RU/ko-KR/ja-JP 均有对应译文。
- `frontend/src/views/lifecycle/component.test.ts` 新增测试 `detail 404 maps a still-processing native document to parse-in-progress, not not found`，遍历 `processing` / `pending`。

## 5. 验证

- 修复前仅新增测试运行：66 tests，65 pass、1 fail；失败 actual=`文档不存在或已不在当前知识库中。`，expected=`原生知识库正在解析该文档，请稍后重新载入。`。这直接复现了误提示。
- 修复后同一测试文件：66/66 pass。
- 前端全量 `npm test`（PATH 前置 Git for Windows 的 `usr/bin`）：tests 2845、pass 2842、fail 0、skipped 3。
- 原 3 个 POSIX shell 用例定向补跑：12 tests、12 pass、0 fail。
- `npm run type-check` 退出 0；`npm run check-i18n` 16/16 pass；`npm run build` 退出 0（保留既有 vendor chunk 循环/体积警告）。
- 未验证边界：本轮只提交源码与前端构建产物，未重新生成 Windows 安装包，也未再次覆盖安装；已安装版仍为 `a02a343cb` 的候选包，不含该 UI 修复。原生 WebView2 修复后视觉复验因此未做，待下一次构建/升级时补验。

## 6. 证据文件脱敏

推送前扫描 `f0df30136` 的 33 个证据文件（26 PNG + 5 UIA TXT + 证据文档 + TASK_BACKLOG）：

- 5 个 UIA TXT 的测试账号与邮箱标签已替换为 `[redacted user]` / `[redacted account]`；两条仅证明界面状态，不影响页码断言。
- 21 张原生截图裁掉左侧 117 px、顶部 25 px 桌面区域，避免带出桌面文件名；`windows-lite-a02a343cb-sidebar-dark.png` 裁掉底部 55 px 账号区。
- 证据文档中的本机安装路径改为 `%LOCALAPPDATA%/Programs/LanRAG Lite`。
- 未发现密码、JWT、API key、Bearer token 或真实文档正文；截图内容均为夹具知识库与样本文档。
