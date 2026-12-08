# Windows Lite 关系图退场

日期 2026-12-08，分支 `sync/v0.9.1`，HEAD `ad5efa5dcd683ad0c70bdf8950ad01e0912aece7`（`batch6-176-gad5efa5dc`）。点验时工作树为 17 个已跟踪修改加 2 个未跟踪文件（本证据与 `frontend/src/router/documentLocations.test.ts`），改动全部在前端与证据文档，`git diff -- internal/` 为空，Core、Host、数据库迁移未改。两处仅换行符翻新的文件已还原为 LF，还原前后 `git diff -w` 内容一致。

## 源码

Windows 打包脚本写入现有的 `LANRAG_LITE_PRODUCT` 标记。本轮沿用 `isPackagedDesktop()`，收起工作台顶层、文档详情、关联查询及版本族中的图入口。Lite 的这些路径均不挂载 `LineageView`，非 Lite 继续使用原入口、路由和图组件。

旧 `/platform/lineage` 和工作台 `view=lineage` 链接共用登录后的路由守卫。链接给出知识库及单个 `node` 或 `id` 时，用原生 `GET /api/v1/knowledge/{id}` 核对可读性、文档 ID 和库 ID。通过后进入该文档的「关联关系」，只对该文档发起一次关联查询。验证失败或无法识别文档时回工作台并提示，保留显式库范围，不触发关联查询、不跳转其他库。仅含观察版本 ID 的旧链接也走该回退。

Lite 阅读器用现有版本族接口读取发布头和替代历史。依赖图接口的观察节点列表和内容溯源面板退出 Lite，旧阅读器溯源链接进入历史面板。工作台「文档勘误」进入已有的按文档筛选入口。Core、Host API、关系数据、审计和发布历史、关系的固定版本证据及未关联提及的原句定位均未改动。

## 自动化

| 命令 | 退出状态和结果 |
| --- | --- |
| `npm test -- src/router/documentLocations.test.ts src/views/lifecycle/component.test.ts src/views/business/component.test.ts src/views/families/component.test.ts src/views/document-reader/readerEvidence.test.ts src/views/business/unlinkedMentions.test.ts src/views/lineage/component.test.ts` | 0，125 通过。覆盖两种产品的入口、旧链接可读／失效／拒绝／跨库错配、无根或歧义，以及固定关系、历史和未关联提及。 |
| `npm test` | 0，2735 通过，2 跳过。 |
| `npm run type-check` / `npm run check-i18n` | 0，六语审计 16 通过。 |
| `EDITION=lite npm run build -- --outDir ../tmp/lineage-retirement-20261208/web-verified` | 0，Vite 报告 Mermaid／highlight 循环分块和体积警告。 |
| `go test -mod=readonly ./management -run 'GraphManagement|RevisionImpact|UnlinkedMention' -count=1 -v` | 在 `extensions/` 退出 0，3 通过。 |

换行符还原后复跑本轮涉及的 5 个定向测试文件（`src/views/lifecycle/component.test.ts`、`src/views/business/component.test.ts`、`src/views/families/component.test.ts`、`src/views/document-reader/readerEvidence.test.ts`、`src/router/documentLocations.test.ts`）：0，122 通过，0 失败。全量 2735 项、类型检查、六语审计与 Lite 构建的结果在内容等价的改动上取得，仅换行符还原后未重跑，按此口径引用。

Windows 全量前端测试使用 Git for Windows 的 Bash。隔离 Host 由同一工作树在 `extensions/` 执行 `go build -mod=readonly -o ../tmp/lineage-retirement-20261208/extension-host.exe ./cmd/extension-host` 构建，退出 0。

## Windows 隔离实测

复用 Windows Core 便携候选、当前 Host 临时产物和本轮 Lite Web 构建，在 `WB-2026206-acceptance` 的隔离副本上启动，通过 Chrome 请求及 DOM 断言核对。文档提及夹具、业务族夹具仅写入该副本。探针 `python probe.py` 退出 0，输出 `PASS: isolated Windows candidate, Lite and non-Lite graph requests, bookmarks and relation regressions`，结果写入 `probe-results.json`（15 项断言全部为通过值）。

