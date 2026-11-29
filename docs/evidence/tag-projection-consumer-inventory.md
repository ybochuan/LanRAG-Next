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
| 原生筛选与会话 | `KnowledgeBase.vue` 将所选原生 ID 作为 `tag_ids` 发送。`stores/settings.ts` 保存并恢复标签 ID，将所选标签转换为 `tag_scopes`。 | 在代表性副本识别受引用的投影 ID，逐项确认保存的筛选、会话回放和用户业务标签。 |
| Agent 与 MCP | Agent 搜索目标保留 `TagIDs`，标签条件会参与检索范围。Host 的归档 MCP 使用授权历史事实，相关 Go 定向回归退出 0。 | 验证带旧投影 ID 的原生 Agent／MCP 调用、持久配置和外部脚本，避免丢失或扩大已限域的范围。 |
| E2E 脚本 | `business_e2e.py` 显式断言 `gov:family:` 和用户标签共存，`governance_e2e.py` 会创建生命周期投影标签。 | 替换依赖投影的验收断言，验证 pending／blocked／历史记录以及回滚。 |

当前仍使用既有生产、分派和重试路径，P2 退役和冻结 B 组未放行。台账中的存量计数尚不足以识别所有历史引用。
