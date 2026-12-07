# 文档关联的当前文件与依据版本

2026-12-07 在 Windows `D:\LanRAG-Next` 实施。分支为 `sync/v0.9.1`，`git rev-parse HEAD` 为 `56fd02b7348b8304f25b074153df85a8c04714db`，`git describe --tags --always` 为 `batch6-172-g56fd02b73`。本轮开始时工作区已有未提交改动（六语 locale、`BusinessView.vue`、`DocumentReaderView.vue`、两份定向测试、`TASK_BACKLOG.md` 和本文件），均已保留；首轮验收未改前端源码，只修改本文件、把候选 Web 部署到 Lite 安装目录，并在验收库补最小样本。第一轮前端改动随本轮一并核对并单独提交（`9a58f0920`），未推送。22:20 起按 m00762 做了后续修复，修改六语 locale、`BusinessView.vue`、`model.ts` 和 `component.test.ts`，未改全局 i18n，尚未提交。

## 源码映射与改动

| 路径 | 证据与本轮行为 |
|---|---|
| 快捷关联 | `DocumentReaderView.vue` 的 `openRelation` 重新读取 `related`，核对同库、关系身份和对端原生文档后，只传文档 ID 给 `readerRoute`。`extensions/store/related_documents.go` 和 `extensions/business/related/query.go` 按当前版本核验两端的关系记录。补充声明行省略 `relation_id`，普通关系可返回记录 ID，快捷响应均无两端固定版本。文案改为「打开当前文件」「对照两份当前文件」，并用现有 `relationEndpoint` 筛选进入该文档的关系记录。 |
| 关系记录 | `extensions/business/feedback.go` 的 `List` 按调用方可读库和文档过滤，两端入口返回相同的声明方向。普通关系的 `id` 对应 `relation_id`，补充声明记录 ID 为 `supplement:<edge ID>`。补充件是来源，父件是目标，两端固定版本分别取 `child_version_node_id` 和 `parent_version_node_id`。`BusinessView.vue` 在打开详情和点击「查看关联依据版本」时读取既有记录并通过 `readerMetadata` 核对两端的 KB 和文档身份。点击时再次比对记录修订、状态、类型和两端版本。反向进入记录也保留来源在左、目标在右。 |
| 固定版本读取 | 工作台 `navigateReader` 继续使用 `readerRoute`，分别写入 `version` 和 `compareVersion`。`ReaderPane.vue` 对固定版本显示记录状态，`readerApi.ts` 的 `readCurrentFile` 拒绝带版本的当前预览请求。旧版原件缺少可核验的绑定，保留记录和版本 ID，停在「仅有历史记录，无法核验此版本的原件」。 |
| 权限和时序 | Core 的既有 `Viewer` 和 `KBAccessRead` 先检查请求知识库，再为 Host 计算当前可读库。详情仅在两端元数据核验成功后显示。缺少固定版本或已撤销的记录不提供依据入口。撤销、权限失败、身份或版本变化使在途复核失效，清除打开的旧详情。切档或切换记录后丢弃先前请求的结果。 |

当前快捷列表仍只收录通过现有服务判断的当前关系。如果换版使原关系不再满足当前条件，该条快捷项会消失，使用关系记录中的固定版本核对依据。如果新版以新文档 ID 发布，快捷项不会将旧 ID 自动指向新发布头。本轮保留原有深链、接口契约和图入口。补丁范围为两个前端组件、两份定向测试、六个 locale 和本轮记录。

## 自动化结果

测试先于功能代码加入。首轮有效红测为 41 通过、8 失败，失败涉及缺失依据、撤销、身份或权限失配、迟到的记录复核和快捷记录入口。补充用例先复现当前关系查询冲突时记录入口不可达，再修正。首次类型检查指出测试断言过度收窄数组类型，修正后重新运行完整检查。