| 请求或操作 | 结果 |
| --- | --- |
| Lite 工作台／文档详情／关联面板／版本族 | `lite_graph_requests=0`、`lite_graph_component_requests=0`；`drawer_associations=True`、`family_shortcut_hidden=True`。 |
| 非 Lite 图入口 | `non_lite_graph_requests=1`，页面与图组件正常加载。 |
| 旧链接 `/platform/lineage?node=<可读文档>`（en-US、zh-CN） | 均落到该文档「关联关系」，窗口内 `relation_queries=2`：1 次带 `state=workbench-relations` 的分页列表加 1 次无 `state` 的查询面板请求，全部落在 `/knowledge-bases/<kb>/` 内，窗口内无 `lineage_graph`。 |
| 旧链接指向不存在文档（404）与无权限文档（403），两种语言 | 均回工作台并提示，窗口内无 `/related?` 请求。 |
| Lite 阅读器历史面板 | `reader_history=True`：发布头与替代步骤可见，无内容溯源面板。 |
| 固定版本与关系记录 | `revision_impact_old_pin=True`，固定版本 ID `e7cfa658a39132d3ff2d9ab718eb457d`；`mentions_open_source=True`、`source_citation_absent=True`。 |
| 源库与本机安装产物 | `origin_and_install_unchanged=True`，点验前后哈希一致。 |

## 候选与本机基线

复用的 Core 由上一轮 HEAD `9956d0048d2ed281603d8144d296948ad1215122` 构建，本轮未重建；本轮 HEAD 为 `ad5efa5dcd683ad0c70bdf8950ad01e0912aece7`。候选 `resources/REVISION` 记录的是该 Core 的构建提交，不是本轮 HEAD；本轮只重建 Web 与 Host。`probe-results.json` 的 `provenance` 分别记录 Core 来源、当前 HEAD、未提交源码差异（17 个已跟踪文件、2 个未跟踪文件、`diff_sha256`）以及本轮 Web／Host 产物哈希。

| 产物 | 隔离候选 SHA-256 | 本机安装版 SHA-256 |
| --- | --- | --- |
| `LanRAG Desktop.exe` | `dce42a626d0725d5bfc458c64ff50a9c39ee535f32f7720be614218bbe4903b0` | `e80b178229640bb5a88b559f7da77de9818e9d4e4e222ccd27ed424e846f25a9` |
| `extension-host.exe` | `fbd88d396733eacb91bac17649575fd196e957764045a6fedc6b3902bb6f63cf` | `26043f726c981f17d5469ad4ab7abed18a8b1851b1804c6c0757457ba458ab38` |
| `resources/web/index.html` | `237384990c9a3346e3a681d597fd35b8fa0aac90b44733a4803ba58b8bf5ca16` | `923ad0d30ee83eb0c9942de9b1a6d875bd7269dceefb328cfd0bffef35404482` |
| `resources/web/config.js` | `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c` | `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c` |

Web 产物共 695 个文件，清单哈希 `6f44048a1069a6e0abd1520e1e82693fe9e6c4b30e82c2966e1152f22df187e9`。候选与安装版 `config.js` 相同，说明本轮未改运行配置。安装目录未被替换，安装版仍为上一版产物。

## 未验事项

当前安装版的原生 WebView2 未点验；真实文件的原句精确定位未在 Windows 上用真实文档复核；独立 Web／Docker 部署未验证。以上三项留待下一次对应环境验收，本轮不宣称已覆盖。

## 遗留收口（2026-12-09）

