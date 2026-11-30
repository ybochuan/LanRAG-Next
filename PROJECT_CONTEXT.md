# AgentRAG 项目上下文

> 本文件只记录稳定架构与实现事实。当前里程碑、部署版本、扩展库 schema 等动态状态统一由 [STATUS.md](STATUS.md) 汇总；任务与验收事实见 [TASK_BACKLOG.md](TASK_BACKLOG.md)。

## 统一数据架构与信息治理专项

- v2.1 冻结长期目标为单物理 `weknora.db`、Native/Governance 双逻辑域、Core/Host 双进程。Core 写原生表，Host 写 `ext_` 表。两套迁移分别记账，Bridge v1、Outbox、Saga 和对账继续保留。Separate 用于现有运行及迁移回滚，Shared 写入需要双驱动、迁移和增量拆回验收。
- 原生严格标签读取在原有 Viewer/KB 授权后直接调用可传播错误的标签查询。Host 对同名接口的成功响应校验 `tags_verified`，仅识别原生路由器的缺路由响应作为旧详情回退信号。标签投影仍不具备约束原生 UI 并发标签写入的能力。
- Windows 安装版新配置让 Core/Host 共用本地 `weknora.db`。Host 保留扩展迁移账本、串行事务及 `synchronous=FULL`，运行时写连接只允许扩展表写入。Shared 的 `ViewNative` 在一份 `mode=ro` 数据库上读取两个逻辑域；Separate 按请求只读附接原生库。Core 保留 FTS5/vec0 索引管理。已有双库通过显式离线命令构建、校验和发布候选库，切换后旧库保留在原路径。见 [SQLite 验收](docs/evidence/sqlite-driver-compatibility.md) 和 [Windows 运维](docs/operations/Windows-Lite-Desktop.md)。
- Windows 旧扩展库归档与 P6 切换前的原生库、sidecar、原件和解析产物配套保存。Separate 恢复演练使用归档的可写副本，并用安装版 Core 和 Host 复核权限、文件读取和索引。 [P7 验收记录](docs/evidence/windows-lite-p7-archive-2026-11-29.md)

## Host 任务监督

- Host 将组件组装与运行控制分开。关键循环意外退出会撤销本地就绪并取消在途请求。可选循环独立退避重启，`/readyz` 在兼容响应中附加 `degraded_workers`。Host 等后台任务退出后释放标签写入器和数据库。 [故障注入验收](docs/evidence/host-worker-supervision-2026-11-29.md)

## 扩展模块依赖

- 关联文档查询由 `business/related` 负责版本核验，`store` 负责候选关系 SQL。两次读事务之间刷新原生版本，返回前在同一快照再次核对关系及两端状态。管理端通过领域读取接口获取已确认的文档族和限量生命周期历史。
- 发布件标记由 `contract` 定义，`store` 依赖标记与本地数据库。扩展 CI 检查 `store` 的生产代码直接引用数，并按包限制原生 API 客户端的直接引用。 [扩展依赖首批验收](docs/evidence/extension-dependency-boundaries-2026-11-30.md)

## 原生补丁重放

- `patches/native` 保存固定上游 M0 和当前分支检查点后的原生 mail patches。CI 在临时仓库应用补丁，检查补丁及受管树摘要，将当前序列与 `HEAD` 核对，并从两份重放树构建 Core。 [维护说明](patches/native/README.md)

## 文档工作台

- `/platform/documents` 是治理入口。台账、待复核、库级规则和反馈审核共用知识库选择。单文档详情聚合有效期、业务版本族、关系、图、审计、建议与修订发布；旧治理地址跳转到工作台中的对应视图。
- 台账和详情从已确认的业务族成员读取名称。面向文档的关系图省略观察链标识，观察节点及旧接口字段仍用于历史核对和兼容。
- 单文档关系从主件和补充通知两端展示当前依赖声明，沿用补充通知详情编辑。治理记录按两端展示建议确认／忽略及补充声明变更。拆分批次可从原件和已发布子件查看。上述视图读取既有扩展事实。
- 扩展 schema 28 以原生已封存问答绑定保存用户明确提交的问答摘录和建议修订。摘录和核验引用仅对该库有治理权限的审核员可见。审核定稿独立保存，沿用冷静期与激活流程。问答反馈指导只在本库当前模型步骤使用同一来源分块及版本时可选取。
- 扩展 schema 29 保存原生文档可用性观察（active/missing/deleted）。业务族读取和图投影展示可用性；发布头缺失只能通过显式确认的 `family_head_recover` 恢复，不自动提升成员。恢复以旧件缺失、新件当前可用、成员关系、依赖和版本链复核为前提，并写入替代事实、审计和投影意图。工作台在发布头缺失时显示告警，并在当前成员页提供选择可用成员、填写原因和二次确认的恢复入口。
- 扩展 schema 30 支持跨库规范性文档关系：`amends`、`interprets` 和经二次确认的跨库 `related_to` 可指向另一知识库的主件；同库仍写 `ext_lineage_edge`，跨库关键边写 `ext_lineage_edge_cross_kb`，关系记录保留两端知识库。扩展 schema 31 支持跨库补充声明（`supplements`）：跨库父件写入 `ext_supplement_cross_parents`、`ext_supplement_cross_edges` 和 `ext_supplement_cross_edge_facts`，同库仍使用原表；依赖评估、关系查询、`relations-cross` 图和 MCP `query_related_docs` 均覆盖同库与跨库声明。
- 关系声明、确认和撤销在同一事务写入持久 Outbox；`tag_projection`/`relation_tag` 处理器按文档重算当前 active 关系的 `gov:relation:<edge_type>` 命名空间。跨库关系分别给两端知识库的文档入队；投影失败只重试标签，不回写关系或生命周期事实。
- 跨库关系图使用 `relations-cross` 模式：基础关系图追加 `ext_lineage_edge_cross_kb` 边和跨库节点，节点返回 `knowledge_base_id`；管理端按节点所属知识库加载标题，前端关系图提供“包含跨库关联”开关。
- 工作台台账和待复核按已核验的当前生命周期投影读取，投影损坏的文档标记为降级而不是让整页失败；待复核还会隐藏已失效、已归档或不可用文档的旧提醒。版本族工作台同时读取同库和跨库关系/补充声明，前端详情抽屉按记录所属知识库打开、查询和加载标题。

## 业务文档族（FAM-01）

- 扩展 schema 23 保存同库人工创建的业务族和成员。每个文档在一个库内至多属于一个业务族，登记或移出与修订号、幂等回执及审计同事务提交。登记时重新核对原生文档的租户和知识库，支持仍可观察的历史文档。
- `ext_document_version_family` 继续维护每个原生文档的观察链。业务族 ID、观察链 ID 和最近观察版本节点分别返回。成员登记独立于生命周期、发布、关系与标签。
- 原生 JWT 管理入口转发 `family_create`、`family_member_add` 和 `family_member_remove`。族与成员查询由 Host 管理接口提供，也可由原生 JWT 入口在知识库授权范围内转发。
- 扩展 schema 26 保留成员当前或已移除的登记与原因。成员移除只更新业务族登记和当前成员索引，操作记录留在审计中。已发布头和被待审、已预约或待复核替代引用的成员不能移除。附件和拆分子件不登记为业务族主件。

## 同族受控替代（FAM-02）

- 扩展 schema 24 持久保存同族替代提案、两端观察版本、预约与生效回执，独立维护业务族发布头。原生 JWT 仍通过既有管理入口转发创建、明确确认和取消操作。
- 预约获批后，现有发布门卫暂扣新件及依赖它的补充内容。到期时 Host 重新观察两端并核对族修订号、成员、有效期、依赖与血缘。通过后在同一扩展事务提交旧件 superseded、关键边、业务发布头、回执、审计和生命周期 Outbox。
- 确认的版本或成员变化进入待复核，短暂观察失败维持预约并重试。已生效替代保留历史，取消操作仅用于尚未生效的提案。
- 版本更替时间轴按制度生效日排序，单列系统登记时间。已执行发布件之后的连续到期草案可预览并整链确认。确认锁定预览指纹、草案次序和族修订，整批事务提交每段边、失效事件、发布件、审计及投影意图。已失效或版本变化的草案转人工复核。

## 存量文档族与投影（FAM-03）

- 扩展 schema 25 保存经人工确认的旧发布链映射，保留历史发布版本、观察链和审计回执。当前业务族发布头的旧发布门禁独立于投影开关。
- 分库开关控制旧图和标签如何投影业务族。只有当前登记或曾纳入业务族投影的文档参与切换。未归族且无明确移除记录的文档保留已有标签。原生标签通过现有单写者和 Outbox 更新。

## 文档族工作台与建议（FAM-04）

- 原生 `/platform/families` 使用 JWT 知识库管理路径读取族列表、成员、工作台、替代计划及建议。可写权限由原生知识库授权决定，治理事实与写入规则由扩展维护。
- 扩展 schema 27 保存分库权重、阈值、后台扫描状态、两端观察版本、证据和确认或忽略结果。确认归族或关系与对应审计同事务；确认替代建议只生成待审批计划。
- 扫描默认使用标题词片、提及及分块证据。设置 `AGENTRAG_FAMILY_EMBEDDING_ORIGIN` 与 `AGENTRAG_FAMILY_EMBEDDING_MODEL` 可用回环模型对已核验标题取向量。候选只保存相似度和模型名，向量留在扫描进程内。

## 附件自动归属（ATTACH-08A）

