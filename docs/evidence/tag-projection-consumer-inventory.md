# P0 标签投影生产者和消费者盘点

| 类型 | 生产入口 | 消费与读取入口 | 退役前验证 |
| --- | --- | --- | --- |
| `tag_projection` | `extensions/lifecycle/store.go` 的生命周期事件事务 | `extensions/host/projections.go` 分派到 `taggov.Projector`。治理健康面板通过 `management/governance_health.go` 检查生命周期原生标签目录 | 工作台状态继续由 lifecycle 表提供。核对待办、原生状态标签过滤、Agent 范围与既有脚本，分别保留工作台健康和故障历史 |
| `family_tag` | `extensions/business/` 的修订、拆分、版本族成员确认、回填、替代、恢复、建议审阅 | `taggov/family.go` 按已发布业务族事实解析 `gov:family:`，验收脚本检查原生关联 | 工作台/阅读中心应读取成员和发布头。逐个核对已存筛选并区分发布头与原件观测头 |
| `relation_tag` | `extensions/business/related.go` 受控关系变更 | `taggov/relation.go` 根据有效关系写入 `gov:relation:`，通过同一单写者 | 分别授权关系两端，验证最新关系读取不依赖投影 |
| `gov:domain:`、`gov:parse:` | `taggov/mapping.go` 和 Writer 的受支持命名空间 | 现有通用原生筛选可接收任意已分配 tag ID | 按标签来源和引用盘点。前缀不足以证明标签归系统所有 |

知识库原生筛选使用 `frontend/src/views/knowledge/KnowledgeBase.vue` 的所选 tag ID；同一 ID 可进入 UI 保存状态和聊天的 `tag_ids` 参数。工作台、阅读中心的固化 `gov:` 消费入口在源码扫描中未发现，但配置、保存筛选、Agent/MCP 动态输入与仓库外脚本均可能持有 ID。P2 必须用真实作用域（或代表性副本）对照核验，源码无直接字面量不能认定消费者归零。

## 本机只读计数

当前默认 WSL 两份文件无知识库、文档、原生标签及关联。Host 的 `ext_kb_tag_mapping`、`ext_tag_sync_failures`、`ext_projection_outbox` 均为 0 行。无法据此核对真实租户和库内标签、lease、blocked/dead 回收及历史消费者。保留这些表、工作状态及业务标签读写语义。

清空前成对备份有 8 个生命周期标签、1 条标签关联、1 条扩展映射、2 条已完成的 `tag_projection` 和 10 条历史失败记录。另一个旧版备份包含在途/历史 Outbox，可补覆盖迁移旧状态。两组数据均不足以确认所有消费者退役。

## C-10 回归

Core 已授权文档走严格标签读取。定向测试使用真实 SQLite 和原生 Repository，在保持文档可授权的情况下令标签关联表不可查询，验证 HTTP 500 / 原生错误码 1007。还覆盖合法空列表、有标签、越租户、文档不存在。Host 验证 401、403、应用 404、无法确认的 404、500、503、无效响应、超时，以及旧 Core 缺少 `tags_verified` 的成功空列表均不回退或替换。只有 Gin 未注册路由的响应允许 legacy 详情读取，`null` 和缺失数组仍拒绝。持久 Outbox 回归验证故障重试和成功后保留业务标签。全量原生标签替换仍有 Core 并发编辑覆盖窗口，按 v2.1 的投影退役工作处理。

## P2 消费路径复核（2026-11-29）

| 消费者 | 已确认实现 | 退役前待验 |
| --- | --- | --- |
| 工作台、阅读中心 | 工作台 `overview` 和阅读中心 `ReaderHistory` 使用生命周期 API；新摘要从 current/event、日期和业务族事实读取。附件工作台仍读取附件所有权和权限校验结果。 | 补齐授权矩阵、关系/附件摘要和期满状态的对照。 |
| 原生筛选与会话 | `KnowledgeBase.vue` 将所选原生 ID 作为 `tag_ids` 发送。`stores/settings.ts` 保存并恢复标签 ID，将所选标签转换为 `tag_scopes`。P5-1.3 与 P5-2 合成夹具均已验证原生列表 `tag_ids` OR 过滤、Vite store 保存/恢复、会话 `last_request_state` 与 `execution_context` 保留 `tag_ids`/`tag_scopes`；P5-2 另验证历史会话回放按 state 与 manual 标签得到预期文档。 | 在代表性副本识别受引用的投影 ID，逐项确认历史筛选与历史会话；当前真实数据未发现非空 `tag_ids`/`tag_scopes`。 |
| Agent 与 MCP | Agent 搜索目标保留 `TagIDs`/`tag_scopes` 并进入 M2 策略；P5-2 合成夹具的 tag-only Agent 搜索已正向检索到授权文档（`tool_output_chars=1900`），未泄漏未打标文档，未知与空授权仍 fail-closed；MCP 带 `TagIDs` 目标由 `related_mcp.go` 安全省略，定向 Go 回归退出 0。 | 需验证带旧投影 ID 的持久 Agent 配置和外部脚本；MCP 标签目标仍为安全省略而非功能支持。 |
| E2E 脚本 | `business_e2e.py` 显式断言 `gov:family:` 和用户标签共存，`governance_e2e.py` 会创建生命周期投影标签。 | 替换依赖投影的验收断言，验证 pending／blocked／历史记录以及回滚。 |

当前仍使用既有生产、分派和重试路径，P2 退役和冻结 B 组未放行。台账中的存量计数尚不足以识别所有历史引用。

## P5-1.3 历史生命周期标签 Shadow 验收（2026-11-29）