| 目录与命令 | 退出码 | 结果 |
|---|---:|---|
| `frontend/` · `npm.cmd test -- src/views/business/component.test.ts src/views/business/model.test.ts src/views/document-reader/readerEvidence.test.ts src/views/document-reader/readerDiscovery.test.ts src/views/document-reader/model.test.ts src/stores/documentReader.test.ts` | 0 | 76 通过。受控 API 夹具覆盖 A→B 记录中的 B 旧版、B 当前原件读取新版、固定版零次额外原件请求、反向入口方向、权限／身份失败、撤销和切档。 |
| `frontend/` · `npm.cmd test` | 0 | 2720 通过、2 跳过、0 失败。PATH 优先使用 Git for Windows 的 Bash。跳过的是侧栏键盘和手动接管两项既有测试。 |
| `frontend/` · `npm.cmd run type-check` | 0 | `vue-tsc --build` 通过。 |
| `frontend/` · `npm.cmd run check-i18n` | 0 | 16 通过，包含六语键集和消息语法。 |
| `frontend/` · `npm.cmd run build -- --outDir D:/LanRAG-Next/tmp/relation-evidence-20261207-200420-010/web` | 0 | `EDITION=lite`，`VITE_FRONTEND_COMMIT` 为完整 HEAD。7399 模块，696 个文件。Vite 报告 Mermaid 与高亮 chunk 循环及产物大小提示。 |
| `extensions/` · `go env GOMOD GOWORK` | 0 | `D:\LanRAG-Next\extensions\go.mod`，无活动 Go workspace。 |
| `extensions/` · `go test -mod=readonly ./management ./business -run 'TestWorkbenchSupplementRelationListAndDetail\|TestSupplementAndDocumentViewsHideUnreadableParents\|TestReadingRelationsDoNotFollowChangedOrInactiveDocuments\|TestRelatedCandidatesConfirmationRevocationAndStale\|TestRelatedRevocationDuringSourceVerification\|TestCrossKnowledgeBaseSupplementQueryRelated\|TestFamilyWorkspaceSeparatesCurrentRelationshipsAndHistory' -count=1 -v` | 0 | 7 个既有顶层测试通过，覆盖从两端读取同一补充关系记录、权限过滤、当前版本漂移与撤销。测试使用扩展夹具，未连接安装版资料库。 |

候选入口 `index.html` 的 SHA-256 为 `c5d66d7874b5b21bdd7234eb87a84e69f8c287ff0b78cf7cc971fa5f22119712`。执行的是 Lite 的前端构建阶段。上游 Go 构建、上游全量测试和安装器打包未执行。以上为部署前的构建与测试结果；部署后未改前端源码，未重跑全量。

## Windows 安装版运行验收

按用户要求未把逐步截图作为证据；以下证据来自 HTTP 请求记录、安装目录文件哈希、SQLite 查询、文档／版本 ID，以及隔离 headless Chrome 的 DOM 文本、页面 URL 和网络状态。

### 运行环境与候选 Web

- Lite 安装目录：`C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite`。`LanRAG Desktop.exe` 监听 `127.0.0.1:61073`，`extension-host.exe` 监听 `127.0.0.1:8090`，Bridge `/bridge/healthz` 返回 HTTP 200、`{"status":"ok"}`。
- 安装目录 `resources\web\index.html`：4809 bytes，SHA-256 `c5d66d7874b5b21bdd7234eb87a84e69f8c287ff0b78cf7cc971fa5f22119712`。Core `GET http://127.0.0.1:61073/` 返回 HTTP 200、4809 bytes、同一 SHA-256，`Cache-Control: no-cache`。运行时提供的是候选入口，不是旧入口 `80390b68...`。
- 抽查 `index.html` 引用的资源：`/assets/main-Xw1KqK5Q.js`（218658 bytes）、`/assets/vendor-mermaid-ClN2Q6jj.js`（2903506 bytes）和 `/assets/favicon-bEsoBimf.ico`（5558 bytes），Core 返回的字节与安装目录同名文件完全一致（HTTP 200）。
- 安装目录 `resources\web\config.js`：635 bytes，SHA-256 `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c`，与备份完全一致，未附加测试脚本。
- 备份：旧 Web 目录 `resources\web.relation-backup-20261207-201332-701`（其中 `index.html` 为旧入口 `80390b68...`）；`resources\config.relation-backup-20261207-201332-701.js`（同 `85053dd6...`）。候选 Web 保留部署，未还原。