- 扩展 schema 15 的 `ext_attachment_links` 保存提取导入意图和已确认的同库附件归属。Host 校验源字节与原生主件文件哈希，先持久领取上传回执再 POST，核对原生子件 scope、回执与文件哈希后登记。重复提取复用同一附件；上传结果未知时只按回执对账。父件和子件原生文件哈希用作版本标识，附件 SHA-256 用作提取内容标识。
- 原生已有 JWT 文档关联列表呈现 `attachment_of` 自动登记项；生命周期快照在读取时动态继承父件的 `effective_from/effective_until`（子件持久注解不复制，父件日期变化即时反映；父件到期可在重评估时使附件进入 stale）。单库图的文档关联视图优先使用文件指纹相符的当前已观察版本；版本族缺失时以归属记录合成文档节点显示归属，合成节点只表示提取归属、不代表已观察版本。底层 `ext_lineage_edge` 枚举、内容溯源和版本历史语义保持各自独立。
- 检索、关联文件 MCP 和原生附件下载沿用既有入口。附件许可额外检查同库父件仍可读；带新回执的附件还必须匹配持久归属、父版本和附件版本。历史附件兼容既有 Metadata 展示，盘点命令单独标为 legacy，语义映射和旧标签均不授予清理权限。
- `attachment-backfill -audit-ownership` 只读统计旧附件、已核对归属、缺失父件、库归属冲突和回执或版本不符。

## 文档关系与附件换版

- schema 17 扩展同库业务关系为 `cites`、`implements` 和 `template_for`。复用原生管理入口和扩展回执、审计及两端观察版本核对。图从业务记录投影这些关系，附件归属和生命周期继续各用独立的规则。
- schema 18 记录附件历史状态和旧附件归属证据。受支持的主件完整提取后，扩展库按原生文件哈希核对整组附件，复用仍在的归属，将消失的附件标为历史。历史归属退出当前问答与下载，仍由主件删除流程清理。
- `attachment-backfill -plan-legacy-ownership` 从原生 SQLite 与本地原件只读生成清单，支持直接本地路径及同租户、同文档 `source_file` 绑定的 `resource://` 引用（活跃、本地、无路径前缀的后端）。`-apply-legacy-ownership` 重新核对清单的字节、哈希和同库身份，并在工具支持的 schema 18 及以上扩展库中登记审核通过的条目。确认后的旧附件证据类型为 `legacy_reextracted`，仍需通过当前版本和删除门卫。

## 制度拆分发布（REL-05）

- 扩展 schema 19 在 `ext_revision_split_batches` 锁定同库在线 Markdown 源版本，在 `ext_revision_split_parts` 登记经整批审批的 2–8 份分件。原生「修订发布」页面创建和审阅批次，再逐件推进发布。
- 分件以原生 `channel` 携带发布凭证，先创建禁用草稿，提交目标 ID 后才由发布器请求索引。普通检索和历史 MCP 都以发布凭证及目标 ID 拦截未发布内容。首个完成索引及治理确认的分件在一个扩展事务内解除自身门卫、让旧制度成为 `superseded` 并写审计。后续分件核对同一源版本，失败可对账并复用原目标。
- 血缘版本历史投影 `split_from`，方向为分件发布版本指向锁定的旧版本。各分件有独立版本族，沿用原生管理路由和既有关键血缘枚举。

## 制度废止（REL-06）

- 扩展 schema 20 保存同库的废止通知、目标制度、两端已观察版本、批准时点和实际执行凭证。管理页通过原生授权接口提交及审批，Host 在到期时验证文档身份、版本和启用状态。
- 废止正式生效时，旧制度归档，生命周期事件、当前状态、标签投影意图和审计同事务提交。到期核验期间的读取限制是临时权限判断，补充件生命周期仍依据已提交事实迁移。已执行的 `repeals` 从废止通知版本指向被归档的制度版本。

## 条款关系（REL-07）

- 扩展 schema 21 保存同库两份文档的条款关系。每端锚点由已观察版本、原生分块 ID 和正文 SHA-256 组成。例外从特殊条款指向通用条款。冲突确认后进入待裁决，管理员选择处理方式并填写依据。审批、裁决和撤销复用业务回执与同事务审计。
- 管理列表保留原版本和历史裁决。关联图按扩展库最近观察到的版本头投影，排除已知失效、到期废止等待和撤销记录。创建、确认和裁决重新读取两端原生证据，并在扩展事务内核对本地权限。管理页只预览与原指纹一致的正文。条款关系供管理工作台和关联图查阅。

## 受管附件随主件删除（ATTACH-08B）

- 扩展 schema 16 保存同库删除意图及附件清理进度。启用 SQLite Lite、明确的 `AGENTRAG_TENANT_ID` / `AGENTRAG_KB_IDS` 及共享管理凭据时，原生文件删除任务在首次状态修改之前提交持久意图。Host 不可用或附件上传结果未核对时，任务暂缓执行。
- 该意图立即阻断关联附件的普通检索和原生下载，并阻止新附件上传。worker 使用与 Core 同一个 `DB_PATH` 的只读 SQLite 通道核对原生软删除记录，复查附件的库、父件、回执及文件版本，再调用原生删除 API。已提交但未完成的任务持续核对，重启续跑；旧 Metadata 本身不能授权清理。
- 文档关联列表报告「附件清理中」「清理待重试」「已随主件删除」。原生 API 的 HTTP 200 继续表示任务已提交。覆盖进入共用执行点的单删、批删和清空库，整库删除和数据源硬删是独立入口。

## 一键启动（2026-11-05）

- 入口分层：Windows `start.cmd` → `scripts/onekey.ps1`（Docker Desktop/docreader、MinerU、supervisor 与两台模型、WSL 网络模式），随后前台调用 WSL 的 `start-all.sh`（Core/Host/凭证/MCP）。`start-all.sh` 仍可单独运行，只做 WSL 半并如实报告 Windows 侧缺失。
- 网络前提被脚本接管：检测**运行态**（`wslinfo --networking-mode`，不是读配置文件），非 `mirrored` 时备份 `.wslconfig` 并改写、`wsl --shutdown` 重启；`start-all.sh` 启动前从 WSL 侧实测 8092/8000/8081/8082，缺失只降级告警，`AGENTRAG_STRICT=1` 才中止。WSL→Windows 回环只有 mirrored 成立，NAT 下模型地址无解。
- WSL 网络（2026-11-05 实测，2026-11-07 更新）：WSL 2.7.13.0 在本机 Windows build 26340 上 mirrored 在启动期失败（`CreateInstance/CreateVm/ConfigureNetworking/0x8007054f`），WSL 回退；`dnsTunneling=true` 时回退到 `none`（只有 `lo`，Windows 进不来、网页打不开），关掉后回退到 `nat`。`wsl --shutdown` 不够，重启 Windows 才能恢复 mirrored。启动器因此：切失败写 `data/.wsl-mirrored-failed` 并在后续启动跳过（`start.cmd -FixNetwork` 强制重试）。NAT 下 docreader（Docker 端口转发）仍可达，MinerU/embedding/rerank 不可达。2026-11-07 安装 WSL 3.0.3.0 后 mirrored 实测恢复正常：`ip -brief link` 有 `eth1`、`/etc/resolv.conf` 正常，Windows 浏览器访问 `http://127.0.0.1:18880/` 返回 200，旧版 2.7.13.0 的上述故障不再复现。
- 令牌只生成一次并存 0600 状态：`launcher_config.py` 新增 `STATE_ONLY` 键（supervisor token/addr/bin/state、模型清单、Docker 服务、MCP 开关与 `MCP_ADMIN_KEY`），`emit_env` 不再写入 private.env；只有 `token` 动作打印它。控制台一 次输入后重启不再需要。
- supervisor 实例状态不持久（state 只存 spec），因此一键流程按 spec 逐台 `POST /start` 并做能力验真（embedding 维度、rerank 分数），而不是“supervisor 活着就算好”。
- docreader 由一键启动接管（2026-11-05）：上游 compose 只在容器网络 expose 50051，本机 Core 跑在 WSL，因此新增 `docker-compose.docreader-host.yml` 把 `127.0.0.1:50051` 发布出来，并用 `AGENTRAG_DOCREADER_IMAGE` 固定镜像（本机 docker.io 不可达，实测用 SWR 的 `weknora-docreader:v0.8.0`，与 v0.9.0 Core 的 `ListEngines` 协议兼容：builtin/markitdown/opendataloader 全部 available）。`prepare` 只在 50051 真可达时写 `DOCREADER_ADDR=127.0.0.1:50051`/`TRANSPORT=grpc`，避免页面假装已连接。
- 一期一键启动踩到的真实故障：`MINERU_ENDPOINT` 在某次镜像模式启动时被回退逻辑算成 `172.0.0.1:8000` 并写进状态，Host 启动后一直用它，表现为「MinerU 服务不可用 / request canceled」。现在 `normalize_mineru` 每次 `prepare` 重校验：可达的远程地址保留，不可达且本机回环可用时改回 `127.0.0.1`，镜像模式下不再回退到网关；地址只在 Host 启动时读入，改完必须重启一次。
- MCP 注册改为专用 full-access API key（`X-API-Key` + `X-Tenant-ID`，路由守卫 `apiKeyManageMCPServices(apiKeyFullAccess())`，full-access 短路能力检查），幂等创建/更新并刷新目录；`mcp-key` 需一次交互登录签发，未签发时只告警不影响启动。

## 单库血缘可视化（2026-11-05）

