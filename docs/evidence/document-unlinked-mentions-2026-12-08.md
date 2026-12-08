# 未关联提及的核对与验收

2026-12-08 核对 Windows `D:\LanRAG-Next`，分支 `sync/v0.9.1`，HEAD `9956d0048d2ed281603d8144d296948ad1215122`，`git describe` 为 `batch6-174-g9956d0048`。工作树已有换版影响相关改动，本轮按用户给出的条件先完成检索缺口验证和最小方案，产品源码保留在原状态。

## 源码核对

| 能力 | 当前契约与可复用部分 |
| --- | --- |
| 反向入口 | `extensions/business/related.go` 的 `QueryRelatedWithin` 读取已存在的当前关系。工作台从 `extensions/business/feedback.go` 的 `List` 按任一端点查询同一条记录。文档内的 `BusinessView.vue` 已区分当前可展开的反向注解和关系记录，可独立增加「未关联提及」分组。 |
| 候选与确认 | 关联候选的相似度、声明和结构评分用于已有关系候选流程，已确认关系由状态及方向识别。可复用同向关系事实去重，正文命中仍是临时查询结果。现有 `CreateForm.vue` 支持固定当前文档的一端，可复用表单预填两端，登记继续走用户提交。 |
| 正文检索 | `internal/application/repository/knowledge.go` 的 `SearchKnowledge` 只匹配标题和文件名。原生 `hybrid-search` 的 SQLite 关键词召回把查询拆为 CJK bigram 和词项，用 OR 搜索并按 BM25 和 Top‑K 截断。关掉向量也只得到有上限的排序结果。响应没有精确命中的全量分页或授权后的精确总数。 |
| 正文与定位证据 | `chunks.content` 存实际分块文本。和检索索引不同，它没有 `ContextHeader` 拼接。从当前 `ext_source_snapshot_evidence` 可按分块 ID 核验输入正文的 SHA‑256。`frontend/src/api/business.ts` 的 `clauseEvidence` 已用带授权的 `/chunks/by-id/:id` 核验文档、知识库和哈希。阅读器现有 `captureCitation` 和 `citationLocate` 可在原件指纹核对后尝试真实 `source_locators`，无核验定位时应走普通来源文档入口。 |
| 文号来源 | `internal/types/knowledge.go` 没有结构化文号字段，有可由用户维护的 `custom_metadata`。现有工作台设计只采用可信来源里的结构化文号。首版建议使用明确登记的 `custom_metadata["文号"]`，保留库内唯一完整标题作为另一种匹配依据。 |

## 自动化复现

在内存 SQLite FTS5 中加入两条夹具。正文 A 是「依照《安规〔2026〕17号》办理。」，另一个片段重复出现「安规」「2026」「17」「号」，各词分开。按原生 SQLite 检索的分词 OR、BM25 和 `LIMIT 1` 查询，仅返回后一个片段。对这批召回结果再核验完整字面值，得到零条。同一数据对 `chunks.content` 执行 `instr(body, '安规〔2026〕17号') > 0`，只返回 A。这说明给 Top‑K 结果补精确过滤会漏掉原句，结果长度也无法推导精确总数。夹具复现退出 0，未调用生产检索服务。

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| 根模块 · `go test -mod=readonly -tags sqlite_fts5 ./internal/application/repository/retriever/sqlite -run 'TestSanitizeFTS5QueryScopesToContent\|TestKeywordsRetrieveIgnoresIDColumns\|TestKeywordsRetrieveWithoutSearchableTerms' -count=1 -v` | 0 | 3 项既有测试通过，覆盖原生关键词范围与分词。隔离夹具初始化记录了没有 `chunks` 表的图片索引补偿日志，关键词断言通过。 |
| `extensions/` · `go test -mod=readonly ./management ./business -run 'TestWorkbenchSupplementRelationListAndDetail\|TestRelatedCandidatesConfirmationRevocationAndStale\|TestCrossKnowledgeBaseRelatedRequiresConfirmation' -count=1 -v` | 0 | 3 项既有测试通过，涵盖反向读取同一关系、候选确认与撤销、版本失效和跨库确认。 |

## Windows 只读点验

对安装 profile 的 `weknora.db` 使用 `mode=ro`，仅查询 `WB-2026206-acceptance`（`468bdeb9-67f6-4211-98b6-7919ccde7bda`）。源数据库及 WAL 的 SHA‑256 前后一致。

