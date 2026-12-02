# 原生标签治理 TG-04 安装与核验（2026-12-02）

依据 [原生标签治理 v1.0](../design/LanRAG-Next-Native-Tag-Governance-v1.0.md) 第 10 节。本轮只做 Windows 安装版部署与只读核验，不改源码；构建脚本与安装目录在仓库外（`tmp/tg04-20261202`、`D:\LanRAG Lite`）。

## 版本与范围

- 源码 HEAD `b778fb4aad466ee79a35470ab0a97ce615721304`（`sync/v0.9.1`），即 TG-03 提交。
- 安装目录 `D:\LanRAG Lite`；改动前整目录备份 `D:\LanRAG Lite\backup-20261202-2351`（534 MB，含 `resources/web` 与 4 个可执行文件）。

## 构建

- Lite 发布参数：`EDITION=lite`、`GOWORK=off`、`GOFLAGS=-mod=readonly`、`-trimpath -ldflags=-H=windowsgui`；`CGO_ENABLED=0` 构建 `./cmd/desktop-launcher`、扩展模块的 `./cmd/extension-host` 与 `./cmd/model-supervisor`。
- Desktop：`CGO_ENABLED=1`、tags `desktop,sqlite_fts5,production`，ldflags 注入 `Edition=lite`、`Version=0.9.0`、`CommitID=b778fb4aad466ee79a35470ab0a97ce615721304`。
- `sqlite3.h` 取自 `github.com/mattn/go-sqlite3@v1.14.50/sqlite3-binding.h`。MSYS gcc 会静默丢弃 `-IC:/...` 形式的包含路径，必须用 `-ID:/LanRAG-Next/tmp/tg04-20261202/include`，否则 sqlite-vec 报 `sqlite-vec.h:7:10: fatal error: sqlite3.h: No such file or directory`。

| 产物 | sha256 |
| --- | --- |
| `LanRAG Desktop.exe` | `094bb82507d4053ee2565ad79188e0ed30700809478c6596ce3e291ee63954b2` |
| `LanRAG Lite.exe` | `e87588f228b62bd526b914a146fd3250f3b7000b02ce756e29c28d532359e67d` |
| `extension-host.exe` | `332401a06f74368bf741e54ea0569c5a711bae79410c90eef89c5a81bf40ed17` |
| `model-supervisor.exe` | `6d59d7430815d3a7a7602221ed8b4690c7f7ac5a2ce4093087631f35a51925e2` |

## 部署与产物一致性

- 前端用 `frontend/dist`（`npm run build` 退出 0，✓ built in 51.27s）覆盖 `resources/web`；`resources/config.js` 末尾追加 `window.__RUNTIME_CONFIG__ = { ...window.__RUNTIME_CONFIG__, LANRAG_LITE_PRODUCT: true };`。
- 写入 `resources/REVISION` = `b778fb4aad466ee79a35470ab0a97ce615721304` 与 `resources/SOURCE_STATUS`（source／branch／build／web 四行）。
- 服务端实际返回的 `index.html` sha256 `c1bbefd3d9930573af3946c3e3f28dc4cced0e65c61e46ba1ac5d3225c1a6ae6`、`assets/GovernanceHealthPanel-kVIsCfab.js` `0b378697b3759fab9e19339c2f8b30014ee2fa5612c76292ac6cd846f26ae049`、`assets/LifecycleView-sv2jCwzl.js` `981cec55503a07f6f636bc9ae860f36a1cb2e567f54095830d9c78b88e6dc7b6` 均与 `dist` 同名文件一致；`assets/tdesign-icon-offline-CqT7P3F8.js` 中 `outboxBlockedDocuments` 出现 6 次，对应六语。

## 启动与探针

- `LanRAG Lite.exe` 启动后拉起 `LanRAG Desktop.exe`（`cmd/desktop/installed_windows.go:98` 设 `WEKNORA_WEB_DIR=resources/web`），core 监听 `http://127.0.0.1:61625`。
- `GET /` 200；`GET /healthz` 401（未带鉴权）；`GET http://127.0.0.1:8090/bridge/healthz` 返回 `{"status":"ok"}`。
- `core.log` 新增内容只有既有 LocalSandbox 限制（`backend.go:20`：windows backend not implemented），无启动错误。

## 管理接口只读核验

请求：`POST http://127.0.0.1:8090/management/lifecycle`，头 `Authorization: Bearer <management_key>`（取自 `%LOCALAPPDATA%\LanRAG Lite\agentrag-desktop.json`）与 `X-AgentRAG-Bridge-Version: 1`。