- 原生导航 `/platform/lineage` 使用 AntV X6 3.1.8，提供版本历史、内容溯源、文档关联三个视图。库切换沿用原生可访问知识库列表，支持图中名称/编号搜索、缩放、平移、节点详情及指定节点展开。
- 查询通过已有JWT接口 `GET /api/v1/knowledge-bases/:id/lifecycle/business/lineage_graph?mode=...&id=...`，mode为 `version-ancestry`、`provenance` 或 `relations`，id为可选根节点。原生仅鉴权和转发；`extensions/lineage/graph.go` 在同一只读事务内读取实际节点与边。根节点查询复用现有有界、带循环保护的遍历。
- 图只包含当前库登记的节点和关系。版本历史使用supersedes/merged_into，内容溯源仅derived_from，关联使用supplements/amends/interprets/related_to及符合ATTACH-08A条件的attachment_of投影；附件缺失版本族时以归属记录合成文档节点显示归属，合成节点不代表已观察版本。最多256节点/512边，响应与界面显式标出截断。旧附件Metadata不作为图中的归属边。
- 节点名称来自当前原生文档标题，生命周期表示文档当前状态，观测序号和current标记来自已有观察版本族。普通编辑和当前观测版本均不自动代表制度已发布。浏览器验收使用 `frontend/src/views/lineage/browser.fixture.mjs` 的合成数据，真实接口验收通过 `AGENTRAG_LINEAGE_E2E=1` 与既有business E2E联合运行。

## 关联文件MCP接线（2026-11-03）

- `extensions/mcp/server.go`在worker的现有回环端口挂载`/mcp` Streamable HTTP，提供只读query_related_docs；使用现有管理凭据。supplements查询当前版本边及当前声明、active许可，覆盖同库与跨库父件；`relations`返回当前active、版本匹配的同库/跨库关联元数据（仅知识库/文档/边类型/置信度/方向，不含正文）；附件仍从Metadata读取；schema不支持attachment_of，本批不新增迁移。
- 原生仅允许固定本机URL、匹配凭据及工具原名的可信例外；按需发现/审批保留。会话授权范围通过不持久化DTO随调用注入，工具目录缓存不授予其他会话的范围；未知外部MCP仍拒绝。
- Agent系统提示词引导发现/调用；MCP structured_content复用关联文件卡片。注册脚本及实际模型验收步骤见`docs/operations/query-related-docs-MCP.md`；本轮未注册生产连接或运行真实模型自主调用验收。

## 附件检索、下载与父状态联动（2026-11-03，阶段二／三）

- worker通过`weknora/attachment_read.go`的原生batch/list API读取阶段一Metadata；`retrieval/policy.go`在最终DB快照同时要求附件自身和同库父文档生命周期为active。父缺失、非active、读取失败均不能放行；不写附件血缘边，也不把父件状态复制进子件持久事实；生命周期快照读取时动态继承父件有效日期，重评估时父件到期可使附件进入stale。
- 已挂载`POST /bridge/after-retrieve`附件增强，沿用版本1、配置tenant/KB及服务端`AGENTRAG_MANAGEMENT_KEY`鉴权；命中主文档返回其附件，直接命中附件返回自身链接。原生RAG和Agent薄调用把JSON数组放入`SearchResult.metadata.related_attachments`，增强失败清除旧字段并省略卡片，保留回答流程。
- 下载链接使用现有`/api/v1/knowledge/{id}/download`，沿用原生Editor/Contributor权限与登录凭证。`DownloadKnowledgeFile`仅对附件再调用现有before_retrieve；旧卡片点击时重新校验父状态，Host不可用关闭下载。原生`/files`存储代理、旧签发资源和已下载字节不属于本批撤销范围。
- `frontend/src/components/RelatedAttachments.vue`以TDesign在RAG/Agent回答下显示去重下载卡片；复用现有登录Blob下载，Markdown中的同一已登记链接也可点击。历史卡片不后台推送状态，点击拒绝时显示制度过期/权限变化提示。启用、验证与截图见`docs/evidence/attachment-downloads-2026-11-03.md`。

## 文档附件独立入库（2026-11-03）

- `extensions/parser/attachment/`提供有序Extractor Registry：PDF使用既有纯Go pdfcpu的`ExtractAttachmentsRaw`；Office读取OOXML的word/xl/ppt embeddings；DOCX正文按独立“附件N”段落拆分，保留对应段落、表格、样式及包资源，普通正文引用不拆。
- 仅导入PDF/DOCX/XLSX/PPTX，单件严格小于20MiB，源50MiB、单批32件/64MiB；OLE `.bin`不解包。正文附录生成`annex-01.docx`等独立文件，保留主文档原件。
- worker复用原生公开文件上传API，同库写入字符串Metadata `is_attachment="true"`、`parent_document_id`和`attachment_sha256`。导入器先核对父scope、串行提取上传、只提取一层；重试先查原生列表核对回执，其他父文档的去重冲突不覆盖Metadata。
- PDF在字节校验后、预检前提取；Office通过`knowledge_process.convert`三行薄包装调用`POST /parser/native/v1/attachments`，原有reader、解析消费、分块和调度保持原逻辑。沿用Parser共享凭证、版本1和身份Header；未配置代理时Office保持原行为，probe无Importer时附件接口503。
- 阶段一不创建`ext_lineage_edge`，父标记不构成来源证明；阶段二／三按上节在读取时校验父生命周期，子文档自身仍由Observer管理。原生无跨父附件专用去重键/事务，不能宣称批量原子性或跨Host exactly-once。操作及实测边界见`docs/operations/文档附件提取与入库.md`。

## M4/M5 后台业务接线（2026-11-02）

- `extensions/business/`复用DB单写者、M3 Registry与M2/T3许可，提供同库规范性关联/语义候选、双向active关联查询、管理反馈与指导、修订提案和手工Markdown发布Saga。GraphRAG默认关闭，默认关联权重未做真实标定。
- 原生GET/PUT `/api/v1/knowledge-bases/:id/lifecycle/business/:business_action`沿用JWT和KB权限，只传业务DTO；`extensions/management/business.go`执行业务。管理列表支持正文/风险/截止时间/完整修订内容、精确ID与20项分页，包括持久关联候选`relation_list`。
- `frontend/src/views/business/`通过原生导航提供`/platform/associations`、`/platform/feedback-governance`、`/platform/revisions`；复用原生JWT，不向浏览器下发Host凭据。页面按当前KB读写权限展示动作；审批核对完整正文、冷静期和高风险二次确认。结果未知时保留原operation_id/内容供重试，结束核对前阻止切页。
- 扩展 schema 11 新增业务表、回执和审计。schema 12 增加问答反馈绑定和已核验分块 ID。schema 13 保存指导调用、会话预算与模型步骤的指导指纹。review CLI 识别 5–13，14 及以上拒绝。
- `extensions/cmd/agentic-eval/` 是只读评估客户端：按问题集创建会话、发起一次 `agent-chat` 流式请求，从服务端 SSE 的 `tool_call` 帧自报 `iteration` 计数 Agent 轮次，同时记录工具调用总数与工具序列。它不写治理状态、不改生产配置。轮次与工具调用数是两个量纲：一次轮次可含多个并行工具调用，评估冻结架构「轮次上限 3–4」只能用轮次口径。内置 `builtin-smart-reasoning` 的 `max_iterations` 为 50，与冻结要求的 3–4 尚未对齐，属待决策项。
- 扩展 schema 32 保存快速通道抽样复核与主题恢复记录：Host ticker 在低/中风险反馈冷静期到期后自动激活，低风险按 feedback ID 确定性哈希抽取 20% 进入待复核，高风险仍需显式二次确认；同主题两次负反馈熔断后经二次确认记录恢复事件，只允许新指导进入 active，旧指导不自动复活。该能力自 schema 32 起提供；其他环境仍须按运维流程在维护窗口迁移，未迁移环境不提供这两项能力。
- 反馈沿用低/中/高风险 24/48/72 小时冷静期和审批流程。聊天页 `AnswerFeedback.vue` 为已完成且带单库引用的快速问答提供入口。`feedback_capture` 用原生登录身份匹配已封存的本人答复，分块从扩展账本读取。Agent 文本重排前核验实际候选，`search_knowledge` 只为最终返回的已核验正文登记反馈分块。缺少分块 ID 或完整来源证明的运行会被拒绝。同一答复只收一条反馈。
- `extensions/guidance/` 在 `before_generate` 按置信度选择当前授权库的 active 指导。快速问答的流式、非流式调用和 Agent 每轮调用将指导作为临时消息追加到请求末尾。接口身份由原生已认证的 run 派生，有可绑定的 model step 时记录指导指纹。默认快速问答等 unattributed 运行也可接受指导，其来源状态仍保持 unattributed。缺少已认证run时省略指导。HTTP 500ms、失败省略指导；原生来源校验继续独立执行。
- 指导预算按租户、会话 owner 与 session 持久化，跨重启及并发共用。每次最多3条，同一指导每会话最多2次。相同 run 和原始模型请求指纹重试复用回执，重新检查当前状态与版本。总预算800按每次追加内容的 UTF-8 字节数加16消息开销保守扣减，可能提前耗尽。当前没有跨库指导和语义匹配，选择顺序为置信度、创建时间及ID。
- 原生manual源可创建新Markdown修订；PDF/DOCX等仍需修订原件上传。binary_source 建议可由 `revision_create_binary` 建立，`revision_bind_binary` 绑定用户已上传的同库 native 文档并记录观察版本，批准后 `Publish` 校验目标当前版本并原子 finalize；不覆盖源原件。发布先持久意向、租约/CAS，再完整远端对账；未知ACK不得重放创建。最后将supersedes边、旧文档superseded生命周期/Outbox、family投影意向、提案状态及审计同事务提交。`lifecycle.AppendTx`复用原生命周期实现。
- 修订链保留逻辑 `family_id`，M3 的观察 family/current 按原生文档 ID 维护。Host 单写者消费 `family_tag` 并向新旧版本投影同库标签，原生标签读取未知时保留 C-10 拒绝。启动、API、页面与自动验证见 `docs/operations/M4-M5-业务验收.md`。

