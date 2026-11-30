# 原生薄补丁记录

## 可执行补丁序列

[原生补丁清单与重放说明](patches/native/README.md) 保存两条序列。第一条从干净的上游 `v0.9.0` 验证 M0 `before_retrieve` 桥接。第二条从 `c05942701` 重放当前分支的受管 Core 和桌面差分，并对齐 `HEAD`。下列条目保留功能边界和历史验收记录。

## 入库终态 Hook（2026-11-29）

- `internal/application/repository/knowledge.go` 和 `task_queue.go` 在现有守卫写入或事务成功后，提交无子任务、异步末个子任务和 Wiki 清退完成的文档终态。补充的原生范围与时间查询在提交后限时执行。
- `internal/application/service/knowledge.go`、`knowledge_process.go` 和 `internal/router/task.go` 在现有入库终态写入和重试耗尽写入成功后，转换文档 ID、范围、状态和时间。`internal/extensionbridge/ingest.go` 只执行有界异步通知和固定回环 HTTP。治理、持久化、去重和对账由扩展实现。 [入库终态 Hook 证据](docs/evidence/ingest-lifecycle-hook-2026-11-29.md)

## Windows P7 兼容保留（2026-11-29）

- Windows 归档后的 Separate 恢复继续复用已安装的 Core 和 Host。双库升级及恢复仍使用 Host 的跨库读取，原生标签读写和历史标签 ID 范围解析继续服务既有调用方。 [P7 验收记录](docs/evidence/windows-lite-p7-archive-2026-11-29.md)

## 统一数据架构 v2.1 P0 严格标签读取（2026-11-28）

- `internal/handler/knowledge.go` 的 `GetKnowledgeTagIDs` 保留现有 Viewer、知识库访问和 API Key 作用域校验，调用既有 `GetKnowledgeTags` Repository 透传入口。查询失败返回通用内部错误码 1007，标签行越出正式作用域时同样拒绝。成功响应包含 `tags_verified: true`，确认无标签时返回 `[]`。
- `internal/handler/knowledge_tag_ids_test.go` 以真实 SQLite 模拟标签表不可查，覆盖 HTTP 500、合法空数组、有标签、缺失文档和跨租户拒绝。保留原生详情、标签写接口和搜索逻辑，C-10 扩展改动与验收见 [P0 标签证据](docs/evidence/tag-projection-consumer-inventory.md)。

## DOC-STUDIO 阅读入口（2026-11-24）

- `frontend/src/router/index.ts` 和 `frontend/src/stores/menu.ts` 注册 `/platform/reader`，复用平台的登录及初始化守卫。六语 `reader` 命名空间按同一键集维护。
- `doc-content.vue`（`canPreview()` 时）和 `ChatReferenceSourceView.vue`（存在 `knowledgeBaseId`/`knowledgeId` 时）增加内部“阅读原文”路由入口，跳转携带 `state.readerSource=true`。工作台的返回位置和两窗状态由自研阅读模块管理。
- `document-preview.vue` 新增可选 `fullscreenEnabled` prop（默认不传，原生旧调用行为不变）：仅 `active && fullscreenEnabled !== false` 时允许进入全屏，退出后恢复触发按钮焦点；fallback 全屏把焦点限制在预览根内，并保存/恢复 `body.style.overflow`。`PdfSourceViewer.vue` 不修改，Core 与 Host 接口继续使用原有实现。

## 文档清理提醒原生通知（2026-11-18）

- 用户要求工作台文档列表与原生列表一致、清理提醒进入原生顶部铃铛。原生仅新增 `internal/handler/automation.go` 的 `NotifyCleanupAlert` 薄处理器、`internal/router/routes_automation.go` 的内部路由、`internal/middleware/auth.go` 的内部免 JWT 白名单，以及 `internal/handler/extension_lifecycle.go` 的 `business_cleanup_list` 只读动作白名单；固定使用管理密钥、服务端解析知识库 owner，不接收用户/角色/任意收件人。
- 通知 Kind 为 `lifecycle.cleanup_due`、SourceType 为 `cleanup_alert`；工作台列表、30 天清理队列、扫描/确认/保留和通知内容均在 `extensions/cleanup/`、`extensions/management/` 与 `extensions/host/`。不修改原生文档、检索、生命周期或通知存储算法。
- 共享空间成员：Core 处理器注入 `KBShareService`/`OrganizationService`，把同一铃铛通知发给知识库创建者及每个共享租户的代表用户；服务缺失或查询失败时退化为仅创建者，去重按 `tenant:user`。
- 证据保留：新增 schema 35 与 `extensions/retention/`，每日按 30 天剪除已封存/失败 run 的子表证据（receipts/audit/inputs/intents/steps、快照证据、tag 同步失败），保留 run 头以保证 `feedback_qa_bindings` 外键和治理身份可核验；当前版本族的根节点证据不删。清理结果写入 `ext_evidence_retention_runs` 审计表。