- 43 份未删除文档，自定义元数据非空项 0，按去除首尾空格后的标题统计，重名组 0。
- 5 条非删除正文分块能与当前观察快照的分块哈希核对。其中 4 条归属 active 文档。5 条中 3 条携带解析定位，2 条缺少定位；尚未验证这些定位在渲染器中实际命中。
- 以括号包住年份并以「号」结尾的常见文号形状探查当前有效正文，命中 0。库中有 1 条 active 关系。当前样本无法验证新的未关联正例、已确认同向排除或重名歧义。
- 对按租户、知识库限制并查找正文原字串的查询运行 `EXPLAIN QUERY PLAN`，使用现有 `idx_chunks_kb_tenant` 缩小范围。此计划只证明现有索引可缩小读取范围，容量和桥接时限仍待联测。

## 最小实现范围

1. 复用 Core 已鉴权的 `GET /api/v1/knowledge-bases/:id/lifecycle/business/related`，让 Host 按一个新读取状态区分「未关联提及」和原有反向关系。通过 `store.ViewNative` 读取现有 SQLite 普通表，复用当前生命周期、有效期和发布门禁。在匹配正文前限制租户、同库和有效端点，在计数分页前核验原句与当前分块指纹，排除已有确认的同向关系。一份来源文档合并为一行，保留一个可核验的命中片段。仍走 Core 管理转发既有两秒时限，容量测试需核对该时限，超时返回明确失败。
2. 文号只取可信登记值，标题须在库内唯一并核对正文中的完整边界。如果标题和文号都无法确认，查询结果为空。展示真实命中原句和匹配来源，剔除模糊匹配和不可核验片段。
3. 前端只在现有「关联关系」区域加按需查询分组和六语文案。普通阅读沿用现有入口，有原件指纹及可验证定位时复用定位链。关系建立若接入，只复用手工表单预填，由用户确认提交。改动范围为 Host 读查询、工作台分组、回归测试及证据。

## 实现前的待验条件

- 先确认已有自定义元数据中的「文号」是否作为首版可信来源。若确认，只向验收库补能证明完整文号命中所需的最小正例。其他用例可复用样本或用 SQLite 夹具补齐。
- 实施后在隔离 Windows Lite 核验 A 原句、已有同向关系去重、同名歧义、旧件和不可读项、授权后总数、翻页和无定位回退。当前记录为检索缺口及样本核对，功能点验待执行。

## 用户确认后的实施

用户确认只读现有 `custom_metadata["文号"]`，未登记则检查库内唯一完整标题。编号使用原字串，标题须为具有完整边界的原字串。前端 `UnlinkedMentions.vue` 位于既有关系区域，由展开动作触发。关闭、换库或换目标会取消旧请求。关系候选、反向关系、固定版本阅读和换版影响沿用原入口。清单没有建关系动作。

Host 在原 `business_related` 中处理 `state=workbench-unlinked-mentions`。沿用 Core 的 JWT、库与目标文档检查。同一个只读 SQLite 事务过滤租户、同库、当前生命周期、有效期、不可用端点、草稿和发布门禁，并先排除同向已确认记录。正文必须来自启用且就绪的文本分块，与当前快照的分块 ID、修订和 SHA‑256 一致。一份来源文档只取一个可核验片段，按来源文档 ID 稳定分页，计数基于全部已核验命中。遇到缺正文、快照漂移、或需进一步核验附件归属及有效补充依赖时，按「仅核对了可用正文」处理。

响应将标题、原句和定位数据放在 Core 访问日志已有脱敏能力的 data URI 字段中。视图解码后渲染纯文本。可用定位来自原生分块的 `source_locators`，同时要求分块未被编辑且原件哈希匹配已有快照，交现有阅读器复核。无法确认定位时照常打开来源文档。

### 读取量与预算

| 先行测试 | 正文传入量 | 耗时 |
| --- | --- | --- |
| Windows 验收库只读 SQLite，15 次，核对 active 正文哈希 | 4 条，378 字节 | 中位 0.03 ms，最慢 14.18 ms |
| Windows 内存 SQLite，1 万条合成分块，12 次受限读取并逐条核对哈希 | 每轮读取 797 条，8,385,237 字节，在达到下一条字节预算时停止 | 中位 12.48 ms，最慢 12.75 ms |
| Windows 隔离 Lite HTTP，15 次，含 Core 授权、Host 核对和序列化 | 本次夹具范围内 5 条合格正文，450 字节，另外读取必要快照与元数据 | 中位 16.90 ms，最慢 40.549 ms |