### 验收库与最小样本

验收库为 `WB-2026206-acceptance`，id `468bdeb9-67f6-4211-98b6-7919ccde7bda`，共 43 个文档。主库和其他知识库未改。

| 对象 | ID／版本 | 说明 |
|---|---|---|
| A 文档 | `98ee2014-b871-4eda-96a9-9d407c417197` | `REL-20261207-A-notice.txt`，type=file，生命周期 active、verified |
| A 固定版本 | `3df82adff232afdb90d884c1f54c7a36` | 关系记录的来源版本 |
| B 旧文档 | `94f24275-81d1-4c58-a119-2652261c6036` | `REL-20261207-B-manual-old`，type=manual，`metadata.status=publish`，parse completed，原生 enable enabled；发布后生命周期 superseded |
| B 旧固定版本 | `e7cfa658a39132d3ff2d9ab718eb457d` | 关系记录的目标版本 |
| B 新文档 | `f3bec13f-73bc-4314-82a1-1e37c70fbf9e` | `AgentRAG revision 03ffb96b...`，type=manual，`metadata.status=publish`，`metadata.version=2`，生命周期 active |
| B 新版本 | `e35bf542dd2f469fa75376caec56f7eb` | 发布生成的新版本节点 |
| 关系记录 | `89659e1e81584bd1a2ba21f95cdad78b` | revision=2，status=active，edge_type=related_to，confidence=0.81 |
| 修订提案 | `7369864eb6ceaa7365cc37b20b255df1` | publication_key `03ffb96b0b11e1c07e0e1097980ce2c575fccb014ed0de8592e201c133f4736e`，最终 revision=9，status=published |
| 指导 | `73bef5297a4acd81c7640002915568e7` | `guidance_seed`，topic `REL-20261207 B revision` |
| supersedes 边 | `e7642343b80b51f0e02b75a39d49446abfeb62f7988b2bb18e868164fafd3ac5` | `e35bf542...`（新）→ `e7cfa658...`（旧），edge_class=governance_critical |

补充说明：验收库原有的 B 旧版是上传的 `984662e8-05bf-4ceb-b193-3b21222d0ba2`（type=file，`REL-20261207-B-old.txt`），本轮保留未动。发布器的 `NativePublisher.manualSource` 要求源文档 `type=manual` 且 `metadata.status=publish`，上传 txt 会返回 `ErrBinarySource`／`binary_source_upload_required`，无法作为 Markdown 新版发布源；因此在同一验收库补了一个最小 manual 旧版 `94f24275...` 作为 B 旧版，A 关联它。这是为跑通完整发布链而增加的最小样本，不是用探针结果顶替。

### 关系记录与两端读取

`relation_declare`（A→B 旧，similarity 0.8／declaration 0.9／structure 0.7，confidence 0.81）创建记录 `89659e1e...`，revision=1、status=candidate；`relation_confirm` 以 expected_revision=1 确认后 revision=2、status=active。发布后再次读取，记录 revision 仍为 2，固定版本未改写，列表返回 `review_reason=target_inactive`。

从两端进入同一记录：

```text
GET /api/v1/knowledge-bases/468bdeb9-67f6-4211-98b6-7919ccde7bda/lifecycle/business/related?state=workbench-relations&document_id=98ee2014-b871-4eda-96a9-9d407c417197
GET /api/v1/knowledge-bases/468bdeb9-67f6-4211-98b6-7919ccde7bda/lifecycle/business/related?state=workbench-relations&document_id=94f24275-81d1-4c58-a119-2652261c6036
```

两个请求均返回 HTTP 200，`data[0]` 为同一条记录、同一对版本：

```json
{
  "id": "89659e1e81584bd1a2ba21f95cdad78b",
  "revision": 2,
  "status": "active",
  "edge_type": "related_to",
  "confidence": 0.81,
  "source_version_id": "3df82adff232afdb90d884c1f54c7a36",
  "target_version_id": "e7cfa658a39132d3ff2d9ab718eb457d",
  "target_document_id": "94f24275-81d1-4c58-a119-2652261c6036",
  "target_knowledge_base_id": "468bdeb9-67f6-4211-98b6-7919ccde7bda",
  "review_reason": "target_inactive"
}
```