## ATTACH-08B 主件删除接线

- `internal/application/service/knowledge_delete.go` 只在 `executeKnowledgeDelete` 处理已校验的原生记录、开始修改状态之前调用 Bridge。已由数据源替换软删的旧行沿用原路径。
- `internal/extensionbridge/attachment_delete.go` 将已配置 SQLite 租户和知识库范围内的文件转换为 DTO，通过固定回环、版本 1、管理 Bearer 和 2 秒 HTTP 客户端发送。只接受同请求的 204 确认。失败时本次原生执行停在修改状态之前。
- 清理意图、上传围栏、核对、重试、查询状态均在扩展模块。子件仍通过原生删除接口和原有异步清理路径处理。没有原生表、依赖、删除顺序或索引算法变更。已有附件响应测试仅改用具名字段以兼容 ATTACH-07A DTO。
- 单删、批删、清空库及 Host 离线和重启恢复见 `tmp/attach-08b-e2e.log`。候选服务和 SQLite 文件与正式环境隔离。

## M6-b 单库血缘图管理查询（2026-11-05）

- 用户明确要求提前启动血缘DAG可视化，沿用已批准的原生界面集成。新增 `business_lineage_graph` 只读动作，复用既有JWT、Viewer、KBRead及management固定回环转发。原生仅修改 `internal/handler/extension_lifecycle.go` 的读动作映射及模式参数，`internal/extensionbridge/management.go` 增加独立DTO字段。
- 图的作用域、模式、真实边、循环保护、节点/边上限和只读事务均在 `extensions/lineage/graph.go` 与 `management/lineage.go`。前端仅增加路由、菜单和 `views/lineage/`，依赖固定AntV X6 3.1.8及其运行时tslib。
- 版本历史和内容溯源的语义分开。当前仅展示已登记的单库图，不因附件Metadata或观测头自动产生边。验证和已知Windows端口问题见 `docs/operations/M6-血缘图验收.md`。

## query_related_docs MCP薄接线（2026-11-03）

- 用户明确授权可信例外。`agent_service.go`只将固定本机URL/服务端凭据匹配的服务送入现有按需发现；`mcp_catalog.go`只放行精确工具名，并为缓存工具转换当前服务DTO，不修改发现算法。
- `related_mcp.go`与`types.MCPService.AgentRAGScope`承载本次已授权targets；字段json/gorm忽略，不写原生表、不污染目录配置。`mcp_tool.go`仅对可信工具豁免未知来源拒绝，并在实际调用前覆盖私有范围参数；原生启停、审批、超时保留。
- `agent/prompts.go`追加指定引导；前端仅扩展既有相关文件收集器以读取MCP structured_content。治理、关系查询及JSON-RPC服务留在extensions，不新增依赖/迁移。实际验证与限制见操作文档。

## 附件检索与下载接线（2026-11-03，阶段二／三）

- 用户本轮明确批准检索附件Metadata、父生命周期及聊天UI。业务读取、父状态和附件关联留在extensions，无依赖、表结构或迁移变化。
- 新`internal/extensionbridge/attachments.go`仅DTO、固定回环HTTP增强（2s、版本1、服务端凭据、scope/URL验证）和附件下载适配；before_retrieve仍500ms fail-closed。
- `chat_pipeline/into_chat_message.go`在既有最终许可后增强当前结果；`agent/tools/search_knowledge.go`在既有检索/重排之后增强并透传Metadata。沿用原生scope及自有tenant从登录上下文兜底；未改检索、RRF、分块或工具算法。after失败只清除链接，回答继续。
- `handler/knowledge.go`在原下载权限校验之后、文件读取之前，附加附件专用现有许可检查。普通原件下载权限/行为保持原逻辑；父stale/archived/缺失或Host故障拒绝附件原生下载。没有改/files或其他资源代理。
- 前端`botmsg.vue`/`AgentStreamDisplay.vue`只接新卡片和已登记Markdown下载点击；TDesign组件及结构化解析/登录下载分别位于`components/RelatedAttachments.vue`、`utils/relatedAttachments.ts`和`api/relatedAttachments.ts`。
- 验证、准确命令与已知范围：`docs/evidence/attachment-downloads-2026-11-03.md`。实际候选Core/worker Host验证成功；未替换生产服务，未提交/推送。