Host 每次最多核对 512 份候选文档、2,048 条分块，正文加来源快照与定位最多 8 MiB，独立查询时限 1,200 ms，低于 Core 管理转发的 2 秒上限。文档和分块使用上限外的一行判定截断，超过字节预算的正文不传给 Go。任一预算达到上限且仍有正文未核对时，返回 `incomplete`，省略总数和部分列表；正文覆盖不全的已核验集合标记 `available_only`。Windows HTTP 耗时仅覆盖本次 5 条正文样本。合成 SQLite 测试用于核对读取预算，规模性能待验。

### 实施回归

| 命令或检查 | 结果 |
| --- | --- |
| `extensions/` · `go test -mod=readonly ./management -run '^TestWorkbenchUnlinkedMentions$' -count=1 -v` | 退出 0。覆盖完整文号、拆词、无文号标题回退、重名和更长标题、同向确认、反向及候选记录、旧件和不可读端点、正文漂移、授权后分页、预算上限与定位证据。 |
| `frontend/` · `npm.cmd test` | 退出 0。2727 通过、2 跳过、0 失败。涵盖展开前零请求、服务器分页、切目标丢弃旧响应和无定位回退。 |
| `frontend/` · `npm.cmd run check-i18n`、`npm.cmd run type-check` | 退出 0。六语审计 16 项。 |
| `frontend/` · `EDITION=lite` 下 `npm.cmd run build -- --outDir D:/LanRAG-Next/tmp/unlinked-mentions-20261208/candidate-web-release` | 退出 0。7402 模块，Vite 仍报告体积及 Mermaid／高亮分块循环提示。 |
| `extensions/` · `gofmt -l .`、`go build -mod=readonly ./...`、`go vet -mod=readonly ./business ./management ./host`、`python scripts/check_module_boundary.py` | 退出 0。Windows 候选 Host 另以 `CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags=-H=windowsgui ... ./cmd/extension-host` 构建通过。 |
| `extensions/` · `go test -mod=readonly ./... -count=1` | 与构建并行的首次最终全量退出 1，仅 `TestWorkerIngestEventWakesVerifiedReconciliation` 在 `/bridge/ingest-event` 返回 EOF，签名与台账 O-01 既有波动一致。候选点验结束后独立复跑同一完整命令，退出 0。 |

最初的 Host 接口夹具失败在旧模式返回 HTTP 503。正文传输回归先在原句明文 JSON 处失败，再修正。前端首次全量 1 项失败，静态定位模块依赖阻断了业务 API 缓存夹具。改为按需加载后全量通过。

### Windows 最终候选

使用当前 Windows Lite 资料库的只读 SQLite 备份，在独立 profile 的 `WB-2026206-acceptance` 中补 A、B、已确认同向关系 C 和一份缺正文证据的夹具。Core 复用同一 HEAD 的上一轮 Windows 构建。最终候选 Host 和 Web 位于 `tmp/unlinked-mentions-20261208/portable-final`。

- 已登录查询 B 的第 1 页返回 HTTP 200，`total=1`，A 的原句为「依照《安规〔2026〕17号》办理。」。第 2 页为空、总数仍为 1。C 的同向现有关系能通过原记录接口读取，但没有出现在提及列表。匿名请求返回 401。
- 同一候选 Core 提供的 Web 在隔离 Chrome 中分别打开 zh-CN、en-US。展开前提及请求为 0。展开后两种语言均显示真实原句和覆盖提示；点击「打开来源」渲染 A 的原文，无定位令牌。结束后 A 与 B 之间仍无关系记录。
- 17 次清单响应均在 Core 访问日志中验证数据 URI 被脱敏，日志中没有该清单的夹具标题和原句。原数据库文件、WAL、安装 Core、Host、Web 和运行配置的哈希前后一致。

请求、计时、DOM 文本及哈希见 `tmp/unlinked-mentions-20261208/probe-results.json`。使用实际 Core 和 Host，页面在隔离 Chrome 中验收。

### 待验范围

Windows 原生 WebView2 界面与真实文件精确定位留到下次部署一并点验。定位证据的传递和无定位回退分别由自动化及 Windows 普通阅读验证。首版核对现有可用文本分块内的完整字串。大库的持续负载和正文核对完整性待验。