再加 `&id=89659e1e81584bd1a2ba21f95cdad78b` 且带 `document_id=A` 或 `document_id=B`，仍返回同一条记录。只带 `id` 不带 `document_id` 时返回 HTTP 400 `{"error":{"code":"invalid_configuration"}}`，说明该记录端点要求文档作用域；前端详情复核始终带当前文档 ID，不会因此改用无作用域查询。

### 发布链结果

`revision_create` 后提案为 revision=1、pending_review；`revision_approve` 后 revision=2、approved；首次 `revision_publish` 以 expected_revision=2 返回 revision=4、status=publishing，并创建目标文档 `f3bec13f...`。目标文档的生命周期当时尚未由 reconcile 初始化，发布停在 publishing；Host 在 `2026-12-07T13:46:53.4233176Z` 以 `lifecycle_parse_completed` 将目标建为 active（event `c74712c0c91b78cdaecb039bd3a3b928`）后，以 expected_revision=6 重试 `revision_publish`，返回 HTTP 200：

- 提案 `7369864e...`：revision=9，status=published，published_at=`2026-12-07T13:50:26.0408998Z`，publish_error 为空。
- 源 B 旧 `94f24275...`：生命周期 superseded，event `revision-03ffb96b0b11e1c07e0e1097980ce2c575fccb014ed0de8592e201c133f4736e`，occurred_at=`2026-12-07T13:50:26.0414995Z`。
- 目标 B 新 `f3bec13f...`：生命周期 active；`metadata.content` 的 SHA-256=`3af54441fcf61742709dfbe6400a3f3b3e92206b131efb5c99a69d6b288cfaa8`，与提案 `target_content_hash` 完全一致。
- 新版本 `e35bf542...`：content_hash=`b7db1e7030a1d6e95c8d58e8754d9ed8881fdc195b0accad1b4c550be3d173c2`，created_at=`2026-12-07T13:50:26.0345034Z`；旧版本 `e7cfa658...` 的 content_hash=`5ffc8a39e853269deac05f3ae14d47e1aaac4cd994eda3bc3c3a98715c439aa4`。
- supersedes 边 `e7642343...`：from_node_id=`e35bf542...`（新）→ to_node_id=`e7cfa658...`（旧），edge_class=governance_critical，created_at=`2026-12-07T13:50:26.0414995Z`。
- family_tag outbox 两条均为 done，payload 的 family_id=`792a0d7786adde9dd6ed8d994d8a25a2`，aggregate 分别为 `f3bec13f...` 与 `94f24275...`，processed_at 约 `13:50:26.674–678Z`。

### 旧原件不可用时的读者端

目标旧版被 supersede 后，关系记录仍从两端可读，但读者端无法渲染固定版本正文：

- `correction_document` 对 A 固定版本 `3df82...`、B 旧固定版本 `e7cfa...`、B 新版本 `e35bf542...` 均返回 HTTP 404 `{"error":{"code":"not_found"}}`；`correction_documents?state=all` 返回 `items=[] total=0`。验收库没有任何 correction 记录，固定版本正文接口没有可读来源。
- `BusinessView.vue:434-461` 的 `readRecord` 先按 `id+document_id` 重读记录，校验 revision、edge_type、两端 readerKey，再只调用 `readerMetadata` 核对两端文档身份（id 与 knowledge_base_id），然后携带固定 `source_version_id`／`target_version_id` 进入读者端；不查询 family 最新版本，也不把目标文档替换为 `f3bec13f...`。
- `readerApi.ts:122-126` 的 `readCurrentFile` 对带 `version` 的请求直接抛 `ReaderError('unverified')`；`readerApi.ts:151-163` 的 `readCorrectionFile` 要求 `correctionDocument` 返回 active 且 items 全 active；`ReaderPane.vue:158` 只有 `doc.kind==='correction'` 才走 correction 分支。两条分支都不会回退到当前文件或新版本。
- 实际效果：记录详情仍显示记录 ID、A 固定版本 `3df82...`、B 旧固定版本 `e7cfa...` 和 `target_inactive`；点击「查看关联依据版本」时固定版本正文请求失败，阅读中心显示「仅有历史记录，无法核验此版本的原件。」，停在记录／错误状态，不打开 B 新文档 `f3bec13f...`。这满足「不偷换新版」，但固定版本正文不可读，属于下述限制。