## Office 附件薄接线（2026-11-03）

- 授权：用户明确批准`knowledge_process.go convert`文件读取后的Office附件入口；另批准正文附录拆分。提取、大小/类型过滤、父scope校验、回执对账及上传均在extensions。
- `internal/infrastructure/docparser/attachment_proxy.go`新增reader薄包装：仅配置`AGENTRAG_PARSER_PROXY_ADDR`且输入为DOCX/XLSX/PPTX文件时，先POST原字节到`/parser/native/v1/attachments`，携带Bearer、版本1和tenant/KB/doc身份；200且`status=ok`后调用原reader，超时/错误拒绝本次解析。固定120s上限、取消继承原生context，不改变解析结果。
- `internal/application/service/knowledge_process.go`仅在原`callDocReaderWithTimeout`前增加三行包装；没有改动原生读取、解析消费、分块、索引、RRF或任务算法。PDF在既有扩展代理内接入，没有追加PDF原生补丁。
- `attachment_proxy_test.go`覆盖身份传递、调用顺序、原结果保留和Host失败阻断。无原生依赖/表结构/迁移改动；源码路径与行号以当前diff为准。
- 全部docparser测试、CGO Lite候选构建及实际候选Core/Host上传列表/分块测试通过；候选未替换用户生产Core。详见`docs/evidence/attachments-2026-11-03.md`。

## M4/M5 业务界面配套（2026-11-03）

- 原生只改`internal/handler/extension_lifecycle.go`现有GET动作白名单，加入`business_relation_list`；沿用原有JWT、KB读权限、固定回环管理转发，不增加路由、依赖或原生业务算法。
- `extensions/business/feedback.go`与`management/business.go`提供同scope、精确ID/分页的持久关联候选列表；无写权限仍可读，跨租户拒绝。
- 原生导航新增关联、反馈与指导、修订发布三页，业务判断和事务仍由extensions处理。根go.mod/go.sum、007/008及原生数据库均未改变。
- 验证和页面截图：`docs/evidence/m4-m5-business-ui-2026-11-03.md`；Core/Host真实API日志：`docs/evidence/m4-m5-business-ui-api-2026-11-02.log`（本次连续工作起始日期命名）。

## M4/M5 业务管理薄接线（2026-11-02）

- 授权：用户2026-11-02明确要求尽快接线和推进M4/M5，沿用Frozen与受控区纪律；业务实现位于独立extensions，无新依赖。
- `internal/router/routes_knowledge.go`新增GET/PUT `/:id/lifecycle/business/:business_action`；沿用Viewer/KB读和OwnedKBOrAdmin/KB写守卫。
- `internal/handler/extension_lifecycle.go`只识别读/写动作、限制请求体、解析DTO；JWT身份/actor/KB权限由原生解析，不接受浏览器伪造；GET不能执行发布，API Key继续拒绝。
- `internal/extensionbridge/management.go`仅新增独立Business原始JSON字段；沿用固定回环、版本1、服务端密钥、2s管理超时和scope响应校验。未改检索、RRF、解析、Agent、调度或原生表。
- `extensions/management/business.go`和`host/runtime.go`对接真实Registry/业务服务与原生公开manual创建API；业务状态、租约、审计、重试、remote reconcile和事务均在`extensions/business/`。
- 扩展`lifecycle/store.go`提取`AppendTx`复用原event/current/outbox实现，让修订finalize与治理审计同事务，属于扩展内复用，不是原生业务重构。
- 007/008及根go.mod/go.sum保留。family投影处理、MCP消费、真实QA反馈/指导注入、binary正式文件与前端未在本批声称完成。完整记录见`docs/evidence/m4-m5-business-2026-11-02.md`。

## M3-T4 第一批（2026-11-02，未完成整体接线）