- `{"action":"governance_health","tenant_id":1,"knowledge_base_id":"708fd159-5fb9-4025-abcd-6096168d2a7c"}` → `outbox`：`pending=0`、`processing=0`、`dead=0`、`blocked=12`、`blocked_documents=6`、`oldest_pending_seconds=0`；`tag_failures`：`total=12`、`last_reason="tag_precondition: canonical tags missing: gov:state:active"`、`last_occurred_at=2026-11-29T09:59:01Z`；`tags`：`ready=false`、`missing=[gov:state:pending, gov:state:scheduled, gov:state:active, gov:state:stale]`。
- `{"action":"document",…,"document_id":"4ea7dad6-759b-4de1-b417-e4945ffc0c61"}` → `governance`：`state=active`、`verified=true`，无 `last_synced_at`。
- `last_synced_at` 无线上样本：桌面配置只包含库 `708fd159-…`，而 `agentrag_ext.db` 的 `ext_projection_outbox` 现存 `dead=86`／`done=7`，done 行全部属于未配置库，按库查询返回 403 `scope_not_configured`。该字段只有单元测试覆盖。

## 桌面界面核验（治理健康）

工作台「治理健康」页实测：

- 范围条带：`确认范围 708fd159-5fb9-4025-abcd-6096168d2a7c`、`已阻塞 12`，右侧提示「仅当前知识库；缺项为零只代表目录就绪。」
- 标签前置条件卡：`缺少标签`，待处理／待生效／生效中／已过期四项均标缺。
- 投影队列卡：待处理 0、处理中 0、已阻塞 12、已死信 0、`涉及 6 份文档`、`标签目录就绪后可重试`、最久待处理 0s。
- 标签同步失败卡：已记录 12 次失败、`tag_precondition: canonical tags missing: gov:state:active`、最近失败 2026/11/29 17:59:01。

界面数值与管理接口一致，确认范围与阻塞数量排在三张明细卡之前。

![治理健康范围条带与三张明细卡](native-tag-governance-tg04-health-2026-12-02.png)

### 切换英文后的同一页面

设置 → 常规设置 → 语言选 English（提示 `Language settings saved`），同一治理健康页读作：

- `Confirmed scope 708fd159-5fb9-4025-abcd-6096168d2a7c`、`Blocked 12`，提示 `This knowledge base only; zero missing items means the catalog is ready only.`
- `Tag prerequisites`：`Missing tags`，`Pending`／`Scheduled`／`Active`／`Expired`。
- `Projection queue`：`Pending 0`、`Processing 0`、`Blocked 12`、`Dead 0`、`Affects 6 documents`、`Retry becomes available when the tag catalog is ready.`、`Oldest pending: 0s`。
- `Tag sync failures`：`12 recorded failures`、`tag_precondition: canonical tags missing: gov:state:active`、`Last failure: 11/29/2026, 5:59:01 PM`。

![英文界面下的治理健康](native-tag-governance-tg04-health-en-2026-12-02.png)

同一语言下打开文档抽屉，治理同步条带读作 `Association Verified`、`Last synced Not synced yet`、`Affected categories None`、`Open governance health`，与该库无 `last_synced_at` 的事实一致。

![英文界面下的抽屉治理同步条带](native-tag-governance-tg04-drawer-en-2026-12-02.png)

## 六语键核验（源文件）

| 语种 | `healthScope` | `outboxBlockedDocuments` |
| --- | --- | --- |
| zh-CN | 确认范围 | 涉及 {n} 份文档 |
| zh-TW | 確認範圍 | 涉及 {n} 份文件 |
| en-US | Confirmed scope | Affects {n} documents |
| ru-RU | Подтверждённый охват | Затронуто документов: {n} |
| ko-KR | 확인 범위 | 문서 {n}건에 영향 |
| ja-JP | 確認範囲 | {n} 件の文書に影響 |

## 未验证与限制

- 桌面端已实测简体中文与英文切换；繁體中文、Русский、한국어、日本語只核对了键与译文，未做运行时切换。键盘操作、窄屏与读屏未验收。
- TG-04 要求的双模式对账、版本错配与回滚演练未执行；本轮只做安装、启动与只读核验。
- 安装目录与 `tmp/` 构建脚本未纳入版本库；回滚点为 `backup-20261202-2351` 整目录。