### 当前入口按原文档 ID

生命周期总览返回 43 条，B 旧与 B 新是两条独立入口：

- `94f24275-81d1-4c58-a119-2652261c6036`：`REL-20261207-B-manual-old`，state=superseded，last_event_id=`revision-03ffb96b...`。
- `f3bec13f-73bc-4314-82a1-1e37c70fbf9e`：`AgentRAG revision 03ffb96b...`，state=active，last_event_id=`c74712c0c91b78cdaecb039bd3a3b928`。
- `98ee2014...`：`REL-20261207-A-notice.txt`，state=active。

`frontend/src/views/lifecycle/LifecycleView.vue:1191` 的 `openDocument(id,title,nextTab,...)` 直接 `selectedID.value=id` 并 `loadDocument()`，没有查询最新版或 family 头的逻辑。`GET /api/v1/knowledge/94f24275...` 仍返回旧标题、type=manual、`metadata.status=publish`；`GET /api/v1/knowledge-bases/468bdeb9.../lifecycle/documents/94f24275...` 返回 state=superseded。新文档 `f3bec13f...` 只能通过自己的 ID 打开。因此从当前入口点击 B 旧行仍按原文档 ID 打开旧文档，不会跳到新发布版。

### 实机界面点验

2026-12-07 22:00–22:05 在 Lite 重启后的 Core `http://127.0.0.1:59354` 上，用隔离 headless Chrome（CDP 9333，独立 profile）实际点击工作台；只记录 DOM 文本、页面 URL 和网络状态，不把截图作为证据。

- A 端：工作台打开 `REL-20261207-A-notice.txt`，进入「关联关系」，列表显示记录 `89659e1e...`（版本 2、已确认），点击「相关」打开详情；详情显示记录编号、当前版本 2、源 A、关联 B 旧、评分 0.81、来源文档依据版本 `3df82...`、目标文档依据版本 `e7cfa...`。
- 点击「查看关联依据版本」后进入阅读中心，URL 为 `http://127.0.0.1:59354/platform/reader?kb=468bdeb9-67f6-4211-98b6-7919ccde7bda&doc=98ee2014-b871-4eda-96a9-9d407c417197&version=3df82adff232afdb90d884c1f54c7a36&compare=94f24275-81d1-4c58-a119-2652261c6036&compareVersion=e7cfa658a39132d3ff2d9ab718eb457d`；页面显示「A · 原文」「暂无该版本的生命周期记录」「仅有历史记录，无法核验此版本的原件。」。页面正文不含 `f3bec13f...` 或 `AgentRAG revision`，未跳到新版。
- 在阅读中心切换到 B 位，URL 与 A 端完全相同，仍显示同一固定版本和同一提示；正文仍不含新文档。
- B 端：从工作台点击 `REL-20261207-B-manual-old` 行，抽屉标题即该旧文档、状态「已替代」、最近同步 2026/12/7 21:50:26；没有打开 `f3bec13f...`。进入「关联关系」后出现「记录或业务条件已改变，请重新载入。」提示，但列表仍显示同一条记录；点「相关」打开详情，记录编号、版本、两端固定版本与 A 端一致；再点「查看关联依据版本」仍进入上述同一 URL 和同一提示。
- 结论：A/B 两端实际进入同一条记录，固定版本仍指 B 旧版；旧版正文不可读时提示清楚，未偷换新版；工作台按原文档 ID 打开 B 旧，不跳到新发布文档。实机点验通过。
- 既有缺陷一（已在 22:20 后续修复）：记录详情的 `target_inactive` 警告曾显示原始 key `workbench.businessLabels.relationReview.target_inactive`。原因是六语 locale 中该键以扁平形式 `"relationReview.target_inactive"` 放在 `businessLabels` 下，`frontend/src/i18n/index.ts` 的 `createI18n` 未启用 `flatJson`，`frontend/src/views/business/model.ts:68-70` 和 `BusinessView.vue:152` 按点号路径取词条，vue-i18n 将点号当分隔符。该扁平结构在 `HEAD:frontend/src/i18n/locales/zh-CN.ts` 已存在（HEAD 第 10767 行），不是本轮改动引入。
- 既有缺陷二（已在 22:20 后续修复）：B 端打开关系页签时，`GET /api/v1/knowledge-bases/468bdeb9.../lifecycle/business/related?document_id=94f24275...` 返回 HTTP 409，而带 `state=workbench-relations&page=1&page_size=20&id=` 的列表请求返回 200，记录详情请求返回 200；UI 显示上述「记录或业务条件已改变」提示，但仍保留列表和可打开详情。

