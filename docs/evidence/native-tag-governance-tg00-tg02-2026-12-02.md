# 原生标签治理 TG-00 至 TG-02 首批验收

2026-12-02，`sync/v0.9.1`，工作基线 `de10a986c`（`batch6-145-gde10a986c`）。方案引用的 `c2173a5cb` 至当前 HEAD 只有原生补丁重放工作流差异。冻结架构中的投影事实、原生标签目录与 Host 单写者约束继续适用。

## 源码核对

| 路径 | 基线情况 | 首批处理及后续验收 |
| --- | --- | --- |
| `internal/application/repository/knowledge_tag.go`，`internal/application/service/knowledge.go` | 原生文档标签的替换事务先删全部关联。`AddKnowledgeTagRelations` 单独增量插入 | 受管库按普通子集增删。治理类别用已核验 ID 与预期集合条件更新。漏带已有治理标签会保留，新的手工绑定或过时治理 ID 会拒绝。旧 Host 的配置机器身份不能在受管库继续使用旧替换路由。前端批量操作仍需和 TG-03 联验 |
| `internal/application/service/tag.go`，`internal/application/repository/tag.go` | 标签更新允许变更名称、颜色、排序。`force` / `contentOnly` 可触发文档队列、FAQ 分块与索引删除 | 按规范化前缀保护当前记录和保留名称，先于删除副作用执行。闲置自动清理排除受保护项 |
| `internal/application/service/knowledge_create.go`，`knowledge_auto_tag.go`，`knowledge_faq*.go`，`datasource_service.go`，`knowledge_clone_move.go` | 上传、LLM 自动标签、FAQ 导入缓存、数据源按名建标和克隆均可间接写 | 各入口共用保留名称保护。文档新增在写前检查。FAQ 显式、预取和后台再校验。自动标签候选排除保留项，同步和复制不穿透治理身份。需补单库克隆、跨库移动和不同资料类型的隔离组合测试 |
| `extensions/taggov/mapping.go`，`managed_store.go`，`writer.go` | 旧写入按同名刷新映射并整体替换。旧健康检查只含四项 | 独立试点走 Core 受信写路由。丢失创建应答可按稳定 ID 请求确认。新映射禁止按名认领、静默换绑和目标类别不完整写入。生命周期、业务族、关系复用相同单写者；提交后只核对目标类别并复读事实 |
| `extensions/taggov/retrieval_scope.go`，`frontend/src/views/lifecycle/model.ts` | 两者识别七个状态。v1 测试明确依赖部分旧映射在原生 ID 已不存在时继续按事实匹配 | 保留 v1 兼容行为。实时请求中存活 ID 校验、v2 组合筛选和工作台未核验状态另按计划实施 |

`extensions/lifecycle/machine.go` 定义 `pending`、`scheduled`、`active`、`stale`。废止生效在 `extensions/business/repeal.go` 产生 `archived`，版本发布在 `extensions/business/revision.go` 产生 `superseded`。`failed` 在检索协议和界面中保留为兼容值。本轮未发现直接由解析失败新增该标签的事实生产者。旧快照只有八项计数证据，缺少目录明细，第八项待核实。

## TG-00 离线双模式复核

`extensions/cmd/tag-shadow -inventory -native <快照> [-extension <扩展快照>] -tenant <租户> -kb <知识库>` 要求明确作用域。双库以只读 URI 附加，单库读取 `main`。拒绝非空 WAL／journal。默认仅输出计数和受支持状态码。会话统计使用实际 SQLite 字段 `sessions.agent_config`，消息使用 `messages.execution_context`，Agent 使用 `custom_agents.config`。这些是精确 UUID 出现在 JSON 中的计数，WebView 保存筛选、外部脚本和含缺行未知 ID 的配置需另检。

| 项目 | P5 Shared 样本 | P5 Separate 样本 |
| --- | ---: | ---: |
| Core／扩展 schema | 51／41 | 51／41 |
| 原生标签／关联／映射 | 3／3／1 | 0／0／0 |
| 目录异常／重复 ID／软删 | 0／0／0 | 0／0／0 |
| 涉及该库标签 ID 的会话／消息／Agent 配置 | 1／1／0 | 0／0／0 |
| 受支持状态的现存原生项 | `active` | 无 |