## T4 来源底座与未知来源拒绝（2026-11-02，接线进行中）

- 用户已批准 `docs/design/M3-T4-Native-Integration-2026-11-01.md` 整批薄点。`extensions/provenance/` 新增持久run/step/input intent/producer/receipt/audit及迁移010；当前M4/M5又新增schema11，版本识别见上节。007/008/009未改，没有迁移真实库。
- worker在现有回环监听上挂载 `/provenance/` 服务端API，要求版本1、强管理凭据、配置scope及运行能力凭据；probe/缺provider返回503。能力由服务端密钥派生，只保存摘要。文档授权与原生整库授权采用显式不同DTO；缺范围不能扩大为整库。
- 既有source-snapshot可选 `view=components-v1&chunk_ids=...`，1–64个精确chunk；完整v1快照/root不变，组件全部字段hash折叠到其leaf。`extensions/lineage/components.go`核验实际字段与当前root；不返回原文，不写原生表。
- 核验意向先持久化，未核验输入不能先结束步骤；unknown不可洗白，全部步骤/producer完成且源集非空才可封存。副本许可每次展开最新T3父依赖，权限依赖不伪称模型实际输入。
- 原生已增加薄HTTP客户端，以及未知shell、memory、skill、目录、网页、文件/缓存、追加/编辑、后台通知拒绝。work保留原授权ID/状态与取消，省略未知详情且不确认未展示通知；图片门卫早于自动VLM。用户附件保留独立原生授权，原件与任务不删除。
- 普通RAG/Agent已按原生授权targets、会话owner及服务端assistant message ID建立run。最终模型调用登记实际编码消息/选项和原始响应分片指纹；Agent工具有独立step，`read_document` 原始字段、`search_knowledge` 正文和受支持的重排文本可向当前原生快照核验。RAG流由实际消费终态收束，取消/异常不能封存；无法封存的已结束运行中止或保持unattributed。
- 查询改写、快速问答重排、无法由原始字段解释的 Agent 重排文本、FAQ、图像、合并变换、格式化 custom metadata 和 listing 的 updated_at 等未适配组成仍不可封存。外部MCP未知服务摘要/工具schema和pin描述在加载进模型前省略，内置知识工具保持原授权与active检查。
- **实际文件写入producer、收集和已封存文件正向读取仍未接通。** 当前文件读取、追加和编辑属于安全拒绝，覆盖写入也不会签发来源。产物收集位于问答调用之外，后续需关联原生消息身份对应的原生产者，不能用新run认领旧文件。真实Core/Host与合成模型联合验证已覆盖实际运行封存、stale及断Host；它不等于真实云模型/文件E2E，T4与M2仍未整体验收；见 `docs/evidence/m3-t4-native-inputs-2026-11-02.md`。

## 补充文档依赖（T3，2026-11-01）

- 生命周期详情的 `SupplementEditor.vue` 提供父文档选择，默认当前知识库，也可切换到已授权的其他知识库；原生 GET/PUT `/api/v1/knowledge-bases/:id/lifecycle/documents/:document_id/supplements` 只做 JWT/读写权限、父子归属和 DTO 转发，`parent_knowledge_base_ids` 与 `parents` 并行，actor 由登录上下文生成。Host 管理凭据不进入浏览器。
- `extensions/lineage/supplements.go` 将声明、current revision、父版本、critical supplements edge/linkage、audit/receipt 同事务提交。0 个父文档撤销，最多 8 个；支持同库与跨库父件，禁止自依赖/重复/环，深度最多10/唯一节点最多64。声明关联独立版本族，不自动变成supersedes。
- `extensions/dependencies/` 统一读取父级状态、日期和当前观察版本；检索每次使用真实Core快照重新核验，最后DB快照重查，未核验来源或并发扩大闭包拒绝。父失效/过期/版本变化拒绝子检索，后台将pending/scheduled/active子文档转stale，不自动复活。
- 父review_due仅形成继承提醒，不改子日期/标签/状态。schema9新增review subject并保留旧提醒，支持没有自身标注的子文档；T4进一步增加schema10，当前版本识别见上节。每日来源刷新任务与Host同生命周期join；初次local ready不依赖Core。
- 007/008保持不变。真实副本完整源集封存和生成中撤销未由T3完成；验收、重编译及隔离E2E证据见 `docs/evidence/m2-supplements-2026-11-01.md`。

## 生命周期管理界面（M2）

- 原生导航 `/platform/lifecycle` 提供库切换、状态与分页、日期、事件时间线、待复核和库级默认规则。页面在 `frontend/src/views/lifecycle/`，请求封装在 `frontend/src/api/lifecycle.ts`。
- 原生 `/api/v1/knowledge-bases/:id/lifecycle` 的JWT接口只授权、核对文档归属并转发；`extensions/management/` 承担查询与配置。统一启动器生成服务端 `AGENTRAG_MANAGEMENT_KEY` 并传给Core/Host；分开启动需两端相同、至少32字节值，浏览器不持有。
- 日期UTC传输，revision CAS保存；规则正文与本库编辑版本同事务读取。默认规则只影响后续初始化。未定义的active未来排期、scheduled清空生效时间安全拒绝；不提供直接状态写入或失效态复活入口。
- 前端shell行为测试在Windows使用Git for Windows的POSIX shell，由测试辅助器从Git安装位置解析；其他平台使用本机shell。辅助器仅用于测试，不进入应用运行路径。

## 本机启动入口（2026-10-31）