| 项 | 处理 |
| --- | --- |
| 工作台模板兜底 | `LifecycleView.vue` 的 `LineageView` 分支补 `!isLiteProduct`，与工作台 tab 过滤、详情页判定形成双保险。 |
| 旧链接无库参数 | `resolveLiteLineageLink` 增加 `currentKB` 参数：链接未带 `kb` 时沿用工作台当前库；文档不属于该库、不可读或不存在时仍回工作台，不跨库跳转。`router/index.ts` 传入 `from.query.kb`。 |
| 接口产品门禁 | 不加。同一个打包 Host 必须同时服务非 Lite 开关（`probe.py:320` 翻转 `LANRAG_LITE_PRODUCT` 后仍断言 `.lineage-page` 与 `lineage_graph` 200），产品边界由 Web 构建决定，服务端无法在不推翻该证据的前提下识别产品。 |
| Lite 包内图 chunk | 不排除。同一理由：Lite 包内翻转开关必须仍能渲染 `LineageView`。实测 `LineageView-BPx23r94.js` 344,332 B 加 CSS 4,765 B，约占 456,831,918 B 安装包的 0.08%。若要瘦身，需先把非 Lite 验证迁到标准构建，另开一轮候选。 |

验证：`npm test -- src/router/documentLocations.test.ts src/views/lifecycle/component.test.ts src/views/business/component.test.ts src/views/families/component.test.ts src/views/document-reader/readerEvidence.test.ts` 退出 0，123 通过（新增无库参数三例）；`npm run type-check` 退出 0；`npm run check-i18n` 16 通过；`EDITION=lite npm run build -- --outDir ../tmp/lineage-followup-20261209/web` 退出 0。候选点验见下节；安装版未变。

### 候选点验（2026-12-09，HEAD `0d8238152e6eade65faa8f69e23bd5100d9c7e97`）

用提交后的源码重建 Host（`go build -mod=readonly -o ../tmp/lineage-followup-20261209/candidate/extension-host.exe ./cmd/extension-host`，SHA-256 `fbd88d396733eacb91bac17649575fd196e957764045a6fedc6b3902bb6f63cf`）与 Lite Web（`EDITION=lite npm run build -- --outDir ../tmp/lineage-followup-20261209/web`，`index.html` SHA-256 `99a45e1bd0a221a161fac691859d8c605e29b5cd86c7fbd8b0f846c13d2d4481`，695 个文件，清单 `904fb19f9dab260a5cdd36499f9f5901d9eb8477614e2e4ed7cc9b6736b51c79`），与复用 Core（`dce42a626d0725d5bfc458c64ff50a9c39ee535f32f7720be614218bbe4903b0`，构建提交 `9956d0048d2ed281603d8144d296948ad1215122`）组成候选，在 `WB-2026206-acceptance` 的隔离副本上启动。探针 `python probe_followup.py` 退出 0，输出 `PASS: no-kb legacy link, no-library fallback, foreign and forbidden documents, Lite graph free`，结果写入 `probe-followup-results.json`（5 项断言全部为通过值）。

| 操作 | 结果 |
| --- | --- |
| 库内打开不带 `kb` 的旧链接（同库文档） | 进入该库同一文档「关联关系」，URL 为 `kb=<kb>&view=associations&relationEndpoint=<B>`；窗口内关联查询带 `state=workbench-relations`，全部落在 `/knowledge-bases/<kb>/` 内，无 `lineage_graph`。 |
| 无当前库时打开同一链接 | 回工作台并提示「此关系图链接无法打开文档的关联关系」，`kb` 为空，未自动选库；窗口内无 `/related?`，也无文档探测请求。 |
| 链接指向其他库的可读文档 | 回退当前库工作台并提示；文档探测返回 200 但库不匹配，窗口内无关联查询。 |
| 链接指向 403 文档 | 回退当前库工作台并提示；窗口内无关联查询。 |
| Lite 图组件 | 全程无 `LineageView` 资源请求，`lite_graph_component_requests=0`。 |

候选与本机安装产物哈希与上节一致（安装版 `LanRAG Desktop.exe` `e80b1782…`、`extension-host.exe` `26043f72…`、`resources/web/index.html` `923ad0d3…`），安装目录未替换；源库以只读方式复制，主库未改。