`go build -mod=readonly -o ../tmp/p5-1-next/shadow-verify/tag-shadow.exe ./cmd/tag-shadow` 退出 0。编译后的命令在两份离线 SQLite 夹具上按输入 JSON 的租户、库、标签 ID 和明确列出的授权文档执行。治理状态不同的夹具比较 3 个授权文档，得到旧标签独有 1 个、事实独有 1 个，另一个租户的记录被排除。只含同一文档的范围得到 `equal`。人工标签返回 `retain_native`，未知标签返回 `incompatible`，空授权范围和非空 `-wal` 均以退出 1 拒绝。两份 SQLite 文件的运行前后 SHA256 相同。

证据位于 `tmp/p5-1-next/shadow-verify/evidence.json`。`python -B tmp/p5-1-20261128/p5-1-3-consumer.py` 退出 0（status=passed_with_limitation）补验实际消费者：原生列表 `tag_ids` OR 过滤通过（3 篇文档，gov 标签 2 篇、人工标签 1 篇、并集 2 篇）；临时 Vite store 测试（一次性夹具，运行后删除）确认 `addTag` 写入 `WeKnora_settings`、重载恢复 selectedTags、`getSuggestedQuestionsParams` 生成 `tag_scopes` 且不扩成 whole-KB（记录 `tmp/p5-1-20261128/frontend-tag-persistence.txt`）。带 `mentioned_items` 标签和裸 `tag_ids` 的 knowledge-chat、带同一标签的 Agent 搜索均在 M2 桥接层返回 `no authorized document IDs for the requested retrieval scope`；提示、重排和工具输出不含文档正文，`last_request_state` 与 `messages.execution_context` 保留 tag_ids/tag_scopes，属安全 fail-closed，无 whole-KB 回退。MCP 带 TagIDs 目标由 `related_mcp.go` 安全省略，定向 Go 测试通过。关键限制是 `internal/application/service/chat_pipeline/search_parallel.go:229-237` 只展开 plain whole-KB target，带文档/标签范围的 target 一律拒绝，因此标签范围问答/Agent 功能不兼容；P2 投影退役仍需决策或修复后再放行。

## P5-2 标签范围检索兼容（2026-11-29）

P5-2 将 P5-1.3 的 fail-closed 缺口修到可用：`internal/application/service/session_knowledge_qa.go:474` 在 SQLite 本地模式设置 `localTagScope`，`:662` 的 `resolveLocalTagDocuments` 先在当前租户和知识库内解析显式文档，再调用 `internal/extensionbridge/tag_scope.go` 的 `ResolveTagScope`。Host 的 `extensions/taggov/retrieval_scope.go` 按人工标签 OR、`gov:state:*` 生命周期、业务族和关系事实匹配；`extensions/bridge/retrieve.go` 的 `NewTagScopeHandler` 和 `extensions/bridge/server.go` 的 `POST /bridge/resolve-tag-scope` 对未知、跨租户、跨库、未映射和空候选返回不兼容。`internal/application/service/chat_pipeline/search_parallel.go:231` 的 `hasResolvedTagTargets` 接受同租户、无 `TagIDs`、已有非空 `KnowledgeIDs` 的 `SearchTargetTypeKnowledge`，使标签范围进入既有 M2 门禁而不扩大到 whole-KB。

合成桌面 E2E `tmp/p5-2-20261129/p5-2-tag-consumer.py` 退出 0，证据 `tmp/p5-2-20261129/evidence.json` 为 `status=passed`：原生列表全部 3 篇、state 2 篇、人工标签 1 篇、并集 2 篇；state、manual、mixed 和历史会话回放均正向返回；Agent 搜索工具输出 1,900 字符；未知标签和空授权均返回 tag-scope 拒绝。扩展全量 38 行通过、`core-p5-2-targeted` 与标签目标子集测试退出 0、模块边界 333 个导入通过。新候选及清单见 `tmp/p5-2-20261129/new-candidate/manifest.json`（SHA256SUMS 699 项）；候选前端资源已随当前 `frontend/dist` 重建。

## 真实数据只读复核（2026-11-29）

对当前 Windows 用户 profile 的 SQLite Backup API 只读副本（`weknora.db` 16,719,872 字节，SHA256 `408a77ba69cdbb995e497856ae471d6dc2c81944295374067030aca0b35b6865`；`agentrag_ext.db` 3,522,560 字节，SHA256 `1ff6efe6296d355cd851a585bbc1ff2ba9df83b65f15a2dc2ad0b6002719b1e6`）及生产备份 `/home/ybochuan/agentrag-remediation-backup-20261116-204023/native.db`（190,218,240 字节，SHA256 `a930e945a0c09c2aef3fb51a711a2b6e62db42df7ce9f3a9b301f11d204db17e`）扫描：Windows profile 有 2 个标签、5 条标签关联、22 个会话、56 条消息；生产备份有 1 个标签、0 条关联、73 个会话、168 条消息。两份数据的 `sessions.last_request_state` 与 `messages.execution_context` 中带非空 `tag_ids`/`tag_scopes` 的记录均为 0；精确标签 UUID 仅出现在 `knowledge_tags`、`knowledge_tag_relations`、`audit_logs.target_id` 和 `ext_kb_tag_mapping`，未出现在会话、消息、Agent 配置或其他 JSON 文本中。WebView Local Storage 的 `WeKnora_settings` 两项均为 `selectedTags: []`，整个 WebView profile 未出现两个标签 UUID。当前可读真实数据未发现持久标签消费者；Windows profile 不是 76 篇生产 KB（含已删除测试库），生产备份为 2026-11-16 快照，仍不能替代完整租户审计。记录 `tmp/p5-1-20261128/real-tag-consumer-scan.json`。