- 用户已批准T4整批薄点与未知来源拒绝，清单见 `docs/design/M3-T4-Native-Integration-2026-11-01.md`。本批不修改原生业务表、合并/RRF、工具注册器、解析或调度算法。
- `internal/handler/extension_source_snapshot.go` 与新 `extension_source_components.go`：同一授权只读事务内提供显式可选组件视图，默认v1/root兼容，完整字段hash绑定原leaf，非空/唯一/64个上限，未知chunk拒绝，无原文返回。
- 新 `internal/extensionbridge/source_run.go`、`source_copy.go`：固定127.0.0.1:8090、500ms、版本1、无代理/重定向，强服务端凭据、trace/scope及绑定检查。只做DTO、hash、HTTP与请求内身份传递；普通QA的有限文本输入/模型步骤已接线，**实际文件生产者及可读副本正向闭环仍未接通**。
- `service/session_{knowledge,agent}_qa.go`、`chat_pipeline/{governance,chat_completion,chat_completion_stream}.go`、`agent/{engine,think,act}.go`：原生scope/owner/服务端message身份建run，实际消息/选项和原始响应hash登记，独立模型/工具步骤；RAG流消费终态、Agent真正返回后收束，异常/取消中止。未适配变换/改写/重排保持unattributed，文件写入未有producer时不能封存。
- `tools/{governance,read_document,search_knowledge,list_documents}.go`：返回字段薄DTO核验；原始内容/标题/描述等匹配当前完整root。未知FAQ/图像/自定义格式、listing updated_at及重排输入不签完整证明，保留原检索/格式化算法与M2许可。
- `service/agent_service.go`：未知外部MCP在注册/读取pin元数据前省略，避免服务摘要或schema先进入模型；现有ToolRegistry和按需发现算法未改，内置知识工具保留。
- `tools/{shell_exec,shell_exec_async,search_memory,sandbox_ls,web_fetch,read_web_page,read_file,read_artifact,workspace_reader,sandbox_write,sandbox_edit}.go`：未知来源执行/读取拒绝，分页缓存也拒绝；未知追加/编辑不读取或改写旧内容。覆盖写入仍不是可读来源证明。附件读取保留原生独立授权。
- `tools/work.go`：未知详情用cheap status且不传增量读取run ID；只保留原授权ID/状态及取消，省略标题/输出/文件，未展示内容不MarkSeen；复制结果行，不修改后台存储。
- `agent/{background,engine,act}.go`、`service/{session_agent_qa,agent_service,agent_artifact_files}.go`、`chat_pipeline/memory_recall.go`：自动memory/skill元数据省略，后台未知文本不读不ACK；未知工具图片在describeToolImages之前拒绝。持久产物保留原会话/owner查询后拒绝未知模型读取，不影响人工下载。
- 治理与持久化均在 `extensions/provenance/`；worker生产provider由真实Registry/组件核验及持久Runs组成。核验中意向、源并集、步骤/producer及回执审计有原子约束，非active/T3依赖每次重查。根go.mod/go.sum及007/008未变。
- 已验证与未验证项目、并行测试基线失败、后续模型/实际写入/资源别名与E2E接线见 `docs/evidence/m3-t4-progress-2026-11-02.md`。本批没有替换生产服务或迁移用户库，T4/M2未标完成。

### Agent 文本重排来源（M5-QA）

- `internal/reranking/rerank.go` 在候选裁剪及输入准备后增加可选的调用前回调。`internal/agent/tools/{search_knowledge,governance}.go` 核对实际发送的文本是否可由原文、标题和章节路径推导，再走既有 T4 字段指纹登记。
- 重排候选提供来源证据，最终返回的正文提供反馈分块 ID。已支持文本清洗与长度截断。图像和无法核验的扩展文本沿用未封存状态。Host 校验失败会阻止该次模型调用，重排服务故障沿用原检索顺序降级。

### 生成前指导（M5-QA，2026-11-05）

- `internal/application/service/chat_pipeline/chat_completion{,_stream}.go` 与 `internal/agent/think.go` 的既有实际模型调用点改用 `extensionbridge.BeginGuidedSourceCall`。新增 `internal/extensionbridge/generate.go` 通过版本1、500ms回环HTTP调用 `/bridge/before-generate`，校验trace、scope、step、call及预算后追加临时消息。指导使用user角色追加在请求末尾：Qwen3.x等严格chat模板会拒绝非首位的system消息（`System message must be at the beginning`），尾置user消息同时保留缓存前缀。
- Host从认证run派生用户与会话身份。调用回执与active指导版本同事务写入，可绑定model step时同时保存指导指纹，原生记录追加后的实际请求hash。unattributed运行也能接受指导，来源状态保持不完整。指导接口错误、省略或非法响应时继续发送原消息。
- 业务与预算位于 `extensions/guidance/`、`provenance/guidance.go` 及迁移013。每次3条、同ID每会话2次，800预算按UTF-8字节加16消息开销保守扣减。仅当前授权库按置信度排序，缺少认证run时省略指导。
- 验证覆盖原生三包、扩展全量/build/vet、模块边界、定向race及 `AGENTRAG_GUIDANCE_E2E=1` 的真实Core/Host隔离联合运行。部署需要更新Host和重编Core。