- 运维入口：`docs/operations/AgentRAG-启动与运维指南.md`；WSL仓库根执行`bash start-all.sh`。脚本管理Core+Host，Windows MinerU和模型服务单独启动。
- 扩展默认独立库为仓库根`data/agentrag_ext.db`，原生仍使用`data/weknora.db`。相对路径受支持并规范化；Native/混合库继续拒绝接管。无迁移历史的完整已发布DDL前缀，经严格结构比对与FK检查后事务补齐历史；不一致时保留原库并拒绝认领。2026-11-07 P1 本机生产库已迁移到 WSL ext4 `/home/ybochuan/.local/share/agentrag/weknora.db` 与 `agentrag_ext.db`，由 `data/agentrag-launcher.json` 的 `DB_PATH`/`AGENTRAG_EXT_DB` 指向；迁移前备份在 `data/backups/p1-20261107-143930/`。实测 `/mnt/d` 9p 下简单查询约 200–700ms、知识库列表约 4.0s；ext4 下 knowledge_bases P50 4.2ms、knowledge_list P50 9.2ms、Host Overview P50 7.8ms。
- Host worker的`/health`与`/readyz`表示本地DB/服务和首次生命周期扫描就绪，JSON`status=ready, scope=local`；它不依赖Core在线。`/bridge/healthz`仍只证明HTTP存活。一键脚本先等待本地就绪再启动Core，并随后校验原生机器凭证。
- 私有启动配置默认`data/agentrag-launcher.json`；官方登录仅用于首次签发指定KB机器凭据，不保存密码。环境变量优先于已保存配置和默认值。默认私有运行数据由`data/.gitignore`排除。
- WSL网络模式（2026-11-04实测，2026-11-07更新）：当前 `.wslconfig` 为 `networkingMode=mirrored`、`autoProxy=false`、`dnsTunneling=false`；Windows build 26340 / WSL 3.0.3.0 下 mirrored 正常（`eth1`、默认路由、`/etc/resolv.conf` 可用）。旧 WSL 2.7.13.0 配 `mirrored` 会以 `CreateInstance/CreateVm/ConfigureNetworking/0x8007054f` 失败并回退 `networkingMode=none`（只剩回环、无默认路由），升级 WSL 3.0.3.0 后已解决。NAT 下 `eth0` 取得 `172.26.x.x`、默认路由与 DNS 正常，但 WSL→Windows `127.0.0.1` 不再直通，跨侧调用需走网关或由 Host 绑定相应地址。另需注意 WSL 默认发行版是 `docker-desktop`（无 bash/curl），操作 `Ubuntu` 时必须显式指定发行版；Go 装在 `/usr/local/go/bin`，不在默认 PATH。
- Clash fake-ip 与 Go 测试（2026-11-04实测）：Clash Verge（`verge-mihomo`）的 `enhanced-mode: fake-ip` 把公网域名解析到 `198.18.0.0/15`，原生 SSRF 策略按保留段拒绝该地址，使 `internal/utils`、`internal/datasource`、`internal/models/{embedding,parity}` 等测试失败，报 `resolves to restricted IP 198.18.x`。已在当前订阅的 Merge 叠加层 `profiles/mKJaW3r8NwZE.yaml` 写入 `fake-ip-filter` 与配套 `nameserver-policy`（只放行 3 个测试域名与 85 个厂商端点，未全局关闭 fake-ip；未放行域名如 `www.qq.com` 仍返回 `198.18.x`）。`nameserver-policy` 必需：只加 `fake-ip-filter` 时解析走代理链路每次 2–4 秒，Go 解析器超时会报 `DNS resolution failed`，指定 `223.5.5.5/119.29.29.29` 直连后降到约 30ms。订阅文件本身不改（每日自动更新会覆盖），只改 Merge 叠加层。
- Windows侧本地模型运行时（2026-11-01）：`data/bin/`已放置llama-server `0.2.0-dev (build 10709)`及其13个依赖文件（含必需的`mtmd.dll`，缺失时进程静默`exit 127`）；`data/models/`已放置`Qwen3-Embedding-4B-Q6_K.gguf`与`qwen3-reranker-0.6b-q8_0.gguf`。两者均由`data/.gitignore`排除。实测embedding 7秒就绪、输出2560维向量，rerank 4秒就绪、`/v1/rerank`判别正确。
- Windows侧本地模型运行时已升级（2026-11-16）：`data/bin/` 的 llama-server 更新为 `1.0.0-dev (build 12431, commit a946eb541)`（上游 b12431，Windows x64 CUDA 12.4），从 GitHub release 的 `llama-b12431-bin-win-cuda-12.4-x64.zip` 全量替换 53 个文件；CUDA 运行时 3 个 DLL 与旧版逐字节相同，未改动。旧 b10709 的 10 个文件保留在 `data/backups/llama-b10709-20261116-1821/`。embedding/rerank 已通过 supervisor 以原规格（GPU 99 层）重启，按需 probe 均为 `loopback`，embedding 输出 2560 维；Core 18880、Host 8090 的 health/readyz、supervisor 8092 均健康。上游 `v1.0.0` 指针的 `nightly-tag.txt` 曾滞后到 b12359，实际最新版以 releases 列表为准。
- 模型进程管理器 P1（2026-11-01）：`extensions/modelsupervisor/` + `extensions/cmd/model-supervisor/`，独立进程监听`127.0.0.1:8092`，强制鉴权与回环绑定；Windows Job Object 保证 supervisor 退出即清理子进程；`/extensions/models/probe` 是唯一能回答「该地址从 WSL 侧是否真的可达」的接口（`loopback`/`unverified` 两态，`embedding_dim` 来自真实向量请求）。`MODEL_SUPERVISOR_WSL_DISTRO` 必须显式指定，本机默认发行版是 `docker-desktop` 无 `curl`。尚未接入 `start-all.sh`。证据见 `docs/evidence/model-supervisor-p1-2026-11-01.md`。
- supervisor 必须运行在 **Windows 侧**（2026-11-04）：`data/bin/llama-server.exe` 是 Windows 程序，在 WSL 里起 Linux 版 supervisor 会把 `/mnt/d/…` 模型路径交给 Windows 子进程，必然 `failed to open GGUF file`；`launch` 现在按二进制头拒绝跨 OS 运行时。控制台状态每 5 秒重读 `/list`（探活仍按需），避免进程已退出而卡片仍显示「运行中」。
- 模型进程管理器 P2 控制台（2026-11-01）：`frontend/src/views/model-supervisor/`，入口 `/platform/model-supervisor`；卡片每次刷新都调 `GET /extensions/models/{id}/probe`（`/list` 的 `reachability` 是启动快照，不能直接渲染）；前端用 `frontend/src/api/modelSupervisor.ts` 的裸 `fetch`，**不复用 `@/utils/request`**（那条链路会加 `/api/v1` 前缀、带 Core JWT、打到 Core）；supervisor 增加 CORS 允许列表 `MODEL_SUPERVISOR_ALLOWED_ORIGINS`（默认 `127.0.0.1:18880`/`localhost:18880`），预检在鉴权之前处理。证据见 `docs/evidence/model-supervisor-p2-2026-11-01.md`。
- 模型进程管理器任务类型与模型目录（2026-11-01）：支持 `embedding`/`rerank`/`chat` 三类，默认端口 8081/8082/8083，与 Core `models.parameters` 已存地址对齐；`chat` 不带模式开关（传未知 flag 会让 llama-server 启动即退出）并自动追加 `--jinja`，探测走 `/v1/chat/completions` 且超时 45s（其余 3s）。`GET /extensions/models/catalog` 扫描 `data/models/` 的 `.gguf` 供控制台下拉选择；模型目录缺失只出 `note` 不算错误。显存防呆只对开启 GPU 的实例生效，`use_gpu:false` 不会被 428 拦下。
- 模型进程管理器 GPU 层数（2026-11-01）：`Spec.GPULayers *int`（`gpu_layers`）对应 llama-server `-ngl`，由 `Spec.GPULayerCount()` 统一解析（显式值 > `use_gpu:false`=0 > 默认 99），`/list` 回传解析后的真实值；`use_gpu:false` 配 `gpu_layers>0` 直接拒绝，`-ngl` 属受保护参数不能经 `extra_args` 覆盖。控制台提供「使用 GPU」复选框与层数输入（留空=全部）。实测 `-ngl 30` 部分卸载仍返回 2560 维向量。
- 模型进程管理器运行期加固（2026-11-01）：受保护参数表补齐 `-c/--ctx-size`、`-t/--threads`（规则是「代管的全部参数」而非「记住的几个」）；启动前做端口绑定探测，冲突返回 `409 port_in_use` 且不留下半成品实例；启动失败的 `last_error` 附 stderr 末三行；`Address` 不再携带可达性（地址是 spec 的纯函数，缓存在实例上会在重启后变成空串），可达性移入带 `checked_at` 的 `Health`，由每 30s 的后台巡检写入（`MODEL_SUPERVISOR_SWEEP_INTERVAL`，0 关闭），巡检只汇报健康、绝不改状态；探测超时按任务区分（chat 45s / embedding 20s / rerank 3s），embedding 的 20s 来自实测冷启动 `12.27s → 4.98s → 0.10s`。证据见 `docs/evidence/model-supervisor-p2-2026-11-01.md` 第 8 节。

本文件保存稳定项目事实与已核实的源码位置。强制规则见 `AGENTS.md`，任务及其生命周期见 `TASK_BACKLOG.md`。

## 项目目标与架构依据

当前模型来源治理补充（2026-11-01）：普通RAG的最终上下文及空检索文档描述、Agent search/read/list/schema/analysis和原生MCP文档列表已使用现有Bridge进行active许可校验；Agent检索先过滤再重排。KB聚合description/profile/recent-doc摘要不自动进入模型上下文，原生存储和UI保留。历史答案/压缩/恢复、旧答案文档亲和标题、页面快照、Wiki/图谱混合读取、SQL/会话查询、通用操作与不透明外部MCP结果在M2暂时拒绝或省略，等待完整来源链。普通REST管理、已签资源及显式复制副本属于独立边界。详情见 `docs/design/M2-Governance-Leak-Closure-2026-11-01.md`；旧批次“Agent未治理”的描述保留为历史记录。

AgentRAG 基于 WeKnora v0.9.0，目标运行形态是 WeKnora Lite：单空间、多知识库、单二进制核心、本地 SQLite（FTS5 + sqlite-vec）和内存任务执行器。当前仓库保留完整上游源码，包含标准版、Lite、桌面及其他客户端；“目标为 Lite”不表示仓库只有 Lite。

架构来源：`docs/design/AgentRAG 技术方案 v1.0 — Frozen Architecture.md`，状态为 FROZEN。该文档描述目标架构，不等同于已经实现的功能。

目标能力包括文档生命周期、版本族及血缘 DAG、规范性／语义关联、MinerU 分路解析、反馈指导与修订发布、库级治理、mDNS 发现和可视化。

WeKnora 核心通过四类本机 HTTP Hook 与独立 Extension Host 交换公开 DTO：`before_retrieve`、`after_retrieve`、`before_generate`、`ingest_lifecycle_event`。两侧分别构建、分别运行；根 module 不依赖扩展 module，扩展不引用 WeKnora 内部类型。

`ingest_lifecycle_event` 首批接入原生 `completed`、`failed` 终态。Core 在原生提交成功后通过有界内存队列投递，worker Host 以 `ext_ingest_events` 独立保存原始事件。新事件唤醒对账。对账读取并核实 Core 当前状态后执行生命周期规则，仍以周期扫描兜底未送达的事件。接线范围和验证见 [入库终态 Hook](docs/evidence/ingest-lifecycle-hook-2026-11-29.md)。

## 上游基线

| 项 | 已核实值 |
|---|---|
| 基线记录 | `BASELINE.txt` |
| 上游仓库 | `https://github.com/Tencent/WeKnora` |
| 上游 tag / VERSION | `v0.9.0` / `0.9.0` |
| 基线提交 | `f17ee8a8da901bd658a4cb25f40b5fd41adbfdd7` |
| M0已提交基点 | `d1c62cd900f76823b7a9fca0279a97426682e25a`；2026-10-30用户确认验收，M1从此继续 |
| fork | `https://github.com/ybochuan/LanRAG-Next` |
| 基线记录分支 | `baseline/v0.9.0` |
| 基线冻结日期 | 2026-10-29 |

基线定位信息来自现有 `BASELINE.txt` 与 Git tag/commit 的交叉核对。

## 技术栈与模块