两个命令均退出 0，核对前后 SQLite 文件 SHA256 完全一致。两样本均有 `(tenant_id, knowledge_base_id, name)` 原生唯一索引、文档标签关联联合主键和映射稳定码联合主键，均无 `(tenant_id, knowledge_base_id, tag_id)` 唯一索引。首批在扩展写事务内拒绝冲突。本轮无架构迁移。Shared 中 `verified_at` 非空只说明旧映射曾核对过，仍需补身份来源证据。

另以 P6 切换前停机备份生成两份一致的离线副本后执行同一盘点，命令退出 0。备份中的一个文档库为 schema 51／41，原生标签、文档标签关联、扩展映射和 SQLite 中的标签消费者计数均为 0，唯一约束同上。源备份与现有 sidecar 的 SHA256 前后一致。这个时间点的副本不能核实当前真实 profile 或其他旧备份的第八项名称。

## TG-01 与 TG-02 试点范围

- 通过两个配套原生路由，仅接受开启试点且作用域匹配的 Lite 本机请求、配置的原生机器身份、专用凭据和版本 1。Core 在 SQLite 事务内重新读取文档、作用域与存活目录。关系差量只包含已授权类别。
- 环境开关默认关闭。旧投影未与新入口并跑。新路径使用独立凭据 `AGENTRAG_NATIVE_TAG_WRITE_KEY`，Core 另外核对 `AGENTRAG_NATIVE_TAG_WRITER_KEY_ID`。旧持久会话和标签 ID 保留。现有生产桌面启动器未接入此次试点。
- 首批仅为独立快照及测试库提供代码。真实旧库完成只读盘点前，仍需解决历史绑定与受限名称不一致时的跨重启冻结。实际老库补齐、已存历史 ID 的受控登记、周期关联对账和恢复演练待后续批次。第一版完整上线必须先通过这些验收。

## 分支基线与验证限制

- Core 和 Host 构建成功。`go build -mod=readonly -tags sqlite_fts5 ./cmd/server` 使用锁定的 SQLite 驱动头文件，`go build -mod=readonly ./cmd/extension-host` 在扩展模块内执行。Core 标签定向回归、扩展编译／静态检查与模块边界检查退出 0。
- `python -B extensions/scripts/native_tag_e2e.py --core <Core> --host <Host> --scratch <隔离目录>` 退出 0，覆盖 Shared／Separate 的真实两进程。验证同一目录创建请求复用 ID，普通原生 API 拒绝保留名称，凭据不足和旧机器全量协议被拒绝，`force`／`content_only` 请求在 Host 停止时仍被拒绝，启动后初始化七项状态目录，Host 投影 `active`，清空普通标签不移除治理项。Host 重启可读到相同目录 ID。Shared 联调曾遇到 `SQLITE_BUSY`，当前只对标签 SQLite 事务重试整个读写操作，独立目录初始化会重试暂时错误。
- 原生补丁基线 `python -B scripts/verify_native_patches.py` 退出 1。0001 至 0004 可重放，但序列末端与当前 HEAD 的 `internal/extensionbridge/management.go`、`internal/handler/extension_lifecycle.go` 不一致。这两处不属于此次改动。新的受管源码在仓库正式提交后再登记为 mail patch。
- 扩展全量 Go 测试在 Windows 上有两项失败。`business.TestReviewedCorrectionPublicationReplacementAndMarkdown`、`corrections.TestCorrectionUpgradeBridgeManagementAndRetention` 均遇到 `renameat` 返回 `The handle is invalid`。在 HEAD 的只读归档重跑两项，原样复现。
- Core 所涉包跑全包测试退出 1。路由、类型包通过，仓储、服务、Handler 另有迁移后沙箱、数据源调度、ZIP 下载、技能脚本和 Git checkpoint 等失败。标签定向命令单独退出 0。Linux race、文档工作台及安装版构建本轮无验证。
- Python 脚本套件在普通可写 Windows 临时目录执行，`python -B -m unittest discover -s scripts -p '*_test.py' -q` 退出 0，共 93 项，4 项平台相关跳过。初次两项 SQLite 只读 URI 在含 `#` 的默认沙箱临时目录失败。

Windows 安装版 WebView2、当前真实知识库对账、备份恢复和历史消费者验收尚待执行。`git diff --check` 退出 0，改动范围为原生及扩展标签链路、验证脚本、台账和证据文档。