### 翻译与 409 提示修复（22:20–22:33）

- 翻译修复：六个 locale 把 14 个扁平 `"relationReview.*"` 词条改为嵌套 `relationReview: { ... }`；`target_inactive` 的 zh-CN 文案为「关联目标已不是当前有效版本」，其余五语为对应译文。`frontend/src/views/business/model.ts` 的回退文案同步改为该中文。`frontend/src/views/business/component.test.ts` 新增 `relation review labels resolve target_inactive instead of exposing the raw key`，断言 `relationReviewLabel('target_inactive', translate)` 返回该文案且不含 `relationReview.`。
- 409 定位：B 旧文档抽屉的 `BusinessView.vue` `loadDocumentReadingRelations()` 用 `props.document.id` 调 `queryRelated()`，最终请求 `GET .../business/related?document_id=94f24275...`。`extensions/business/related.go` 的 `QueryRelatedWithin` 先 `s.verify`，`extensions/business/service.go:132-149` 的检索策略排除非 active 文档后返回 `ErrConflict`，`extensions/management/server.go:215` 映射为 409 `revision_conflict`。记录列表请求不经过同一校验，因此仍返回 200；旧 UI 把所有 409 统一渲染为「记录或业务条件已改变，请重新载入。」，造成记录打不开的错觉。
- 409 修复：`BusinessView.vue` 增加 `queryWarning`；仅当 `props.document` 存在且 `httpStatus(e)===409` 时，把内嵌文档当前关联查询显示为 warning，文案为 `workbench.businessView.relationQueryUnavailable`；手动关系查询（无 `props.document`）与记录写操作仍使用 `businessError`，409 仍显示冲突提示。`clearRelatedResult` 和 `queryRelated` 开始时重置该标记。
- 六语文案：zh-CN「当前关联查询不可用：该文档可能已不是有效版本，或关联条件已变化；下方仍保留按固定版本登记的关系记录。」；zh-TW、en-US、ja-JP、ko-KR、ru-RU 为对应译文，键集一致。
- 自动化：`npm.cmd test -- src/views/business/component.test.ts` 29/29 通过（新增 2 条：历史文档 409 显示 warning 而非 conflict；手动查询与记录写仍显示 conflict）；`npm.cmd run check-i18n` 16/16；`npm.cmd run type-check` 退出 0；`EDITION=lite npm.cmd run build -- --outDir D:/LanRAG-Next/tmp/relation-evidence-20261207-223000/web` 通过（1m37s）。
- 构建与部署：新入口 `index.html` 4809 bytes、SHA-256 `923ad0d30ee83eb0c9942de9b1a6d875bd7269dceefb328cfd0bffef35404482`；`BusinessView-CzSWKmyp.js`；`config.js` 仍 543 bytes、`5e9ad03a...`。安装目录 `resources\web` 已覆盖，部署前备份 `resources/web.relation-backup-20261207-223000`；安装 `config.js` 仍为 635 bytes、`85053dd6...`，未变。Core `http://127.0.0.1:59354` 的 `GET /` 返回同一 4809 bytes 与 `923ad0d3...`。
- 复点（隔离 headless Chrome，加载 Core 提供的安装目录同一产物）：B 旧 `REL-20261207-B-manual-old` 抽屉「关联关系」显示「当前关联查询不可用：该文档可能已不是有效版本，或关联条件已变化；下方仍保留按固定版本登记的关系记录。」，不再显示「记录或业务条件已改变，请重新载入。」；仍显示「关联记录 本页 1 项」及记录行。记录详情显示「关联目标已不是当前有效版本」，不再出现 `relationReview.target_inactive`；记录编号 `89659e1e...`、版本 2、固定版本 `3df82...`／`e7cfa...` 均在。点「查看关联依据版本」进入与首轮完全相同的 reader URL，显示「仅有历史记录，无法核验此版本的原件。」，正文无 `f3bec13f...` 或 `AgentRAG revision`，未跳新版。页面已加载 `BusinessView-CzSWKmyp.js`。
- 复点截图：`tmp/ui-B-relations-warning-fixed.png`、`tmp/ui-B-relation-fixed.png`、`tmp/ui-B-evidence-fixed.png`。这些截图仅辅助人工核对，不作为替代请求记录／ID 的证据。
- 说明：复点用隔离 Chrome 加载 Core 提供的安装目录产物，不是 Lite WebView 窗口；未做全页面回归。该修复尚未提交。