| 部分 | 技术／入口 |
|---|---|
| 上游后端 | Go，module `github.com/Tencent/WeKnora`，`go.mod` 声明 `go 1.26.0`；Gin、GORM、dig；入口 `cmd/server/` |
| Lite 存储／检索 | SQLite、FTS5、sqlite-vec；原生部分需要 CGO 和 C 编译器；Lite 构建 tag 为 `sqlite_fts5` |
| 任务执行 | 标准部署有 Asynq/Redis；Lite 使用 `internal/router/sync_task.go` 的内存执行器，包含重试和最终失败回调 |
| 前端 | Vue 3、TypeScript、Vite、Pinia、TDesign；`frontend/package.json`；上游前端 CI 使用 Node.js 24 和 npm |
| 文档处理 | `internal/infrastructure/docparser/`、Go chunker、可选 `docreader/`；包含 builtin、MinerU 等适配实现 |
| Agent／LLM | `internal/agent/`、`internal/models/`、`internal/modelcontext/`；原生 MCP 服务在 `internal/mcp/` |
| 独立扩展 | Go，module `github.com/ybochuan/LanRAG-Next/extensions`，声明 `go 1.26.0`；标准库HTTP、纯Go SQLite驱动 `modernc.org/sqlite v1.61.0`；独立进程入口 `extensions/cmd/extension-host/` |

## 目录职责

| 目录／文件 | 职责 |
|---|---|
| `cmd/server/`、`cmd/desktop/` | 上游服务和桌面入口 |
| `internal/router/`、`internal/handler/` | 路由、HTTP 处理、任务注册及执行入口 |
| `internal/application/service/` | 上游业务服务、问答编排、知识入库与后处理 |
| `internal/application/service/chat_pipeline/` | 普通 RAG 的检索、重排、合并、Top-K、提示拼接和生成插件；包名 `chatpipeline` |
| `internal/extensionbridge/client.go`、`response.go` | 原生薄HTTP客户端：固定回环、500ms、1MiB响应上限、严格身份/集合分割验证；非200/传输/坏响应fail-closed，返回允许集/排除集/deny_all |
| `internal/application/repository/` | 上游数据库仓储和检索仓储 |
| `internal/agent/`、`internal/agent/tools/` | Agent 推理循环与工具实现 |
| `internal/infrastructure/`、`internal/models/`、`internal/types/` | 解析等基础设施、模型适配、内部类型与接口 |
| `frontend/`、`web/` | 前端源码及后端嵌入用 Web 资源 |
| `config/`、`migrations/`、`scripts/` | 上游配置、数据库迁移与构建／运维脚本 |
| `docreader/`、`client/`、`cli/`、`mcp-server/` | 文档读取组件、SDK、CLI 和 MCP 相关组件；部分有独立依赖清单 |
| `docs/design/` | AgentRAG 冻结架构来源 |
| `extensions/lifecycle/events.go` | 独立生命周期事件 DTO，包含身份、作用域、状态转换、原因、时间和来源阶段／尝试信息 |
| `extensions/lifecycle/store.go` | event/current/outbox原子追加、身份冲突拒绝、当前状态及有序事件读取；保留M0低层接口，M2使用同事务guard |
| `extensions/lifecycle/machine.go`、`rules.go`、`stale.go`、`automation.go` | M2内核及自动迁移：标注日期、KB规则/CAS/幂等回执、两类stale；completed Observer与启动补扫/24h定时已接；复核期限变更同事务关闭旧告警 |
| `extensions/store/migrations/004_lifecycle_policy.sql` | 扩展schema4：ext_lifecycle_rules、ext_document_annotations、ext_lifecycle_decisions；标注effective_from/effective_until/review_due为UTC，未配置截止时间默认永久有效 |
| `extensions/review/`、`extensions/store/migrations/005_review_alerts.sql` | schema5复核告警：scope/期限去重、generation重开、同事务Outbox、当前标注复查、本地固定日志；不改变生命周期 |
| `extensions/provenance/`、`extensions/store/migrations/006_copy_provenance.sql` | schema6同步来源账本：不可变源版本/副本清单、CAS当前指针、继承源集、幂等回执及同事务审计；库内读决策逐次检查版本、active、日期和祖先清单。独立于异步derived_from，不是完整M3版本族/DAG |
| `internal/handler/extension_source_snapshot.go` | 原生授权后的只读事务指纹接口，`GET /api/v1/knowledge-bases/:id/knowledge/:document_id/source-snapshot`；completed/ready、完整live chunks、scope/容量/500ms约束；只返回hash，不创建原生版本或修改表 |
| `extensions/lineage/`、`extensions/store/migrations/008_lineage_sources.sql` | 可信原生快照读取、不可变已观察版本/family、当前头、证据/审计；采集至登记在共享写事务内串行。provenance和version-ancestry分边查询，普通编辑不自动supersede；不等于完整M3发布/关键边治理 |
| `extensions/store/lifecycle_current.go`、`007_lifecycle_current_consistency.sql` | 007守卫后续写入；共享读取守卫另核对current与最新事件、区分真新文档与有历史缺投影。损坏旧行拒绝自动初始化，不静默修复事实 |
| `extensions/cmd/review-alerts/`、`extensions/store/read_only.go` | 显式tenant/KB的本地JSON收件箱查询，现有ext库mode=ro/query_only，无建库或迁移；属于本地操作员工具而非多用户鉴权API |
| `extensions/store/migrations/007_lifecycle_current_consistency.sql` | schema7生命周期一致性守卫：`ext_lifecycle_current.state` 必须等于 `last_event_id` 所指事件的 `to_state`，且 `last_event_id` 必须是该文档最新的已提交事件；INSERT/UPDATE各两条触发器，同时堵住「直接改投影而不写事件」和「回指旧事件让投影落后于日志」两条旁路；缺失事件仍由外键拒绝；不回溯修复既有不一致行。守卫按代码而非数据对待：每次可写打开都 `DROP TRIGGER IF EXISTS` 后重建，已停在 schema7 的库同样换上新触发器体，因此这次修订不新增版本号 |
| `extensions/store/` | 独立SQLite、连接级配置、BEGIN IMMEDIATE单写者、只读连接池和嵌入式ext迁移 |
| `extensions/outbox/` | 因果投影队列、带token租约、失败退避/dead/人工重试、队列统计与Worker |
| `extensions/integration/` | 临时子进程退出后的真实SQLite恢复测试；不是上游端到端测试 |
| `extensions/bridge/server.go` | 标准库 HTTP 服务构造；健康探针 |
| `extensions/bridge/protocol.go` | Bridge major version 校验与固定错误响应 |
| `extensions/contract/retrieval.go`、`contracts/bridge/v1/` | 检索前公开DTO、严格JSON解码与共享样例；原生仅发送请求及检查HTTP状态，未消费策略收窄结果 |
| `extensions/bridge/retrieve.go`、`extensions/retrieval/policy.go` | worker按固定tenant/KB查生命周期DB，仅active保留，非active/缺失排除；构造器仍保留历史M0透传组件，但生产Host不再挂载它 |
| `extensions/weknora/client.go` | 绑定单一origin/tenant的公共HTTP客户端，API key在header、拒绝重定向、5秒请求超时和4MiB响应上限 |
| `extensions/ingest/reconcile.go`、`http_source.go`、`observer.go` | 周期完整分页校验、原生公共API列表适配和独立持久观察；不推断删除/中间事件，不写治理active |
| `extensions/taggov/writer.go`、`http_store.go` | 扩展共享标签单写者，原生公开GET/PUT适配，完整read/merge/replace/verify；null标签读取拒绝覆盖 |
| `extensions/taggov/mapping.go`、`projector.go` | 按tenant/KB持久映射原生tag ID；队列内读取当前治理truth，Outbox驱动投影，失败单独持久记录 |
| `extensions/retrieval/exclusions.go` | 从已枚举的授权文档中减去 excluded_document_ids，空结果显式 DenyAll |
| `extensions/parser/router.go` | 纯决策；PDF按用户最新规则有文本即flash/txt、全纯图才basic/ocr、其余拒绝；图片保留原四档信号规则，不改原生引擎/M0门卫 |
| `extensions/parser/preflight.go` | pdfcpu v0.16.4纯Go读取真实PDF对象/内容流；统计页数、结构文本层/纯图页，检查实际文本显示与ActualText，未解析结构树/inline等不授予OCR许可；不是完整Unicode/乱码或质量检测 |
| `extensions/parser/scope.go`、`mineru_proxy.go`、`mineru_upload.go`、`mineru_jobs.go` | scope V1代理；冷/热源字节证明与PDF预检、有效策略先于同进程去重；NativeHandler按可信doc身份创建隔离实例，不提供持久重启恢复 |
| `internal/infrastructure/docparser/parser_proxy.go` | 已授权PDF转发薄客户端；环境配置origin、独立共享key、每一V1请求及取消携带tenant/KB/doc/version；复用原生readV1结果转换，不回退 |
| `extensions/parser/native.go` | 可选Host接收端`/parser/native/v1/`；Bearer/Header及显式tenant/KB校验、每doc独立scope、PDF预检与结果ZIP归档；原生核心身份是信任源 |
| `extensions/parser/artifacts.go` | 可选显式根目录文件归档；可信进程内BindDocument后保存原始middle.json及格式/schema/MinerU/归属/hash清单，原子发布目录、冲突拒绝；无产物SQL表/事务或崩溃恢复 |
| `extensions/host/config.go`、`runtime.go`、`projections.go` | probe/worker配置验证；固定回环、独立DB、对账/生命周期/复核扫描；Outbox显式分流标签/复核告警，未知类型拒绝；唯一标签Writer及任务join |
| `extensions/README.md`、`.env.example` | Host运行说明和环境变量示例；程序只读取进程环境，不自动加载.env文件 |
| `extensions/scripts/`、`.github/workflows/extensions.yml` | 独立模块边界检查及其回归测试、扩展专用CI；开发检查需要Python 3.11+，Python不参与Host运行 |
| `extensions/scripts/e2e-test.sh`、`e2e_test.py` | WSL/Linux真实核心与真实Host E2E；只读备份源DB，在隔离副本经原生API认证/建测试资源，使用本地模型夹具，核对SSE和关联日志 |
| `extensions/cmd/extension-host/main.go` | Extension Host 启动入口 |
| `AGENTS.md` | 可执行工作规则 |
| `TASK_BACKLOG.md` | 已知待办的期望结果、依据与重审条件 |