## M2-GOVERNANCE-SOURCES（2026-11-01）

- 授权：用户要求修复RAG摘要、Agent搜索/直接读绕过，并明确接受无完整来源的历史、Wiki/图谱读取暂时安全拒绝。
- 适配器：新增 `internal/extensionbridge/documents.go`，复用现有严格before_retrieve客户端；包含tenant/KB/doc授权范围和非空session/trace关联，固定回环500ms，错误拒绝，不新增生命周期规则或状态缓存。
- RAG：`session_knowledge_qa.go`在fallback文档元数据注入前校验；`chat_pipeline/{governance.go,into_chat_message.go,data_analysis.go}`在最终拼接及数据分析前过滤；`query_understand.go`省略无来源的旧答案文档亲和背景。保留原生检索/分块/RRF算法及WebSearch结果。
- Agent：`tools/{governance.go,search_knowledge.go,read_document.go,list_documents.go,data_schema.go,data_analysis.go}`保留原生scope检查并追加实时许可；旧chunk句柄同样检查。`agent_service.go`过滤selected-doc metadata，省略KB聚合文本及自动页面上下文。
- 无来源拒绝：`session_agent_qa.go`、`agent/resume.go`、`tools/{database_query.go,search_conversations.go,query_knowledge_graph.go,mcp_tool.go,operations.go,page_tools.go,confirmed_tool.go}`及Wiki工具各Execute入口；Wiki确认前预读同样阻断。普通RAG关闭历史重放并设置HistoryLoaded，防止改写阶段重新装载旧消息。保存的会话不删除。
- 原生MCP：`mcpserver/tools_retrieve.go`过滤文档列表描述、省略KB聚合描述；`tools_wiki.go`拒绝无完整来源的Wiki索引。其文档搜索/读取复用共享工具。
- 限制与验证：见 `docs/design/M2-Governance-Leak-Closure-2026-11-01.md`。定向测试/race、CGO Lite构建、vet及真实Core+Host隔离上传/问答E2E通过；全原生包测试并非全绿，不能据此宣称M2整体完成。

## M2-LIFECYCLE-UI 原生管理薄接口（2026-11-01）

- 授权：用户选择“集成原生界面，授权薄接口并直接实施”。
- 新增 `internal/extensionbridge/management.go`、`internal/handler/extension_lifecycle.go`；`internal/router/routes_knowledge.go`登记六条JWT管理路由。沿用KB授权、写入归属与Editor检查；API Key无管理路由策略且handler再次拒绝。
- 固定回环 `127.0.0.1:8090/management/lifecycle`，独立2s超时、不使用代理/重定向；服务端管理凭据、Bridge版本1、响应scope绑定、请求64KiB/响应2MiB上限；异常归一503，409保留。
- 不改动检索、Agent、解析、分块、状态迁移算法及原生数据库。业务与持久化继续在独立extensions模块；根go.mod/go.sum未因本任务改变。
- 前端 `frontend/src/views/lifecycle/` 集成原生导航，不向浏览器下发Host凭据；权限和文档归属以服务端原生资源为准。
- 验证与限制：`docs/evidence/m2-lifecycle-ui-validation-2026-11-01.md`。

## SSRF-DISABLE（2026-10-31）