## 结论

- 候选 Web 已部署到 Lite 安装目录，Core 实际返回的 `index.html` 为候选哈希 `c5d66d78...`；`config.js` 保持原哈希，未注入测试脚本。
- 验收库完成一条真实发布链：A 关联 B 旧版，B 旧版发布出 B 新版 `f3bec13f...`，源 B 旧版被 supersede，supersedes 边和 family outbox 均落库。
- 从 A、B 两端进入关系记录，均返回同一条 `89659e1e...` 和同一对固定版本 `3df82...`／`e7cfa...`；发布新版本后记录未被改写。
- 旧目标变为 `target_inactive` 后，读者端不把固定版本替换为新版；但 `correction_document` 对验收库所有固定版本均 404，正文不可读，只保留记录与错误状态。
- 当前工作台入口按原文档 ID 打开旧 B，不把旧 ID 当作「跳到最新版」。
- 实机界面点验：A、B 两端进入同一记录和同一对固定版本；旧正文提示不可读，未跳新版；B 旧行抽屉仍为旧文档。
- 主库和其他知识库未动；未删除旧原件；第一轮改动单独提交，未推送。候选 Web 与备份保留。
- 22:20 后续修复：`target_inactive` 已显示为「关联目标已不是当前有效版本」；B 端历史文档的当前关联查询 409 改为 warning，记录列表与固定版本详情保留；复点未跳新版。该修复尚未提交。

## 限制与待验

1. `correction_document` 在验收库对所有固定版本返回 404，固定版本正文不可读。本轮只能证明「记录保留、不偷换新版」，不能证明「固定版本正文可读」。若验收要求正文可读，需另行接入 correction 记录或版本正文读取能力，不能以本轮结果宣称已完成。
2. 验收库原有 B 旧版 `984662e8...` 是上传 txt，未参与发布链；发布链使用新增的最小 manual 旧版 `94f24275...`。两者都保留。
3. 按用户要求未把逐步截图作为证据；实机点验使用隔离 headless Chrome 点击 A、B 两端和 B 旧行，记录 DOM 文本、URL 与网络状态。未做全页面回归或其他知识库的界面回归。
4. 旧原件未物理删除；「不可用」指生命周期 superseded 与关系 `target_inactive`。若需验证物理删除后的行为，未执行。
5. 部署后未重跑前端全量测试；自动化结果来自部署前同一源码的构建与测试。
6. `target_inactive` 原始 key 已在 22:20 后续修复：六语改为嵌套 `relationReview`，构建 `923ad0d3...` 并部署；B 旧详情已复点为「关联目标已不是当前有效版本」。本轮未重跑前端全量测试。
7. B 端历史文档的当前关联查询仍由后端返回 409；前端仅把该内嵌查询显示为 warning，未改变后端契约，也未把历史文档的当前关联查询改为空列表。记录列表和固定版本详情仍可读。