## 运行与构建方式

来源账本信任边界：`lineage.Authority`可通过固定Core origin/限定KB机器凭据实时核验原生当前快照，再在最终扩展view核对权威头；ObservationSequence仅为扩展已观察顺序，schema6旧native_sequence物理列保留。没有完整运行封存适配时不产生ready；模型自报complete无权签署。`CheckRead`不替代原生权限校验，先核对绑定再访问来源；幂等回执不是当前读取许可。当前没有Host副本路由、完整run来源封存或原生副本门卫，现有资源/文件/记忆的运行行为不会因新增库代码自动受控。

- Extension Host：在 `extensions/` 执行 `go run -mod=readonly ./cmd/extension-host`，仅监听 `127.0.0.1:8090`。默认probe不打开DB或调用上游；显式worker模式要求独立DB路径、API origin/key、tenant及非空KB列表，启动周期对账和限定范围的Outbox。完整变量及默认值见 `extensions/README.md`。
- `GET /bridge/healthz`、`GET /healthz`返回200，仅表示存活。probe检索业务503；worker在数据库可用时按scope策略返回允许/排除/deny_all，错误或DB故障拒绝；`GET /readyz`及其余三个业务Hook仍503。
- Host先校验配置并占用固定端口，再初始化持久组件；端口占用不启动DB或投影。Interrupt/SIGTERM取消后台工作，HTTP排空后等待任务和Writer退出，再关闭DB；ShutdownTimeout只限定HTTP排空，不强制放弃事务。
- 扩展独立检查：在 `extensions/` 执行 `go build -mod=readonly ./...`、`go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`。根 module 的 `./...` 不遍历这个嵌套 module。
- 上游标准后端：`Makefile` 的 `make build` 构建 `./cmd/server`；`make dev-start`、`make dev-app`、`make dev-frontend` 是开发脚本入口，需要 Bash/make 和对应基础设施。
- 上游 Lite：`.env.lite.example` 描述 `DB_DRIVER=sqlite`、`RETRIEVE_DRIVER=sqlite`、本地文件和内存流管理。`make build-lite` 会先构建前端、更新 `web/`，再以 CGO 和 `sqlite_fts5` 构建；`make run-lite` 加载本地 `.env.lite` 后运行。该环境文件与真实凭据由本地运行环境提供。
- 上游 Docker：根目录 `docker-compose.yml`，README 中的 `docker compose up -d` 是标准部署入口；上游默认后端端口为 8080，与 Extension Host 的 8090 分开。
- 前端：在 `frontend/` 使用 `npm ci`、`npm run dev`；验证脚本为 `npm test`、`npm run type-check`、`npm run build`。

## 四类 Hook 的基线源码映射

以下是对 `f17ee8a` 的只读扫描结果，描述可注入的现有调用点，未修改上游。行号仅适用于该基线；方法名前的接收者区分同名函数。

| Hook 类型 | 文件相对路径 | 函数名／方法名 | 大致行号 | 所在包名 |
|---|---|---|---|---|
| before_retrieve：普通 RAG | `internal/application/service/chat_pipeline/search_parallel.go` | `(*PluginSearchParallel).OnEvent` | 90–120；分发检索任务前 | `chatpipeline` |
| before_retrieve：Agent | `internal/agent/tools/search_knowledge.go` | `(*SearchKnowledgeTool).Execute` | 189–256；`concurrentSearchByTargets` 前 | `tools` |
| after_retrieve：Rerank | `internal/application/service/chat_pipeline/rerank.go` | `(*PluginRerank).OnEvent` | 122–180 | `chatpipeline` |
| after_retrieve：普通 RAG 最终 Top-K | `internal/application/service/chat_pipeline/filter_top_k.go` | `(*PluginFilterTopK).OnEvent` | 60–77；截断后 `next()` 前 | `chatpipeline` |
| after_retrieve：Agent | `internal/agent/tools/search_knowledge.go` | `(*SearchKnowledgeTool).Execute` | 308–347；结果集完成至返回前 | `tools` |
| before_generate：普通 RAG 上下文完成 | `internal/application/service/chat_pipeline/into_chat_message.go` | `(*PluginIntoChatMessage).OnEvent` | 185–220 | `chatpipeline` |
| before_generate：普通 RAG 流式调用 | `internal/application/service/chat_pipeline/chat_completion_stream.go` | `(*PluginChatCompletionStream).OnEvent` | 73–101；`ChatStream` 前 | `chatpipeline` |
| before_generate：Agent 每轮入口 | `internal/agent/engine.go` | `(*AgentEngine).runReActIteration` | 942–959 | `agent` |
| before_generate：Agent 实际流式调用 | `internal/agent/think.go` | `(*AgentEngine).streamLLMToEventBus` | 60–70；编码／`ChatStream` 边界 | `agent` |
| ingest_lifecycle_event：任务入口 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).ProcessDocument` | 3754–3892 | `service` |
| ingest_lifecycle_event：解析完成 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).convert` | 4418–4457 | `service` |
| ingest_lifecycle_event：分块完成 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).ProcessDocument` | 4243–4287 | `service` |
| ingest_lifecycle_event：分块持久化 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).processChunks` | 690–709 | `service` |
| ingest_lifecycle_event：索引完成／失败 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).processChunks` | 786–832 | `service` |
| ingest_lifecycle_event：异步最终完成 | `internal/application/repository/knowledge.go` | `(*knowledgeRepository).FinalizeSubtask` / `finalizeSubtask`；`(*knowledgeRepository).CompleteProcessingWithoutSubtasks` | 679–750；786–798 | `repository` |
| ingest_lifecycle_event：解析失败／重试 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).convert`；`(*knowledgeService).failKnowledge` | 4423–4443；4534–4554 | `service` |
| ingest_lifecycle_event：解析超时 | `internal/application/service/knowledge_process.go` | `(*knowledgeService).callDocReaderWithTimeout` | 4468–4493 | `service` |
| ingest_lifecycle_event：Lite 异常／重试耗尽 | `internal/router/sync_task.go` | `(*SyncTaskExecutor).Enqueue` | 172–212 | `router` |
| ingest_lifecycle_event：终态失败回调 | `internal/router/task.go` | `newDeadLetterKnowledgeFailer` | 387–450 | `router` |
| ingest_lifecycle_event：停滞恢复 | `internal/application/service/knowledge_housekeeping.go` | `(*HousekeepingService).recoverStalled` | 471–507 | `service` |

调用链上的重要事实：

- 普通 RAG 的编排见 `internal/application/service/session_knowledge_qa.go:221–233`：`CHUNK_SEARCH_PARALLEL → CHUNK_RERANK → CHUNK_MERGE → FILTER_TOP_K → INTO_CHAT_MESSAGE → CHAT_COMPLETION_STREAM`，另有按配置插入的节点和直接聊天分支。
- RAG 的 before_retrieve 位置在 `search_parallel.go` 意图跳过判断之后、克隆检索上下文及启动并发任务之前，才能同时约束 chunk/entity 两路。实际拒绝返回路径需在后续接入时核实，不能假设错误会自动阻止其他降级路径。
- Agent 检索先验证库作用域，再并发查询、Rerank、MMR、去重和 limit；`search_knowledge.go:332` 将最终结果格式化为 ToolResult，347 行返回给上层观察流程。after_retrieve 元数据增强适合在 332 行前处理，使输出与结构化数据一致。
- Agent 每轮经 `callLLMWithRetry`（`think.go:569`）清理消息、重试与流式调用；`streamLLMToEventBus` 是实际请求边界。业务指导注入需按会话／轮次去重，不能每次传输重试重复追加。
- 索引成功不等于整个摄取完成。`processChunks` 的 `finalizeIndexedKnowledgeState`（263–288、884–895）对没有文本／多模态后续工作的分支可直接完成；其余由 `KnowledgePostProcessService.Handle`（`knowledge_post_process.go:303–336`）进入无子任务完成或 `finalizing`，再由仓储原子计数晋升到 `completed`。
- `knowledge.go:313–358` 的阶段辅助函数及 `knowledge_span_tracker.go` 是 best-effort 进度追踪，不能替代不可丢失的 Bridge 事件投递。Lite 异常重试、最终失败回调和 housekeeping 的数据库更新也是单独的摄取信号来源。

## 当前骨架的能力边界

扩展模块包含事件DTO、协议端点、周期对账、标签单写者、文档排除计算、SQLite生命周期/Outbox，以及原生公共API适配和持久Observer/标签Handler组件。Host在worker模式初始化数据库并运行对账与投影，各KB共用唯一标签Writer，Outbox仅认领配置tenant/KB内的任务。RAG原生HTTP门卫与Host默认Pass-Through已接通并通过真实核心WSL E2E；对账/标签适配主要依据独立数据库和原生格式HTTP fixture，不能以本次E2E代替全部业务部署证明。复杂治理/策略响应消费、其他Hook及MCP仍属后续。

`PluginSearchParallel.OnEvent`保留无需检索skip，并发chunk/entity前调用Bridge；坏响应/断网打印固定失败日志并返回bridge_before_retrieve_failed。合法deny_all清空结果并返回ErrSearchNothing；否则合并结果后减排除集，并将普通文档限制在返回允许集内，WebSearch结果保留。本次普通RAG路径已消费策略；Agent等其他入口不据此宣称受控。