- 授权：用户要求本地单机模型接入可显式跳过SSRF防护，保留原安全代码。
- 文件：`internal/utils/security.go`、`internal/utils/ssrf_outbound_cache.go`；回归：`internal/utils/security_disable_test.go`。
- 配置：`SSRF_DISABLE=true`启用（忽略首尾空格与大小写）；未设置、false及其他值保持原检查。优先于SSRF_WHITELIST、SSRF_WHITELIST_EXTRA、SSRF_DNS_WHITELIST_ONLY。
- 覆盖：共享URL校验、白名单模式、HTTP出站缓存、重定向目标SSRF检查、共享TCP/gRPC/MySQL拨号。开启时不做安全DNS/IP/端口黑名单校验，普通连接仍正常解析域名；重定向次数/跨源凭据处理及HTTP协议约束保留。其他组件自行实现的独立限制不因本补丁被删除。
- 缓存：开启时在缓存读取/写入前直接放行，旧拒绝缓存不阻断，也不缓存新的绕过成功。
- 启动（需重新编译核心）：WSL/Bash `SSRF_DISABLE=true ./WeKnora-lite`；PowerShell先执行 `$env:SSRF_DISABLE="true"` 再启动核心。
- 验证：`go test -mod=readonly ./internal/utils -count=1`；Linux补充 `go test -mod=readonly -race ./internal/utils -count=1`，覆盖默认拒绝、开关放行、真实本机HTTP/TCP/重定向、旧拒绝缓存及恢复检查。
- 本轮实测：WSL定向SSRF/race、utils build/vet退出0；utils全包退出1，两项公网DNS用例因example.com解析到198.18.0.159而失败，未改动这些断言。完整本批diff见`docs/evidence/ssrf-disable-2026-10-31.patch`。

## M3-T1 原生只读来源快照（2026-11-01）

- 用户明确批准T1/T2：`docs/design/M3-Trusted-Sources-2026-11-01.md`。原生仅修改`internal/handler/knowledge.go`注入现有GORM DB、`internal/router/routes_knowledge.go`挂只读路由；新增`internal/handler/extension_source_snapshot.go`及测试。
- 路由沿用Viewer/KB read及handler内原生授权，不扩大机器凭据KB范围；同事务读取完整文档header/live chunks。SQLite一致读、PG显式repeatable-read（PG实服务未验）；只返回规范化指纹，不返回正文/标题/描述，不写原生表。
- 固定scheme v1；显式completed与ready、4096 chunks、hash输入64MiB、响应2MiB、查询500ms。正文加载前同事务检查数量/字节预算；未知/超限/错误拒绝，不能截断成功。
- 没有原生整文档generation：ext只保存已观察版本，每次恢复重新核对；不宣称原生不可漏历史、完整run封存或生成中撤销。独立module无根依赖改变；版本事实、审计及治理继续位于extensions。
- 真实隔离上传/Observer/快照/原生chunk编辑/旧证据拒绝E2E和边界测试见`docs/evidence/m3-trusted-sources-2026-11-01.md`。候选Core构建，无真实服务替换或用户库迁移。

## M2-T3 补充依赖管理薄接口（2026-11-01）

- 授权：用户明确“批准T3管理薄接线及扩展、界面联动”。原生生产补丁仅`internal/handler/extension_lifecycle.go`、`internal/extensionbridge/management.go`、`internal/router/routes_knowledge.go`，另补定向测试。
- 增加GET/PUT documents/:document_id/supplements；沿用原生JWT/KB读写权限，写前逐一核对child和parents的tenant/KB归属；服务端生成actor，拒绝浏览器tenant/actor/CanWrite、缺CAS、null父列表和过大请求。
- DTO增加parents/operation_id/actor_id，继续固定回环、2s管理请求、版本1、64KiB/2MiB和响应scope校验。2s为管理通道，before_retrieve原生500ms限制保持。
- 关系治理、版本核验、幂等/CAS、状态机、事务、重试、每日任务及提醒都在extensions；不改原生数据库或检索/RRF/Agent/解析/分块算法。界面嵌入生命周期详情，不下发Host凭据。
- 交付与验收：`docs/evidence/m2-supplements-2026-11-01.md`。候选Lite仅输出到tmp，生产服务/真实库未替换；完整run封存、副本门卫和生成中撤销仍为后续独立门禁。
## 附件原件读取门禁（2026-11-11）

- `internal/handler/knowledge.go` 的预览在原生知识库权限校验后复用现有附件许可。`internal/handler/knowledge_download.go` 在创建 ZIP 前核验整批中有原件的附件。
- `internal/router/{router,files}.go` 在 `/files` 完成租户验证和资源路径解析后接入同一门禁。`internal/extensionbridge/attachments.go` 从原生上传路径的租户和文档目录解析身份，使用原生同租户查询和知识库授权。已受管附件响应使用 `private, no-store`。
- 沿用现有回环 `before_retrieve` 和 Host 权威许可。隔离测试覆盖失效、Host 离线、主件删除后清理前、普通文件正向、混合批次拒绝及同文件的资源引用、物理路径和别名。独立资源授权与已签发链接沿用各自的原生路径。