原生认证与RBAC分开：关闭tenant RBAC不会关闭Auth；API需要Bearer JWT或有效X-API-Key。`/api/v1/auth/auto-setup`要求Lite edition及桌面专用token，普通CLI无匿名管理员入口。前端静态资源只在Lite edition或显式WEKNORA_WEB_DIR时挂载；二进制文件名不决定edition。显式ENV_FILE可加载已有配置，程序不把任意.env自动当作Lite配置。

Host对版本合法的检索前请求仅记录固定`bridge_before_retrieve_received`，不记录请求内容或凭据。runtime通过NewServerWithServices接入NewPassThroughRetrieveHandler，probe与worker均启用；原生权限仍由核心执行。单独调用未配置Services的NewServer仍拒绝业务，避免把库构造器当作默认放行策略。

四个POST端点均要求协议版本1：缺失／不支持／多值版本返回400；未配置的业务仍503。Host仅默认配置before-retrieve，不提前确认摄取成功或宣称生成前/检索后增强已就绪。

库调用方仍可通过NewRetrieveHandler配置固定scope策略。该模式保留allowlist、集合收窄及200+deny_all语义，未来消费者须解释结果。M0 Host默认透传保留非空原请求候选，不新增排除；因原生门卫只检查状态码，空候选直接403。两者共用严格字段/版本/1MiB/10000文档/5秒读取校验；省略/null文档范围不接受，whole-KB候选枚举和复杂范围转换仍按C-09后续实施。

持久层使用独立 `agentrag_ext.db`；`store.Open`拒绝含非ext用户表的已有数据库。writer连接使用WAL、synchronous=NORMAL、busy_timeout=5000、foreign_keys=ON、cache_size=-64000、wal_autocheckpoint=1000；每个reader物理连接单独配置并以mode=ro/query_only运行。事务取消后需要时重新预留writer连接，业务回调不会自动重放。

扩展schema v2增加`ext_ingest_observations/current`、`ext_kb_tag_mapping`和`ext_tag_sync_failures`；v1升级保持既有表数据。重复对账快照只刷新last_seen，源时间较旧拒绝覆盖、同时间不同parse_status报告冲突；source更新时间保留纳秒UTC。观察与生命周期事实分开存储。

生命周期存储只校验身份、scope及from_state，不把解析状态转换为治理active。event/current/outbox在一次提交中落库；current的last_event_id同时受存在性及tenant/KB/document组合FK约束。Outbox按因果事实去重并至少投递一次，租约token约束本地确认；实际投影Handler仍需幂等并以当前truth收敛，数据库租约不能约束远端HTTP副作用的先后顺序。

原生知识列表的分页位于顶层；标签列表的分页和数组位于`data`内。API key通过`X-API-Key`，执行租户通过`X-Tenant-ID`；公共API仍执行原生权限。规范gov标签需要预先在各KB通过原生UI/API创建，扩展不自动创建。跨页数据不是原子快照；回读校验不能替代跨系统CAS。

**C-10 历史基线限制：** M0 的原生详情对标签查询使用尽力填充，`tags:null` 或缺失表示未知。Host 继续拒绝以未知标签集合执行全量替换。v2.1 P0 已对独立标签 ID 路由验证严格错误传播，详见[标签投影盘点与 C-10 证据](docs/evidence/tag-projection-consumer-inventory.md)。

## 已确认的 M0 实施取舍

用户在2026-10-29确认：

- 接受Lite内存队列的弱点，M0不修改原生数据库；通过周期对账补当前状态，不宣称完整恢复所有历史阶段。
- 扩展发起的标签投影经单一队列串行；该队列不约束原生UI/自动标签写入，跨系统并发覆盖仍是已知限制。
- Agent先做检索排除过滤，直接读、旧handle、图谱等完整治理留待后续机制；不能宣称覆盖所有工具。
- 独立解析代理放到后续阶段，不混入M0。

2026-10-30后续决定覆盖实施顺序：M0先采用原生HTTP门卫与默认Pass-Through，暂不启用复杂治理排除；前述过滤目标保留后续，不声称active、Agent直接读或图谱门禁已实现。当前默认透传要求显式非空文档范围，不能把未知/空范围当作whole-KB许可。

基线没有公开的 `excluded_document_ids` 搜索参数。底层 `internal/types/retriever.go:58` 虽有 ExcludeKnowledgeIDs，但 `internal/types/search.go` 的 SearchParams 未贯通，SQLite `repository.go:877–908` 也未应用该列表。扩展计算必须由薄适配变成显式文档范围/结果排除；空范围不能变成整库。具体差异、验证和残余风险见 `docs/design/M0-Change-Map-2026-10-29.md`。

## M1解析接入依据

用户指定复用本机`D:/mineru-venv`，实测包版本MinerU4.0.1，含pypdf/pypdfium2；这是已核实的本机环境，不是仓库自动安装依赖，也不证明所有档位模型ready。原生自建MinerUReader使用Uploads/Jobs；经用户授权，PDF文件在设置`AGENTRAG_PARSER_PROXY_ADDR`时由convert入口的薄客户端转到Host，保留原生响应转换与分块/索引流程。原生ReadRequest结构不变，Header身份取自持久化Knowledge；无配置和非PDF保持原生路径。源码映射和版本风险见`docs/design/M1-Source-Mapping-2026-10-30.md`。

独立POC的`mineru_endpoint`为`http://127.0.0.1:端口/parser/scopes/{route}`，不能带末尾`/v1`。生产原生薄客户端使用不带路径的`AGENTRAG_PARSER_PROXY_ADDR`，内部追加`/parser/native/v1/...`，不要求上传时指定MinerU引擎。Host解析配置默认关闭，完整配置后挂载NativeHandler；冷/热源都验证实际字节，输出file不自动成为输入。共享key与后端key分开，原生可显式配置宿主IP，Host仍固定回环监听；地址可达性由运行拓扑提供。4.0.1的PDF auto路径可能需要OCR资源，Flash不等于零资源；文本层txt测试不能替代OCR模型就绪验证。构建、E2E及配置见extensions/README。

PDF预检使用无文件系统配置的pdfcpu，源上限50MiB、1000页、3秒取消期限，单内容解码4MiB、累计检查页面/Form内容32MiB。文本层是有实际文本显示指令/字节或可解码ActualText的结构证据，不证明Unicode质量。混合PDF固定flash/txt且需复核，扫描页不会自动补OCR；无文本且无法确认纯图的文件返回422。带结构树但尚未解析MCID归属的文本不确定页不视为纯图。此PDF规则来自用户M1-03指令，覆盖Frozen7.2的PDF布局升档，Frozen原文保留。

文件归档路径相对Host工作目录解析。NativeHandler从可信核心Header自动绑定原生doc_id，每tenant/KB/doc一个独立scope，同内容不同doc不会共用文档归档；裸ScopeProxy的单file单doc限制仍保留。Host限定配置tenant/KB，但不独立回查原生权限。生产Host使用FULL同步的独立扩展SQLite：probe+parser默认在产物根.parser-state.sqlite，worker+parser复用配置的扩展DB；纯probe未启用parser时不打开DB。schema v3包含ext_parser_documents/jobs/artifacts，原始middle JSON、版本和正式任务FK持久保存。最多128个同时驻留scope，空闲且已持久保存者可驱逐并恢复；全活跃/保存失败容量耗尽仍503。上传/权限/回执可恢复，正式解析以已验证字节hash及可信文档身份/有效策略/后端去重，先提交intent再POST；未知结果拒绝重发，非exactly-once承诺。4.0.1 ZIP正式成员为middle_json.json（docvortex.middle，schema_version=2.0），本地固定名middle.json保留原始字节，FS核验及SQL登记都成功才返回ZIP；两资源使用恢复协议，不保证物理断电原子性。

自动原生上传测试位于extensions/scripts/m1_native_e2e.py、m1_native_e2e_linux.py和m1-native-e2e.sh：真实WSL CGO核心、生产Host与已安装Windows MinerU4.0.1，使用独立DB及仅测试使用的回环互操作中继。默认用embedding夹具；显式--live-models可用8081向量/8082重排与DeepSeek生成（凭据取进程环境）。验证PDF上传、flash/txt单job、身份归档和原生分块，真实模式另以原生检索API显式重排及问答API检查引用/答案。两API分别记录，不证明默认问答自动使用重排。--joint-m0使用确定性本地模型，另验证同Host启用parser后的SQL原始字节/FK、生产Host重启恢复同job、M0关联拒绝及通网生成；与--live-models互斥。上述都不代替生产语料/OCR/复杂预检、真实每库标定或物理断电验收。

归档的非Windows目录同步顺序是：两个文件Sync→暂存目录Sync→Rename→产物根目录Sync→SQL登记；已有归档核对字节后重新同步文档目录和根，修复上次发布屏障。目录同步错误会阻断SQL登记和ZIP成功。Windows保留既有文件Sync/rename，不提供同等目录刷新保证。本操作不覆盖产物根及其祖先目录的创建持久性，也不保证设备实际断电语义；遗留.pending目录不自动清理。

### 2026-10-31当前策略接管补充

Host worker现运行LifecycleObserver、每日生命周期扫描和生命周期DB检索策略；M0真实RAG Pass-Through是历史证据，不能用于说明当前生产默认行为。当前probe业务503；worker仅允许已知active候选。完整上传/LLM问答E2E在本批没有重跑，跨进程M2策略脚本使用真实Host/SQLite/原生管线与底层来源/检索夹具。原生其他入口治理与复核告警尚未接线。
