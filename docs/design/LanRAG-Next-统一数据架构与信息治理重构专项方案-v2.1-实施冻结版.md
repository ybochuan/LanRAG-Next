# LanRAG-Next 统一数据架构与信息治理重构专项方案 v2.1 — 实施冻结版

| 项目                | 内容                                                                                            |
|---------------------|-------------------------------------------------------------------------------------------------|
| 文档版本            | v2.1 — 实施冻结版                                                                               |
| 编制日期            | 2026-11-28                                                                                      |
| Git 仓库            | https://github.com/ybochuan/LanRAG-Next                                                         |
| 目标分支            | `sync/v0.9.1`                                                                                   |
| v2.0 审查记录 HEAD  | `e263b528e5fccbae438a32a14470e8747d5f8c1f`                                                      |
| v2.0 `git describe` | `batch6-126-ge263b528e`                                                                         |
| 上游基线记录        | `BASELINE.txt` 记录 WeKnora v0.9.0 / `f17ee8a`；本地 `v0.9.1` tag 经 Git 核对并非该 HEAD 的祖先 |
| 主要运行环境        | Windows 桌面客户端；首发共享库验证为 Core、Host 同在 WSL2 Ubuntu，数据库位于 WSL2 ext4          |
| 方案状态            | 架构与实施流程冻结；代码改造、迁移、上线和回滚均未因此文档而自动完成                            |

> **基线声明：** `sync/v0.9.1` 是工作分支名称，不等同于已确认的 WeKnora
> v0.9.1 发布 tag。实施前必须重新记录当前 commit、tag
> 祖先关系、工作区状态、依赖锁定版本和构建产物身份。本文中的 HEAD
> 和测试结果是 v2.0 审查时的历史记录，不代表当前工作区仍处于相同状态。

------------------------------------------------------------------------

# 0. 执行摘要与冻结决策

## 0.1 最终架构决策

LanRAG-Next 正式采用以下长期目标架构：

**单物理数据库 `weknora.db` + 双逻辑业务域 + Core/Host 两进程 + `ext_`
扩展表前缀共存。**

具体定义：

1.  **单物理业务数据库：** WeKnora 原生业务表和 LanRAG
    治理扩展表最终共存于同一个 `weknora.db`。
2.  **双逻辑业务域：** WeKnora Native Domain 与 LanRAG Governance Domain
    保持职责、数据所有权和 Repository 隔离。
3.  **双进程：** 首发保留 WeKnora Core 和 Extension
    Host，不以合库为理由强制合并进程。
4.  **扩展表命名：** LanRAG 自有业务表继续使用 `ext_`
    前缀，不改造成原生表，也不与原生迁移编号混用。
5.  **写入所有权：** Core 负责原生表；Host 负责扩展治理表。Host
    对原生表仅允许受控、参数化、固定字段的只读查询。
6.  **迁移所有权：** 原生 Schema 由 Core migrator 管理；扩展 Schema 由
    Extension migrator 管理；两者在同一文件内顺序执行、分别记账。
7.  **跨进程一致性：** Bridge
    v1、Outbox、Saga、幂等键、业务回执和对账继续保留。两个进程连接同一个
    SQLite 文件，不代表自动获得跨进程全局事务。
8.  **标签治理：**
    生命周期、版本发布头、文档关系等治理事实以结构化事实表为权威源；原生标签主要承载业务分类、人工标签和确有必要的兼容投影。
9.  **文件资源：**
    PDF、DOCX、XLSX、图片、原件及解析产物继续放在文件存储中；本次统一的是业务数据库，不是把所有二进制文件塞进
    SQLite。
10. **实施策略：**
    先在现有双库模式下完成治理事实统一和标签去投影，再完成共享库原型、迁移工具、增量拆回演练，最后满足门禁后切换生产。

## 0.2 方案冻结不等于生产切换

本文件冻结的是**目标架构、职责边界、迁移原则和放行门槛**，不是批准直接操作生产数据库。

过渡期仍允许 `separate`
模式运行，作为改造和回滚形态；它不是新的长期目标。只有在双驱动 WAL、原生
FTS/向量索引、混合写负载、迁移等价和首笔真实写入后的增量拆回全部通过后，才能启用
`shared`。

若 shared 门禁失败，继续运行已经完成治理改进的 separate
模式，修复原因后重做验证；不得为追求架构目标跳过安全门槛。

## 0.3 v2.0 到 v2.1 的关键修订

| 议题           | v2.0 基础                                     | v2.1 冻结修订                                                                                                        |
|----------------|-----------------------------------------------|----------------------------------------------------------------------------------------------------------------------|
| 总体架构       | 单 SQLite 为条件性生产目标，双库作为过渡模式  | 明确冻结为长期目标：单 `weknora.db`、双逻辑域、双进程、`ext_` 共存                                                   |
| 标签读取 C-10  | 记录显式 tags IDs API 已提供，Host 有兼容回退 | 重新核对 Handler → Service 调用链，发现标签查询错误可能在 Service 层被吞掉；C-10 不能仅凭路由存在判定关闭，提升为 P0 |
| SQLite 双驱动  | Core 使用 mattn/go-sqlite3，Host 使用 modernc | 增加运行时版本、source ID、编译选项、WAL-reset 修复状态、虚表模块和逐连接 PRAGMA 硬门禁                              |
| WAL 持久性     | 保留 Host FULL 和现有池规模                   | 禁止未经测试统一降为 NORMAL；每个连接分别核验 synchronous、busy timeout、FK、WAL 与 checkpoint                       |
| 事务边界       | 保留 Bridge、Outbox、Saga                     | 明确禁止持有 SQLite 写事务同步等待另一个进程申请同一文件写锁                                                         |
| 标签投影       | 逐类盘点和停止投影                            | 治理标签不再作为事实源；投影生产者、消费者、lease、dead/blocked 历史按类型退役                                       |
| 统一读模型     | 工作台和阅读中心同源展示                      | 明确 `DocumentGovernanceView` 为逻辑派生读模型，不新增第二份权威事实，也不直接充当 RAG 许可缓存                      |
| 迁移           | 离线构建候选库并核验                          | 补充迁移世代、启动状态机、对象/数据/语义三层校验、虚表专项检查                                                       |
| 回滚           | 区分切换前和共享库已写入                      | 冻结为可从同一共享快照拆回 native/ext 两库的演练要求                                                                 |
| 权限           | Host 只读原生表                               | 说明 SQLite 无表级授权；`mode=ro` 是只读连接边界，`query_only` 仅作额外防护                                          |
| 代码与测试状态 | v2.0 记录源码与 Windows 测试结果              | 历史结果明确标记为 v2.0 审查快照；P0 必须在当前实施 commit 重跑                                                      |

# 第一章 项目背景与重构必要性

## 1.1 项目发展背景

LanRAG-Next 基于腾讯 WeKnora Fork 演进，目标已经从普通本地 RAG
问答扩展为文档信息治理与 Agentic RAG 平台。

目前业务范围包括：

- 知识库、文档上传、解析、切块、嵌入、全文与向量检索；
- 原件阅读、解析视图、证据定位和多格式阅读；
- 文档生命周期、有效期、复核和失效处理；
- 原件观测版本、业务制度版本族、当前发布头和历史版本；
- 文档关系、补充通知、修订、替代和条款级关联；
- 附件提取、绑定、归属确认、版本关系、删除意图和回收；
- 用户反馈、证据绑定、指导知识、管理员审核；
- 正式文档修订建议、批准、入库、索引和发布闭环；
- RAG 检索门禁、Agent、MCP、来源复用及治理审计。

随着业务发展，原生文档数据和扩展治理数据之间的交叉查询越来越多。原先将其放在两个
SQLite 文件中的隔离方式，逐渐带来路径、同步、备份、聚合和故障归因成本。

## 1.2 v2.0 记录的现状

| 数据库            | 现有职责         | 典型内容                                                                           |
|-------------------|------------------|------------------------------------------------------------------------------------|
| `weknora.db`      | WeKnora 原生业务 | 知识库、文档、标签、标签关联、chunks、FTS、sqlite-vec 及原生业务数据               |
| `agentrag_ext.db` | LanRAG 扩展治理  | 生命周期、观测版本、业务版本族、文档关系、附件、反馈、修订、审计、Outbox、投影映射 |

两个数据库由 Core 与 Extension Host
分别管理。部分工作台、清理、附件回收和归档查询通过只读
`ViewNative`/`ATTACH` 访问原生数据。

v2.0 的源码审查记录：

- Core 使用 GORM / mattn SQLite，并加载 `sqlite-vec`；Lite 配置包括
  WAL、busy timeout、FK，Core 连接池基线为单连接。
- Host 使用 modernc SQLite；Store 为 1 个写连接和最多 4 个读连接，持久化
  worker 使用 `OpenDurable`，写入 FULL，并使用 immediate 事务。
- `extensions/store/native_view.go` 的 `ViewNative`
  在独立连接上只读附加原生库；部分 SQL 显式引用 `weknora.knowledges`。
- 工作台列表/计数、归档 MCP、清理和附件回收已有 `ViewNative` 调用。
- `extensions/store/sqlite.go` 有数据库所有权检查，默认拒绝将含非 `ext_`
  原生表的库作为扩展库直接打开；不能把该保护无条件删除。
- 原生与扩展分别有迁移目录和迁移历史；扩展迁移账本为
  `ext_schema_migrations`。
- Windows 桌面 Host 存在独立启动链；probe 模式还可能使用
  `.parser-state.sqlite`
  等解析专用状态库。它们必须盘点，不能在没有事实依据时把解析临时状态宣称为治理主库。

## 1.3 双库架构的主要问题

### A. 跨库一致性与标签投影

生命周期或关系事实写入扩展库后，可能还要通过 Outbox、HTTP 和原生标签 API
投影到原生库。治理事实成功不等于展示投影成功。

### B. 查询聚合复杂

工作台、阅读中心和治理管理页面需要组合原生文档信息、生命周期、版本、关系、附件、反馈和审计信息。双库会增加
API 聚合和跨库读的维护成本。

### C. 标签重复表达事实

生命周期状态、版本状态和关系类型本来已经有结构化事实表，再将其映射为
`gov:*` 原生标签，产生第二份可漂移表达。

### D. 部署与运维复杂

需要维护两个数据库路径、两套连接、两套备份、两套完整性检查和跨库引用核验。

## 1.4 为什么仍保留两个进程

合库不等于合并进程。Core 继续掌握原生文档、权限、索引和检索；Host
继续掌握扩展治理状态机、业务流程和审计。

进程边界有利于控制对 WeKnora
上游的侵入，也使扩展治理可以独立演进。跨进程业务动作仍然通过
Bridge、持久意图、回执和对账完成。

# 第二章 项目目标、范围与非目标

## 2.1 总体目标

在不破坏 WeKnora 原生能力和既有治理不变量的前提下，将原生业务表与 LanRAG
扩展治理表统一到
`weknora.db`，建立统一文档身份、清晰数据所有权、统一治理读模型和可恢复的数据迁移体系。

## 2.2 必须达成的目标

| 编号   | 目标         | 说明                                        |
|--------|--------------|---------------------------------------------|
| UDA-01 | 单物理数据库 | 生产目标为一个 `weknora.db`                 |
| UDA-02 | 双逻辑业务域 | Native Domain 与 Governance Domain 逻辑隔离 |
| UDA-03 | 双进程保留   | Core、Host 首发继续分开运行                 |
| UDA-04 | 扩展表共存   | 所有自有业务表使用 `ext_` 前缀              |
| UDA-05 | 写入所有权   | Core 写原生表，Host 写扩展表                |
| UDA-06 | 统一存储身份 | 路径、文件身份、Schema 和迁移世代一致       |
| UDA-07 | 统一读模型   | 工作台、阅读中心读取同一套治理事实          |
| UDA-08 | 标签治理     | 治理状态不再依赖标签投影作为权威事实        |
| UDA-09 | 安全迁移     | 支持离线合库、完整核验和失败中止            |
| UDA-10 | 增量拆回     | 共享库写入后可演练拆回双库并保留可读数据    |
| UDA-11 | RAG 兼容     | 现有检索门禁、证据资格和 Agent 安全不退化   |
| UDA-12 | 上游兼容     | 控制原生代码改动，保留独立迁移和 Bridge v1  |

## 2.3 非目标

本次不做：

- 重写 WeKnora Core；
- 将 Host 代码整体搬入 Core；
- 改变 RRF、分块、解析、模型推理或 Agent 循环算法；
- 替换现有 embedding、LLM 或已选重排序模型；
- 删除 Bridge v1；
- 取消所有 Outbox、Saga 或远端回执；
- 将原件和解析产物二进制存入 SQLite；
- 将业务标签、生命周期状态、版本族和关系全部塞进一张标签表；
- 以数据库合并为由绕过 tenant/ACL；
- 在未完成备份和回滚演练时操作生产数据库；
- 仅凭 `sync/v0.9.1` 分支名称推定已经基于 WeKnora v0.9.1 tag。

## 2.4 成功定义

成功不是“两个数据库文件变成一个”这么简单，而是：

- 业务事实有唯一权威来源；
- 原生与扩展表写入边界明确；
- 治理 UI 和筛选不依赖失真的标签；
- Core/Host 访问同一个经过身份校验的数据库文件；
- 原生索引、FTS、sqlite-vec 正常；
- 迁移数据和语义完全核验；
- 首笔共享库真实写入后的拆回演练通过；
- 桌面端、RAG、附件、修订和生命周期全链路验收通过。

# 第三章 冻结架构与组件边界

## 3.1 总体架构

``` mermaid
flowchart TB
  UI["桌面端：知识库 / 文档工作台 / 阅读中心"]
  C["WeKnora Core：原生鉴权与业务"]
  H["Extension Host：治理业务与审计"]
  B["Bridge v1 / 管理接口 / Outbox / Saga"]
  DB[("weknora.db")]
  F["文件存储：原件 / 附件 / 解析产物"]
  UI --> C
  C <--> B
  B <--> H
  C -->|"原生表读写"| DB
  H -->|"ext_* 读写"| DB
  H -->|"受控原生只读查询"| DB
  C --> F
  H --> F
```

目标架构包括一个业务主库和独立文件资源存储。`weknora.db` 是唯一业务
SQLite 主库；文件存储、缓存和可能存在的 parser scratch
数据另行盘点。只有确认其属于权威业务事实后，才决定是否迁移到主库。

## 3.2 Core 职责

Core
负责知识库和原生文档管理、上传、文件元数据、原件持久化、解析、分块、嵌入、全文及向量索引、原生标签、原生身份/tenant/ACL、原生
RAG、Agent、MCP、文件预览下载及原生 Schema 迁移。

Core
对原生表拥有写入权。治理事实不应通过修改原生文档状态字段来替代扩展生命周期状态机。

## 3.3 Extension Host 职责

Host 负责生命周期、ingest
observations/reconcile、原件观测版本、业务制度版本族、文档关系、附件治理、反馈、指导知识、修订提案、发布
Saga、治理审计、业务回执、Outbox、文档治理读模型和检索策略。

Host 对 `ext_*` 表拥有写入权。Host
对原生表只做受控只读查询；确有遗留投影时，只能通过 Core
明确暴露的原生接口执行。

## 3.4 Bridge 与跨进程边界

Bridge v1 继续保留。不得因共享数据库直接绕过 Core
身份解析和授权链。任何本地 SQL 快捷路径必须证明：

- 查询使用同一主体和同一授权范围；
- tenant、KB、document 三元组一致；
- 共享库/跨库访问没有扩大；
- 撤权和软删除即时生效；
- separate/shared 两种模式返回相同权限结果。

首发不强制跨域 ACID。未来若确有强需求，另行设计 Core-owned
事务端口，让同一个事务对象跨指定 Repository
执行；这属于后续架构变更，不属于本次默认实现。

## 3.5 数据所有权

| 数据域                                      | 写入所有者 | Host 可否直接写          |
|---------------------------------------------|------------|--------------------------|
| `knowledges`、`knowledge_bases`             | Core       | 否                       |
| `knowledge_tags`、`knowledge_tag_relations` | Core       | 否，除非经 Core 受控接口 |
| chunks、FTS、sqlite-vec 虚表及影子表        | Core       | 否                       |
| 原生权限和授权关系                          | Core       | 否                       |
| `ext_lifecycle_*`                           | Host       | 是                       |
| `ext_ingest_*`                              | Host       | 是                       |
| `ext_document_version_*`                    | Host       | 是                       |
| `ext_business_document_*`                   | Host       | 是                       |
| `ext_document_relations`、`ext_lineage_*`   | Host       | 是                       |
| `ext_attachment_*`                          | Host       | 是                       |
| `ext_feedback_*`、`ext_revision_*`          | Host       | 是                       |
| `ext_projection_outbox`、扩展审计与回执     | Host       | 是                       |

SQLite 本身不提供按表授权。Host 的只读连接使用 SQLite read-only
打开模式，并在适用场景增加 `query_only` 作为纵深防护；`query_only`
不是访问控制安全边界。Host 的写连接仍然具有文件级写能力，因此必须通过
Repository、固定 SQL、代码边界检查、SQL
静态扫描和测试阻止写入原生表。若所用驱动提供可验证的 SQLite authorizer
能力，可作为额外防护，但不得在未验证驱动支持时将其写成既成能力。

## 3.6 原生改动的控制原则

允许的原生改动仅限于：

1.  shared 模式的数据库身份和启动预检；
2.  Core migrator 与扩展 migrator 的有序启动接入；
3.  受原生授权保护的聚合读入口；
4.  仍有必要保留的标签增量接口；
5.  明确有收益且契约等价的本地只读适配；
6.  必要的持久事件意图端口，须另立 ADR。

禁止把生命周期状态机、版本族发布逻辑、反馈审核流程或 Host Repository
复制到 Core。

# 第四章 数据模型与统一文档身份

## 4.1 四层数据模型

| 层级             | 内容                                         | 权威性         |
|------------------|----------------------------------------------|----------------|
| Native Facts     | 原生文档、知识库、标签、分块、索引、权限     | 原生权威事实   |
| Governance Facts | 生命周期、版本、关系、附件、反馈、修订和审计 | 治理权威事实   |
| Business Links   | 业务族成员、附件归属、来源绑定、回执         | 结构化关系事实 |
| Derived Views    | 工作台读模型、UI 徽标、统计、缓存            | 可重建派生数据 |

派生视图、缓存、标签或关系图都不能反向覆盖权威事实。

## 4.2 统一文档身份

治理查询和写入必须使用逻辑三元组：

``` text
tenant_id
knowledge_base_id
native_document_id
```

不得仅凭 document ID、标题或文件名跨租户匹配。

每个入口必须核对请求主体、tenant 归属、knowledge base
归属、原生文档存在及软删除状态、当前用户读取权限、关系两端权限、附件父文档和版本、历史版本权限以及当前
RAG 证据资格。

## 4.3 原生表

原生表及虚表以当前 Core migration 目录和隔离快照为准。典型对象包括：

- `knowledges`
- `knowledge_bases`
- `knowledge_tags`
- `knowledge_tag_relations`
- 原生 chunks
- 原生文件元数据
- FTS5 对象
- sqlite-vec 虚表及其影子对象
- 原生会话、Agent、权限和任务数据

原生虚表不能用普通表复制逻辑处理。共享库迁移以原生数据库的一致性副本为基础，必须由加载了对应虚表模块的
Core 构建检查。

## 4.4 扩展治理表

以下是业务域清单和源码索引，不是未经核对即可直接执行的
DDL。最终迁移对象以 `extensions/store/migrations/` 的实际版本和
`sqlite_schema` 为准。

### 生命周期和 ingest

``` text
ext_lifecycle_events
ext_lifecycle_current
ext_lifecycle_rules
ext_document_annotations
ext_document_availability
ext_ingest_observations
ext_ingest_current
```

职责：状态迁移、当前状态、有效区间、规则、文档可用性、解析/索引观测与完成事实。

### 原件观测版本与业务制度版本族

``` text
ext_document_version_family
ext_document_version
ext_business_document_families
ext_business_document_family_members
ext_business_document_family_heads
ext_family_replacements
```

必须区分原件观测版本、正式制度发布版本、当前业务发布头、当前原件身份和来源快照。不得把原件文件变化直接等同于正式制度发布，也不得把观测版本和业务发布头合并成一个状态字段。

### 文档关系与条款关系

``` text
ext_document_relations
ext_lineage_edge
ext_lineage_edge_cross_kb
ext_clause_relations
```

至少区分来源、候选关系、人工确认关系、规范性关系和版本替代关系。

- `supersedes`：版本替代；
- `derived_from`：内容来源；
- `supplements`：补充；
- `amends`：修订；
- `interprets`：解释。

关系必须有方向、端点身份、作用域、状态和必要证据。标签不能替代关系事实。

### 附件和解析产物

``` text
ext_attachment_links
ext_attachment_semantics
ext_attachment_delete_intents
ext_parser_artifacts
```

Host 管理附件业务关系、归属、提取语义和删除意图；Core
继续负责原件文件、上传及原生入库。附件本体和解析产物仍在文件存储中。

### 反馈、指导和修订

``` text
ext_feedback_events
ext_feedback_staging
ext_feedback_guidances
ext_revision_proposals
ext_business_receipts
ext_business_audit
ext_provenance_*
```

反馈必须绑定来源证据。指导知识和修订提案需经过相应审核，不允许用户反馈直接改变正式原件或检索资格。

### 作业和审计

``` text
ext_projection_outbox
ext_kb_tag_mapping
ext_tag_sync_failures
```

以及各业务域已有审计、任务、回执和幂等记录。Outbox
不整体删除。只有确认不再使用的标签投影类型才停止生产和消费。blocked/dead、失败原因、lease、因果键和历史回执应保留。

## 4.5 外键与历史保留

首批迁移保留现有扩展表之间的外键和唯一约束。新增跨 Native/Extension
外键前，必须检查原生软删除和物理删除、知识库移动、历史审计保留、版本与来源链、separate
拆回和上游 Schema 升级。

不得为追求数据库规范化而让原生文档删除级联销毁扩展审计、来源或发布回执。

# 第五章 统一存储、驱动与 SQLite 安全

## 5.1 存储模式

增加明确的存储模式配置：

``` text
AGENTRAG_STORAGE_MODE=separate|shared
```

规则：

- 迁移前缺省 `separate`，兼容现有部署；
- `shared` 必须显式启用；
- shared 模式的规范路径以 Core 的 `DB_PATH` 为唯一来源；
- 过渡期若仍保留
  `AGENTRAG_EXT_DB`，必须规范化路径并验证指向同一个实际文件身份；
- 不允许配置不一致时静默选择其中一个；
- 不允许 shared 模式自动创建一个空数据库；
- 不允许启动器在预检失败后悄悄回退 separate；
- 启动失败必须说明具体路径、文件身份、Schema、迁移世代或驱动不兼容原因。

只比较字符串路径不够。应同时核对 canonical path
和操作系统文件身份（Linux 可用设备号/inode；Windows 使用对应文件
ID），防止符号链接、别名或大小写造成误判。

## 5.2 首发运行环境

首发共享库验证必须保证：

- Core 和 Host 都在同一个 WSL2 Ubuntu 环境；
- 数据库位于 WSL2 ext4；
- 两个进程访问同一 Linux 文件系统对象；
- Windows 桌面客户端通过既有接口访问服务；
- 不允许 Windows 原生进程与 WSL 进程跨边界共同打开同一个 WAL 数据库；
- 原生 Windows 双进程共享库另设独立验证。

SQLite WAL
依赖同一主机上的共享内存和文件锁机制，不适用于网络文件系统。WSL
首发要把两个数据库进程放在同一个 Linux
运行环境，不能仅因它们位于同一台物理电脑就假设跨 Windows/WSL
文件访问安全。

## 5.3 双驱动现状和准入门禁

v2.0 源码审查记录：

| 组件     | 当前实现线索                                                                                | 需核验事项                                                           |
|----------|---------------------------------------------------------------------------------------------|----------------------------------------------------------------------|
| Core     | GORM / mattn/go-sqlite3，使用 `sqlite-vec`，Lite 配置 WAL、busy timeout、FK，连接池基线为 1 | 实际二进制 SQLite 版本、source ID、编译选项、PRAGMA、FTS5/vec 模块   |
| Host     | modernc SQLite，Store 为 1 写、最多 4 读，worker 使用 `OpenDurable`，写入 FULL、immediate   | 实际 SQLite 版本、source ID、modernc 版本、每个连接 PRAGMA、WAL 行为 |
| 共享文件 | Core 与 Host 两套驱动访问同一 SQLite 文件                                                   | 写锁、checkpoint、崩溃恢复、WAL-reset 修复状态和读写兼容             |

v2.0 源码审查记录中，Core `go-sqlite3 v1.14.24` 依赖缓存包含 SQLite
3.46.1 amalgamation
头文件。这只能证明缓存源码版本，不能代替最终二进制的运行时证明。

SQLite 官方 WAL 文档记录：WAL-reset 缺陷可能存在于 3.7.0 至
3.51.2，3.51.3 及以后修复；部分维护分支有 3.44.6、3.50.7
回补。该缺陷与同一 WAL 文件的多个连接、写入和 checkpoint
竞争有关。共享模式启用前，Core 和 Host
的实际运行时都必须证明包含修复或等价回补。不能仅凭 `go.mod`
或本机缓存头文件作判断。

每个驱动至少采集：

``` sql
SELECT sqlite_version();
SELECT sqlite_source_id();
PRAGMA compile_options;
PRAGMA journal_mode;
PRAGMA synchronous;
PRAGMA busy_timeout;
PRAGMA foreign_keys;
PRAGMA wal_autocheckpoint;
```

Host 的只读连接还需验证：

``` sql
PRAGMA query_only;
```

并在实际连接上测试写操作被拒绝。`query_only` 是额外防护，不替代 SQLite
read-only 打开模式和 Repository 写入边界。

## 5.4 SQLite 参数基线

| 参数               | 起始策略                           | 冻结约束                           |
|--------------------|------------------------------------|------------------------------------|
| journal_mode       | WAL                                | 所有连接读取确认实际值             |
| Core MaxOpenConns  | 1                                  | 不因合库直接扩大                   |
| Host writer        | 1                                  | 专用写连接                         |
| Host readers       | 最多 4                             | 短读事务                           |
| Host synchronous   | FULL                               | 保留现有持久性基线，除非另有评审   |
| busy_timeout       | 按现有配置起步（Core 记录为 5 秒） | 每连接验证；请求上下文仍可提前取消 |
| foreign_keys       | ON                                 | 每连接确认                         |
| query_only         | 只读连接额外开启                   | 不能当作表级安全机制               |
| wal_autocheckpoint | 记录实际值                         | 不在首轮擅自改阈值                 |

不得把所有连接统一改成 `synchronous=NORMAL` 来换取表面性能。SQLite
官方说明 WAL + NORMAL
仍保持一致性，但在操作系统崩溃或断电场景下，最近已提交事务可能丢失；Host
当前 FULL 是已有持久化前提，应保留并以实测决定任何改变。

## 5.5 WAL、写锁与 checkpoint

- 一个 SQLite 文件同一时刻只能有一个写事务。
- Core 与 Host 的写事务必须短小。
- 事务内不得执行 HTTP、LLM、MinerU、文件解析、长时间文件 I/O
  或同步等待另一个进程。
- 监控 BUSY/LOCKED、取锁等待、事务持续时间、WAL pages、checkpoint
  进度和读事务年龄。
- 不允许在普通请求路径强制执行 `wal_checkpoint(TRUNCATE)`。
- checkpoint 采用可观测、可维护、可恢复的策略。
- 长读事务必须可定位和中断，避免 checkpoint starvation。
- 对未知提交结果，先按幂等键查询事实，不得盲目重试非幂等动作。

## 5.6 只读连接和写入边界

Host 原生读取使用只读连接，固定列清单、参数化 SQL、明确 tenant/KB
范围。WAL 只读连接的 sidecar 文件访问条件要在目标驱动和目录权限下实测。

Host 扩展写连接虽然连接到同一个文件，但只能通过扩展 Repository 写入
`ext_*`。SQLite 文件级权限不能实现表级隔离，因此需要：

- Repository API 限定；
- 禁止任意 SQL 拼接；
- SQL 静态扫描检查 Host 对原生表的 DML/DDL；
- 关键写入路径单测和集成测试；
- 代码审查检查触发器、视图、级联和动态 SQL；
- 可用时评估 SQLite authorizer 作为附加防线。

------------------------------------------------------------------------

# 第六章 事务、一致性和跨进程调用规则

## 6.1 五项核心不变量

### 不变量 A：生命周期事实一致

生命周期事件、当前状态和同一操作审计必须在 Host 的同一治理事务中提交。

`ext_lifecycle_current.last_event_id` 必须指向同 tenant、同
KB、同文档的已提交事件。不能绕过事件表直接修改当前状态。

### 不变量 B：审计不可事后补写

审核、状态变化、替代、关系确认、附件归属、删除意图、修订发布等关键操作，审计应在同一治理事务中提交。审计写入失败时，关键治理事务整体回滚。

### 不变量 C：Outbox 幂等

Outbox 使用稳定的事件
ID、因果键和幂等键。重复消费不得重复产生业务事实。dead/blocked
任务不能被简单重置为 pending 而丢失原因。

### 不变量 D：远端副作用使用 Saga

文档上传、正式发布、索引、附件删除和文件系统操作无法与治理数据库自动组成同一个事务。必须使用持久意图、远端回执、对账和可恢复状态机。

### 不变量 E：检索安全 fail-closed

治理事实缺失、Host
不可用、超时、身份不匹配、依赖不完整或响应非法时，按现有策略拒绝或收窄，不允许全库回退。

## 6.2 Host 内部治理事务

典型生命周期事务：

``` sql
BEGIN IMMEDIATE;

-- 1. 写入生命周期事件
INSERT INTO ext_lifecycle_events (...);

-- 2. 更新当前状态
UPDATE ext_lifecycle_current
SET state = ?,
    last_event_id = ?,
    updated_at = ?;

-- 3. 写入审计
INSERT INTO ext_governance_audit (...);

-- 4. 写入必要的持久异步意图
INSERT INTO ext_projection_outbox (...);

COMMIT;
```

以上仅表达事务边界，字段以实际迁移为准。事务内不调用 Core
HTTP，不执行文件操作和模型推理。

## 6.3 禁止跨进程写锁等待环

**禁止任何持有共享 SQLite
写事务的调用方，同步等待另一个进程执行可能申请同一文件写锁的请求。**

典型危险：

1.  Core 开启原生写事务；
2.  Core 在事务内同步调用 Host；
3.  Host 尝试写 `ext_*`；
4.  Host 等待 Core 释放同一个 SQLite 写锁；
5.  Core 等待 Host 返回。

该调用环必须在 ingest
hook、附件删除、生命周期、文档发布、原生删除和回调链中逐一排查。

正确模式：

- Core 先提交原生事务；
- Core 在同一原生事务中写入可恢复的持久意图（若已通过独立 ADR）；
- Host 异步领取并处理；
- Host 提交治理事实和 ACK；
- 丢 ACK 时按因果键对账。

如果原生事务端口尚未实现，则沿用当前 Bridge/Outbox/reconcile
方式，不得伪造跨域 ACID。

## 6.4 关键业务一致性

| 业务         | 事务边界                                 | 必须保证                                         |
|--------------|------------------------------------------|--------------------------------------------------|
| 生命周期迁移 | Host 同库事务                            | event/current/audit/outbox 一致                  |
| ingest 观测  | Core 原生事实 + Host 持久接收/对账       | ACK 只能在 Host 事实持久提交后返回               |
| 业务版本发布 | Host 事务 + Core 文件/文档 Saga          | 单一发布头、幂等回执、远端未知先对账             |
| 关键文档关系 | Host 同库事务                            | 方向、作用域、证据和审计一致                     |
| 附件删除     | Host 删除意图 + Core/文件系统执行 + 回执 | 30 天保留期不被提前跳过，未知删除结果先对账      |
| 用户反馈     | Host 事务                                | 来源证据、反馈和审核状态可追溯                   |
| 修订发布     | 审批 + 原件绑定 + 入库/索引 + 发布 Saga  | 用户反馈不直接改正式原件，旧版退出与新发布头一致 |
| 标签         | 原生标签由 Core 管理                     | 治理状态不以标签为权威事实                       |

# 第七章 标签治理与统一信息分类

## 7.1 标签治理结论

原生标签继续存在，但不再承担所有信息治理职责。

| 信息                   | 权威来源                    | 是否必须是原生标签 |
|------------------------|-----------------------------|--------------------|
| 生命周期状态           | `ext_lifecycle_*`           | 否                 |
| 生效/失效日期          | 生命周期事实                | 否                 |
| 当前业务发布版本       | 业务文档族和发布头          | 否                 |
| 文档替代/补充/修订关系 | 关系事实表                  | 否                 |
| 附件归属               | 附件关联事实                | 否                 |
| 解析/索引状态          | Core 原生状态及 ingest 观测 | 否                 |
| 业务分类               | 原生标签目录                | 是，优先复用       |
| 人工自定义标签         | 原生标签目录                | 是                 |
| 个人阅读分类           | 现有标签能力                | 是                 |
| 临时治理徽标           | 事实查询派生                | 否                 |

## 7.2 C-10 标签严格读取问题：v2.1 的 P0 修复

v2.0 记录 Core 已提供：

``` text
GET /api/v1/knowledge/:id/tags/ids
```

并记录 Host 会优先读取该接口、对 `tags:null` 拒绝歧义回退。

但对 v2.0 所列源码调用链进一步核对后，必须增加一个重要修订：

- Handler 的 `GetKnowledgeTagIDs` 调用了 `GetKnowledgeByID`；
- Service 的 `GetKnowledgeByID` 调用 `repo.GetKnowledgeTags`；
- 当标签读取失败时，Service 仅记录 Warning，没有将错误返回给 Handler；
- Handler 随后可能把未填充的标签集合序列化为空数组并返回成功。

因此，**仅有显式 tags IDs
路由不等于已经严格区分“确实无标签”和“标签读取失败”。C-10 在 v2.1
中标记为待修复/待故障注入验证，不得直接标记关闭。**

建议新增严格读取路径，例如 `GetKnowledgeTagIDsStrict`：

1.  先按原生授权链确认文档及 KB 访问；
2.  直接调用标签 Repository；
3.  标签读取错误原样返回明确错误码；
4.  只有查询成功且无关联时返回 `tags: []`；
5.  不复用会吞掉标签读取错误的 best-effort DTO 路径；
6.  Host 只允许在明确识别为“路由不存在/旧版本缺接口”时执行兼容回退；
7.  权限错误、文档不存在、超时、5xx、数据库错误不得触发回退。

验收必须用故障注入模拟 `GetKnowledgeTags` 数据库错误，确认 API
不会返回成功空数组，Host 不会执行标签替换。

源码位置以 v2.0 审查记录为准：

- `internal/handler/knowledge.go` 的 `GetKnowledgeTagIDs`；
- `internal/application/service/knowledge.go` 的 `GetKnowledgeByID`；
- `extensions/taggov/http_store.go` 的显式读取及旧 DTO 兼容逻辑；
- `internal/application/repository/knowledge_tag.go`
  的原生标签查询与写入。

## 7.3 全量替换竞态

现有原生 `SetKnowledgeTags`
采用先删除文档全部标签关联，再插入完整列表的方式。Host Writer
的串行化只覆盖 Host 自身，不能阻止原生 UI 或其他 Core 写入者并发修改。

因此：

- 回读成功不等于没有并发覆盖；
- 读取—合并—全量替换不是安全的并发更新；
- 不允许治理操作覆盖人工业务标签；
- 不允许通过空数组覆盖来“修复”标签查询错误。

首选方案是逐步停止不必要的治理标签投影。只有经过消费者审计确认必须保留的兼容投影，才考虑通过
Core 原生事务执行受管 tag ID
的增量变更。若原生写入口没有共同的所有权/版本校验，增量接口也不能自动消除所有竞态。

## 7.4 标签投影退役流程

1.  盘点每个 tenant/KB 的原生标签 ID、名称、关联、映射和消费者；
2.  扫描知识库筛选、保存筛选、Agent 范围、工作台、阅读中心、MCP 和脚本；
3.  将生命周期、业务发布头和关系展示改为直接读取事实；
4.  在相同授权范围对比原标签筛选与事实筛选；
5.  按 `tag_projection`、`family_tag`、`relation_tag`
    等类型分批停止生产者；
6.  停止对应 Outbox 领取，处理或安全回收 lease；
7.  保留 pending、blocked/dead、失败原因和因果键历史；
8.  对剩余必要兼容投影实施严格增量更新；
9.  证明所有消费者已退出后，才演练历史关联清理；
10. 经审计确认后再清理已确认的系统标签，不清理业务标签、人工同名标签和来源不明记录。

`ext_kb_tag_mapping` 和 `ext_tag_sync_failures`
在过渡期作为映射与故障历史保留。不能为了减少表数量而提前删除审计证据。

## 7.5 标签验收

- 标签读取故障误判为空标签：0；
- 治理投影导致人工业务标签丢失：0；
- 退役投影类型在停止后新增全量替换：0；
- 无法解释的标签/事实冲突：0 个未登记项；
- 原生业务标签筛选语义不变；
- 治理状态由事实查询展示，不依赖 `gov:*` 标签存在。

# 第八章 统一治理读模型与产品流程

## 8.1 `DocumentGovernanceView`

新增统一的逻辑读模型，服务于文档工作台、阅读中心、治理列表和管理查询。

它是查询投影，不是第二份权威事实表；首发可以由 Repository
查询/聚合生成，不要求持久化。

| 分组     | 字段示例                                             | 权威来源            |
|----------|------------------------------------------------------|---------------------|
| 身份     | tenant_id、knowledge_base_id、document_id            | Core + 扩展作用域   |
| 基础信息 | title、file_type、文件指纹、created_at               | 原生文档/文件元数据 |
| 原生状态 | parse_status、index_status、availability             | Core                |
| 生命周期 | state、effective_from、effective_until、review_due   | lifecycle           |
| 观测版本 | observed_version_id、source_snapshot_id              | document version    |
| 业务版本 | business_family_id、publication_head、release_status | business family     |
| 关系     | relation_type、direction、status、target             | relation tables     |
| 附件     | attachment_count、binding_state、cleanup_state       | attachment          |
| 业务标签 | native_tag_ids、display_names                        | 原生标签            |
| 证据资格 | eligible、denial_reasons                             | 实时治理策略计算    |
| 治理健康 | verified、missing_facts、degraded_reason             | 治理健康与对账      |

字段只是建议契约，实际命名必须与现有 API 和 DTO
对齐，避免无必要的重命名。

## 8.2 读模型安全规则

- 先授权，再查询和分页；总数也不能泄漏未授权数据。
- 所有 SQL 使用 tenant/KB/document 作用域。
- 关系两端分别检查权限。
- 附件权限继承/校验父件与版本，不因同库 JOIN 自动获得权限。
- 缓存键包含授权上下文和事实版本，或使用严格短 TTL。
- 治理事实缺失时显示“未核验/待观测”，不得凭空显示 active。
- UI 的 `eligible` 是展示结果，RAG 请求仍需按当前授权和事实实时计算。
- separate/shared 返回相同字段语义、排序、分页和权限结果。

## 8.3 文档工作台

工作台统一展示文档基础信息、业务标签、生命周期状态和日期、当前业务发布头、历史版本、规范性关系、附件数量和归属状态、待审核反馈和修订、治理健康和审计摘要。

列表优先复用现有
overview、标题批量读取和稳定分页。详情按需加载原件、解析、附件、关系和审计，不把所有内容一次性塞入列表接口。

## 8.4 阅读中心

阅读中心沿用已确认的多格式统一阅读方案：

- 原件视图；
- 解析视图；
- 原件与解析切换；
- PDF/DOCX/XLSX 等支持格式；
- 证据定位；
- 附件阅读；
- 历史版本阅读；
- 关联文档研读；
- 双窗对照；
- 返回原位置。

历史版本“可以阅读”不代表“可以作为当前 RAG
证据”。文件预览权限、下载权限和问答证据资格分别校验。

## 8.5 业务端到端流程

### 生命周期

``` text
原生文档上传/解析/索引
       ↓
Core 形成原生状态
       ↓
Host 接收持久观测
       ↓
完成态核验与 reconcile
       ↓
生命周期事实及审计提交
       ↓
DocumentGovernanceView 更新
       ↓
工作台/阅读中心展示
       ↓
RAG 按事实和权限执行门禁
```

生命周期状态以现有代码与迁移定义为准。v2.0 记录的基线枚举包括
`pending / scheduled / active / stale`。不得在本专项中未经迁移和语义评审直接增加或重定义状态。

### 版本族与替代

``` text
候选文档
  ↓
来源/哈希/内容核验
  ↓
业务族成员确认
  ↓
管理员确认版本关系
  ↓
发布提案与审批
  ↓
Core 原件/文档入库与索引
  ↓
Host 核验远端结果
  ↓
业务发布头切换
  ↓
旧版按规则退出当前证据资格
  ↓
审计和回执
```

原件观测版本与业务制度版本族继续分开。

### 附件

- 附件独立实体；
- 父文档、版本和归属明确；
- 文件二进制在文件存储；
- 元数据和关系在扩展表；
- 候选映射需要人工确认时不得自动确认为正式附件；
- 30 天保留期由后端校验，不能仅靠前端按钮；
- 删除未知结果先对账，不能重复执行破坏性操作。

### 反馈到正式文档修订

``` text
用户反馈
  ↓
来源证据绑定
  ↓
反馈分析
  ↓
指导知识/修订建议
  ↓
管理员审核
  ↓
批准
  ↓
正式原件上传/绑定
  ↓
解析与索引完成
  ↓
发布回执核验
  ↓
业务发布头更新
  ↓
旧版退出当前证据资格
```

反馈不直接改正式文档；模型生成的修订文本也不能直接当成已修改的正式原件。

# 第九章 RAG、Agent、MCP 与检索安全

## 9.1 检索原则

Core 负责原生候选与授权，Host 对同一候选范围进行治理收窄。治理不得扩大
Core 已授权集合。

``` text
用户请求
  ↓
Core 身份与知识库授权
  ↓
before_retrieve（Bridge v1）
  ↓
Host 读取生命周期/版本/关系/附件资格
  ↓
生成允许范围或明确拒绝
  ↓
Core 原生检索与重排
  ↓
证据校验与引用
  ↓
生成
```

## 9.2 Fail-closed

以下情况按既有策略拒绝或收窄：

- Host 未就绪；
- Bridge 超时；
- 治理响应格式无效；
- tenant/KB/document 身份不匹配；
- 生命周期事实无法核验；
- 版本发布头不一致；
- 附件父件无效或无权限；
- 依赖关系不完整；
- 撤权或文档删除状态无法确认；
- 超出协议完整覆盖范围。

绝不因为治理服务异常而退化为全库检索。

## 9.3 Bridge v1 边界

v2.0 记录现有 before_retrieve 路径具有：

- 500 ms 回环超时；
- 10,000 文档边界；
- 1 MiB 请求/响应边界。

这些是当前实现约束，不应在合库时顺手放宽。超出边界应明确失败并记录原因。若未来要扩大规模，必须单独设计分页/授权枚举或协议扩展，并证明完整覆盖与等价权限。

## 9.4 不改变 RAG 核心算法

本次不改变分块算法、embedding
模型、向量检索核心、RRF、重排序模型和调用策略、Agent 推理循环。

任何与数据架构改造同时发生的 RAG
算法变更都应单独立项，以免无法归因检索回归。

## 9.5 Gold Set 回归

固定同一题集、模型、索引、过滤和重排配置，比较 separate/shared：

- Recall@5；
- Recall@10；
- MRR；
- 正确证据命中；
- 旧版本误召回；
- 生命周期误放行；
- 跨 KB 越权；
- 附件绕过；
- 历史会话/来源复用。

验收目标：越权检索、生命周期误放行、错误版本冒充当前版本均为
0；Recall@10 不低于重构前可复现基线，若变化必须逐题归因。

# 第十章 数据库迁移、切换状态机与增量拆回

## 10.1 迁移总原则

- 离线迁移；
- 原库只读；
- 候选库独立构建；
- 不在生产运行中双写两个数据库；
- 不使用 `INSERT OR IGNORE` 或 `REPLACE` 静默处理重复；
- 保留主键、时间、BLOB、receipt、因果键、审计和迁移历史；
- 原生与扩展迁移顺序执行；
- 未知 schema、checksum 不匹配和数据差异一律阻止开闸。

## 10.2 迁移前只读盘点

必须采集：

1.  当前 commit、tag、`git describe`、工作区改动；
2.  Core/Host 构建身份和依赖锁定；
3.  Core 实际 DB_PATH；
4.  Host 当前 `AGENTRAG_EXT_DB`；
5.  文件身份和规范路径；
6.  原生 Schema 版本及 dirty 状态；
7.  `ext_schema_migrations` 版本、checksum 和 legacy alias；
8.  `sqlite_schema` 全部表、索引、视图、触发器和虚表；
9.  每张表行数、主键范围、关键哈希；
10. FTS、sqlite-vec 模块及索引完整性；
11. 外部文件、解析产物、附件和路径映射；
12. Outbox pending/leased/dead/blocked 数量；
13. 未决 Saga、上传、发布和删除回执；
14. 当前 WAL/SHM 状态和长读事务；
15. 备份可恢复性。

禁止将 v2.0 中历史数据库大小、文档数量或运行状态直接当作本次生产事实。

## 10.3 一致备份

在写入栅栏下：

1.  停止
    Core、Host、桌面启动器自动重启、解析、索引、定时任务、脚本和其他写入者；
2.  核验无活动写进程；
3.  处理或登记未决 lease、Saga 和远端副作用；
4.  按 SQLite Backup API 或经验证的一致快照方式备份两个源库；
5.  同步备份原件、附件、解析产物、路径配置、必要密钥和构建；
6.  生成 manifest、文件哈希和数据库完整性报告；
7.  在隔离目录实际还原一次，证明备份可用。

不得在连接仍活动且 WAL 未正确处理时，只复制 `.db`
主文件并把它当作完整备份。SQLite 官方文档说明 WAL
文件属于数据库持久状态的一部分；Backup API 可以生成一致快照。

## 10.4 候选共享库构建

建议从原生数据库的一致副本开始：

1.  复制/恢复原生数据库到候选路径；
2.  用对应 Core 构建确认并按需执行原生迁移；
3.  运行扩展 Store 的 shared 预检；
4.  由真实扩展迁移目录建立目标 `ext_*` schema；
5.  从只读扩展源库按显式列清单导入数据；
6.  保留扩展主键、BLOB、时间编码、审计、receipt、因果键和任务历史；
7.  核验 `ext_schema_migrations` 与实际迁移目录；
8.  恢复索引、触发器、视图和必要约束；
9.  对历史 `007` 触发器在 shared migrator
    中明确处理，禁止在每次启动时无意重放；
10. 用 Core 驱动验证 FTS/vec，用 Host 驱动验证扩展事实。

迁移工具不得把源扩展库作为可写目标。可以只读 ATTACH
或逐表流式读取，但写入只发生在候选库。

SQLite 官方明确：在 WAL 模式下，涉及多个 ATTACH
数据库的事务只保证各数据库文件自身的原子性，不保证多个文件作为一个整体原子提交。因此迁移工具不能依赖跨文件
ATTACH 事务实现生产级双库原子切换。

## 10.5 扩展迁移账本

保留现有 `ext_schema_migrations` 名称与语义。

不得将扩展版本号混入 Core 原生 migration 编号；不得无条件复制一份与目标
schema 不匹配的 migration ledger；不得忽略 checksum 差异；不得用空
checksum 自动修复未知迁移；不得在 Core/Host
两进程同时启动时并发执行迁移。

目标流程：

``` text
launcher 获得迁移锁
  ↓
Core 原生 Schema 检查/迁移
  ↓
Extension shared Store 检查
  ↓
Extension migrations 顺序执行
  ↓
Schema/对象/checksum 核验
  ↓
Core/Host 只读启动验证
  ↓
业务就绪
  ↓
解除写入栅栏
```

## 10.6 三层迁移校验

**对象层：**
表、列、类型、主键、唯一约束、外键、索引、触发器、视图、FTS5/vec
虚表、原生/扩展迁移账本。

**数据层：**
表级行数、主键集合、类型敏感哈希、NULL/空字符串/BLOB/时间编码、序列、receipt、Outbox
因果键、审计历史。

**语义层：** 生命周期
event/current、业务族成员和唯一发布头、观测版本与业务版本区分、关系两端身份及方向、附件父子关系/上传回执/清理状态、未决任务与
Saga、tenant/KB/document 作用域、RAG
资格和授权样本、原件/解析产物/路径映射。

必须分别执行：

``` sql
PRAGMA integrity_check;
PRAGMA foreign_key_check;
```

并执行应用级语义检查。`integrity_check` 通过不等于业务关系正确。

## 10.7 存储切换状态机

状态记录至少包括 storage generation、当前模式、数据库文件身份、Core/Host
build ID、native/extension schema version、migration
manifest/checksum、backup ID、first shared write
marker、最近验证结果和状态转换时间。

``` text
SEPARATE_ACTIVE
    ↓
MIGRATION_LOCKED
    ↓
BACKUP_VERIFIED
    ↓
SHARED_PREPARED
    ↓
SHARED_READONLY
    ↓
SHARED_ACTIVE
```

恢复状态：

``` text
ROLLBACK_LOCKED
    ↓
SHARED_SNAPSHOT_VERIFIED
    ↓
SPLIT_NATIVE_AND_EXTENSION
    ↓
SEPARATE_CANDIDATE_VERIFIED
    ↓
SEPARATE_ACTIVE
```

状态 manifest 必须位于可独立恢复的控制位置，并与数据库内的 storage
metadata
相互核对。不能只依赖待迁移数据库内部的一行状态来决定自己是否可启动。

任何状态不一致、文件身份不一致或迁移世代不一致都必须阻止写入。

## 10.8 首笔共享库真实写入前回滚

保持维护栅栏；停止候选；恢复已验证的原生库、扩展库、配置和文件资源；按旧构建启动；完整验证后解除栅栏。要求共享候选没有真实业务写入，世代记录可证明。

## 10.9 首笔共享库真实写入后增量拆回

必须通过实际演练，不能只写成理论流程。

1.  冻结 Core、Host、worker、启动器和脚本全部写入；
2.  对共享库和文件资源取得同一时点快照；
3.  记录当前 storage generation、回执、Outbox、Saga 和文件清单；
4.  用 Core 原生驱动从共享快照构建 native DB 副本；
5.  按受控对象清单移除扩展自有表、索引、视图和触发器，保留原生
    FTS/vec、原生迁移和原生触发器；
6.  用 Extension migrator 按正式 separate 模式迁移链构建 ext DB；
7.  从共享快照显式导出 `ext_*` 表和扩展迁移账本；
8.  检查扩展表是否存在不支持拆回的跨域外键或原生表依赖；
9.  重新核验两库行数、哈希、语义、回执和因果键；
10. 启动 separate 兼容构建进行只读验证；
11. 对未知远端副作用逐项对账；
12. 通过后发布新的 separate generation。

**拆回必须保留共享库切换后所有可读且已提交的原生和治理数据。**
不能简单恢复迁移前备份，否则会丢失切换后的新文档、标签编辑、生命周期事件和发布回执。

如果共享库本身已损坏且不能可靠读取，只能从最近通过恢复演练的快照重建，再使用独立审计和远端回执对账。实际
RPO 取决于快照与变更证据，不能承诺所有损坏场景 RPO=0。

# 第十一章 实施阶段与工作流程

## 11.1 阶段总览

| 阶段 | 名称               | 目标                                     |
|------|--------------------|------------------------------------------|
| P0   | 源码与运行基线审计 | 确认实际代码、SQLite、数据和权限边界     |
| P1   | 治理事实读模型     | 先在双库模式下统一产品数据来源           |
| P2   | 标签去投影         | 停止治理标签作为事实的重复表达           |
| P3   | Shared 原型        | 实现单库连接、迁移、只读适配和双驱动验证 |
| P4   | 迁移与恢复工具     | 完成离线合库、三层校验、状态机和增量拆回 |
| P5   | 联合验收           | 性能、RAG、附件、修订、桌面与故障测试    |
| P6   | 生产切换           | 维护窗口切换、观察和正式验收             |
| P7   | 旧架构退役         | 归档旧库、移除不再需要的兼容代码         |

## 11.2 P0：源码与运行基线审计

工作内容：

- 重新核对分支、HEAD、tag 祖先关系；
- 检查工作区未提交改动，不覆盖已有工作；
- 确认 Core/Host 真实构建与运行版本；
- 确认实际数据库路径与文件身份；
- 列出原生与扩展全部表、索引、触发器、视图、虚表；
- 审查两套迁移历史和 checksum；
- 审查 `ViewNative`、ATTACH 和所有 `weknora.` 限定查询；
- 审查所有跨进程调用和写事务持有点；
- 修复/验证 C-10 严格标签读取；
- 采集 Core/Host SQLite runtime version、source ID 和 PRAGMA；
- 检查 WAL-reset 修复；
- 建立标签投影生产者、消费者和受管标签清单；
- 建立文件资源、附件、parser scratch 和路径映射清单；
- 复现 v2.0 记录的 Windows 测试失败并归类。

P0 交付：

``` text
docs/evidence/unified-db-baseline.md
docs/evidence/sqlite-driver-compatibility.md
docs/evidence/tag-projection-consumer-inventory.md
docs/evidence/cross-process-write-lock-audit.md
docs/evidence/native-extension-schema-inventory.md
```

放行条件：所有待迁移对象、调用路径、驱动版本和在途代码改动可定位；C-10
不再被错误标记为已关闭。

## 11.3 P1：治理事实读模型

工作内容：

- 建立 `DocumentGovernanceView` 契约；
- 工作台生命周期、发布头、关系、附件摘要直接读取事实；
- 阅读中心同源展示原件、解析、历史和关联；
- 统一列表/计数/标题批量读取；
- 加入治理健康、未核验和降级原因；
- 缓存按授权范围和事实版本隔离；
- 保持 separate 模式，不先迁移数据库。

放行条件：工作台和阅读中心不再依赖 `gov:*`
标签推断状态；授权、分页、排序和结果语义通过回归。

## 11.4 P2：标签去投影

工作内容：

- 修复严格标签读取；
- 盘点全部标签消费者；
- 逐类停止生命周期、版本族和关系投影；
- 保留原生业务标签；
- 保留失败历史与映射审计；
- 对必须保留的兼容投影采用受控增量写入；
- 完成标签漂移和消费者归零报告。

放行条件：人工业务标签无丢失，治理状态展示与事实一致，已退役投影不再执行全量标签替换。

## 11.5 P3：Shared 原型

工作内容：

- Store 显式支持 separate/shared；
- 保留当前默认 separate；
- shared 路径来源统一；
- 校验实际文件身份；
- Core/Extension migrator 顺序执行；
- `ViewNative` 在 shared 下使用同库固定只读查询，不对同一文件再 ATTACH；
- SQL 表限定符适配；
- Host 原生只读连接；
- Host 扩展写入边界检查；
- SQLite 双驱动和 WAL 测试；
- 启动器状态与健康检查。

放行条件：相同夹具在 separate/shared
下返回相同结果，权限相同，原生索引正常，常规运行不再对同一个文件自
ATTACH。

## 11.6 P4：迁移与恢复工具

工作内容：

- 离线备份；
- 候选库构建；
- 扩展数据显式装载；
- Schema/行数/哈希/语义核验；
- 迁移世代；
- 启动状态机；
- 首笔真实写入前回滚；
- 首笔真实写入后增量拆回；
- 外部文件和副作用对账；
- 失败注入与重复执行。

放行条件：在旧版本和代表性真实副本上演练通过，生成完整报告、恢复耗时和
RPO/RTO 数据。

## 11.7 P5：联合验收

范围：Core/Host 构建和测试、Linux race、SQLite
混合写入、WAL/checkpoint、生命周期、版本族和发布、附件及 30
天保留、反馈到正式修订、工作台和阅读中心、RAG/Agent/MCP、真实桌面、zh-CN/en-US、备份恢复和拆回。

放行条件：第十二章全部 P0/P1 门槛通过。

## 11.8 P6：生产切换

- 约定维护窗口；
- 完整冻结写入者；
- 一致备份；
- 构建 shared 候选；
- 只读验收；
- 发布 storage generation；
- 启动 Core；
- 启动 Host；
- 业务健康检查；
- 解除写入栅栏；
- 观察一个完整日常工作周期；
- 24 小时任务至少观察一次真实执行；
- 记录实际性能、故障和恢复数据。

## 11.9 P7：旧架构退役

满足稳定运行、备份恢复、升级兼容和业务验收后：

- `agentrag_ext.db` 转为只读归档；
- 根据留存政策保留，不立即删除；
- 移除不再使用的跨库 `ATTACH` 逻辑；
- 移除旧标签投影生产者/消费者；
- 清理不再使用的 separate 兼容代码需另行评审；
- 更新 `PROJECT_CONTEXT.md`、`TASK_BACKLOG.md`、`PATCHES.md`
  和部署文档。

# 第十二章 验证矩阵与量化验收标准

## 12.1 数据库和驱动

| ID    | 测试        | 通过标准                                                  |
|-------|-------------|-----------------------------------------------------------|
| DB-01 | 文件身份    | Core/Host 打开同一规范化路径和 OS 文件身份                |
| DB-02 | SQLite 版本 | 两驱动运行时版本/source ID 已记录，WAL-reset 修复状态明确 |
| DB-03 | PRAGMA      | 每类连接实际值与批准配置一致                              |
| DB-04 | WAL         | 双进程写入、checkpoint、崩溃恢复通过                      |
| DB-05 | FTS5        | 原生 FTS 虚表和查询通过                                   |
| DB-06 | sqlite-vec  | 原生向量模块加载、索引完整性和检索通过                    |
| DB-07 | Store       | shared 模式拒绝错误路径、空库和未知 Schema                |
| DB-08 | 只读        | Host 原生只读连接写入失败                                 |
| DB-09 | 写边界      | Host 不执行原生表 DML/DDL                                 |
| DB-10 | 迁移        | Core/Extension 迁移顺序执行且互不覆盖                     |

## 12.2 标签与治理

| ID     | 场景          | 通过标准                    |
|--------|---------------|-----------------------------|
| TAG-01 | 文档无标签    | 成功返回空数组              |
| TAG-02 | 标签查询故障  | 明确失败，不返回成功空数组  |
| TAG-03 | 权限不足      | 不回退旧 DTO，不泄漏标签    |
| TAG-04 | 路由缺失      | 仅明确缺路由时执行受控兼容  |
| TAG-05 | UI 与投影并发 | 人工业务标签不丢失          |
| TAG-06 | 生命周期变化  | UI 状态来自事实，不依赖标签 |
| TAG-07 | 版本族变化    | 发布头来自业务族事实        |
| TAG-08 | 关系变化      | 方向和端点来自关系事实      |
| TAG-09 | 投影退役      | 已退役类型不再领取/生产     |
| TAG-10 | 历史失败任务  | blocked/dead 原因和回执保留 |

## 12.3 事务与跨进程

| ID    | 场景             | 通过标准                             |
|-------|------------------|--------------------------------------|
| TX-01 | 生命周期事务     | event/current/audit 一致             |
| TX-02 | 审计失败         | 关键治理事务回滚                     |
| TX-03 | Outbox 重复消费  | 幂等，不重复产生事实                 |
| TX-04 | ACK 丢失         | 可按因果键对账                       |
| TX-05 | 写锁等待环       | 不存在持有写事务同步等待另进程写同库 |
| TX-06 | Core/Host 并发   | 无未处理 BUSY/LOCKED、无丢失         |
| TX-07 | 修订发布未知结果 | 先对账，不重复创建                   |
| TX-08 | 附件删除未知结果 | 先对账，不重复破坏性删除             |
| TX-09 | 进程崩溃         | 重启后任务可恢复                     |
| TX-10 | 状态世代不一致   | 启动拒绝写入                         |

## 12.4 业务流程

| 方向     | 关键用例                                                 |
|----------|----------------------------------------------------------|
| 生命周期 | pending、scheduled、生效、过期、stale、日期冲突、重试    |
| 版本     | 候选、确认、发布、替代、拆分、废止、唯一发布头           |
| 关系     | amends、supplements、supersedes、interprets 的方向与证据 |
| 附件     | 提取、候选绑定、确认、换版、父件失效、下载权限、清理期限 |
| 反馈     | 来源绑定、审核、隔离、指导知识、撤回                     |
| 修订     | 提案、审核、原件绑定、解析索引、发布、旧版退出           |
| 阅读     | 原件、解析、历史、双窗、附件、关联、返回位置             |
| RAG      | 当前版本、历史版本、失效文档、跨库、撤权、Host 不可用    |

## 12.5 RAG 与 Agent

- active 正控；
- scheduled 未到期不可提前放行；
- stale 不作为普通有效证据；
- 已替代旧版不能冒充当前版本；
- 附件不能绕过父件权限和有效性；
- 历史阅读不自动获得当前问答资格；
- Host 断开时受检索门禁路径不应调用生成；
- 超过 10,000 文档或 1 MiB 边界时明确拒绝，不截断后放行；
- Bridge 继续遵守 500 ms 硬超时；
- 模型和重排输入均可追溯。

## 12.6 性能对照

必须比较三组：

A. 原始 separate 基线；
B. 治理读模型与标签去投影后的 separate；
C. shared 单数据库。

同一 commit、同一硬件、同一数据、同一模型/索引参数。每组至少 3
轮，覆盖冷启动和热态。使用脱敏代表性数据和 1k/10k 文档夹具。

采集工作台 P50/P95/P99、列表 API 调用数、治理查询延迟、Core/Host
写吞吐、BUSY/LOCKED 次数、写锁等待与事务时长、WAL
大小/checkpoint/恢复时间、RAG
检索及门禁延迟、Recall@5/10、MRR、CPU/内存/磁盘峰值、迁移停机时间、备份与拆回时间。

建议放行线：

| 指标                   | 门槛                                           |
|------------------------|------------------------------------------------|
| 关键接口 P95           | 相比同机对照退化不超过 10%，或逐项说明并获批准 |
| 未处理 BUSY/LOCKED     | 0                                              |
| 数据丢失/重复治理事实  | 0                                              |
| 生命周期误放行         | 0                                              |
| 越权检索               | 0                                              |
| 错误版本作为当前证据   | 0                                              |
| 业务标签被治理投影覆盖 | 0                                              |
| 已退役投影继续生产     | 0                                              |
| Bridge                 | 保持现有 500 ms 硬超时契约                     |
| RAG                    | Recall@10 不低于可复现基线，差异有归因         |
| 恢复                   | 首笔共享库真实写入后的拆回演练通过             |

性能收益不能预先保证。若 shared
造成写锁、WAL、延迟或恢复风险超过门槛，继续 separate
运行并修复，不能跳过门禁。

# 第十三章 风险清单与应对

| 风险                 | 等级 | 应对                                           |
|----------------------|------|------------------------------------------------|
| 迁移数据丢失         | 极高 | 一致备份、显式清单、类型敏感哈希、语义核验     |
| 双驱动 WAL 不兼容    | 极高 | 运行时版本/source ID、修复状态、双进程压力测试 |
| 原生虚表不可用       | 高   | Core 原生驱动检查 FTS/vec，不用 Host 驱动假设  |
| 写锁竞争             | 高   | 短事务、队列、退避、混合负载测试               |
| 跨进程等待环         | 极高 | 禁止持锁同步等待、调用链审计                   |
| 标签读取误判空       | 极高 | 严格 Repository 读取和故障注入                 |
| 标签全量覆盖         | 高   | 停投影、增量受控、业务标签保护                 |
| 原生权限旁路         | 极高 | 受原生授权聚合入口、三元组校验                 |
| 启动器误开空库       | 极高 | 文件身份、Schema、世代校验，失败关闭           |
| 迁移并发             | 高   | 启动器单一迁移锁，顺序执行                     |
| 旧任务重复执行       | 高   | 保留 receipt、幂等键和远端对账                 |
| 拆回遗漏增量         | 极高 | 同快照拆分、真实写入演练                       |
| 上游升级冲突         | 中高 | 最小原生补丁、独立 migration、升级回归         |
| 文件资源与数据库错位 | 高   | 配套文件清单、哈希和路径映射                   |

# 第十四章 生产切换、监控和回滚

## 14.1 切换前清单

- [ ] 当前 commit、tag 关系、工作区状态已冻结；
- [ ] Core/Host build ID 已记录；
- [ ] 两驱动 runtime version/source ID 已确认；
- [ ] WAL-reset 修复状态已证明；
- [ ] Schema 和迁移 checksum 无异常；
- [ ] 标签严格读取和投影退役通过；
- [ ] 原生业务标签完整；
- [ ] 文件和解析产物清单完整；
- [ ] Outbox、lease、Saga、receipt 已盘点；
- [ ] 备份已还原演练；
- [ ] shared 候选只读验收通过；
- [ ] 首笔真实写入后拆回演练通过；
- [ ] RTO/RPO 由实际演练确定并获批准；
- [ ] RAG/Agent/桌面联合回归通过；
- [ ] 维护窗口和回滚责任人已确认。

## 14.2 切换后观察

至少观察一个完整日常工作周期，24 小时任务至少观察一次真实执行。

监控：

- Core/Host readiness 和业务 readiness；
- DB 文件身份和 storage generation；
- SQLite BUSY/LOCKED；
- 写事务等待与持续时间；
- WAL/SHM 大小；
- checkpoint 进度；
- Host 治理健康；
- Outbox pending/leased/dead/blocked；
- 标签退役任务；
- 生命周期 reconcile；
- 附件回收；
- 修订发布回执；
- RAG 门禁超时和拒绝原因；
- 工作台首屏和阅读中心错误。

## 14.3 回滚规则

- 切换前无真实写入：恢复匹配的双库备份及旧配置。
- 共享库已有写入：冻结后从同一快照拆出 native/ext
  两库，保留所有可读的已提交数据。
- 共享库不可读：从最近通过恢复演练的快照重建，基于独立回执/审计对账，并明确数据损失窗口。
- 未知外部副作用：先人工/自动对账，不能盲目重放上传、发布和删除。
- 回滚目标必须是验证过的 separate 兼容构建，不能默认旧二进制兼容新
  Schema。

# 第十五章 交付物、项目管理与变更控制

## 15.1 交付文件

建议形成：

``` text
docs/
├── design/
│   ├── unified-data-architecture-v2.1.md
│   ├── unified-data-ownership-v2.1.md
│   ├── unified-tag-governance-v2.1.md
│   ├── document-governance-view-v1.0.md
│   └── ADR-unified-database.md
├── migration/
│   ├── unified-db-preflight.md
│   ├── unified-db-migration-tool.md
│   ├── unified-db-cutover-runbook.md
│   ├── unified-db-incremental-splitback.md
│   └── unified-db-rollback.md
└── evidence/
    ├── unified-db-baseline.md
    ├── sqlite-driver-compatibility.md
    ├── tag-projection-consumer-inventory.md
    ├── cross-process-write-lock-audit.md
    ├── unified-db-migration-report.md
    ├── unified-db-performance-report.md
    ├── unified-db-governance-regression.md
    └── unified-db-production-acceptance.md
```

项目状态同步：

- `PROJECT_CONTEXT.md`：记录冻结架构和已验证事实；
- `TASK_BACKLOG.md`：记录阶段、任务、阻塞和验收；
- `PATCHES.md`：记录原生改动、上游对应位置、补丁原因和升级策略；
- `BASELINE.txt`：记录 commit、tag、构建和依赖；
- 每个阶段保留测试日志、SQL 报告和桌面验收证据。

## 15.2 变更控制

以下事项必须单独 ADR 或重新评审：

- Core/Host 进程合并；
- 原生与扩展表所有权变化；
- Bridge v1 协议破坏性变化；
- 跨域 ACID 事务；
- SQLite 驱动统一或版本大幅升级；
- `synchronous` 降级；
- 生命周期状态枚举变化；
- 原件观测版本与业务版本族语义变化；
- 删除历史标签或审计；
- 取消 Outbox/Saga；
- 更改 RAG fail-closed 行为。

本方案冻结后，实施者不得在普通修复中顺手改变上述边界。

# 第十六章 当前源码基线、历史验证与未验证事项

## 16.1 v2.0 审查记录（历史证据）

v2.0 文件记录的审查信息：

- 分支：`sync/v0.9.1`；
- HEAD：`e263b528e5fccbae438a32a14470e8747d5f8c1f`；
- `git describe`：`batch6-126-ge263b528e`；
- `BASELINE.txt` 记录 WeKnora v0.9.0 / `f17ee8a`；
- 本地 `v0.9.1` tag 经 Git 核对并非该 HEAD 祖先；
- 首发验证面为 Core 与 Host 同在 WSL2 Ubuntu、数据库位于 ext4；Windows
  原生双进程另验。

这些记录必须在 P0 重新确认，不能直接视为当前部署状态。

## 16.2 v2.0 记录的测试结果

| 检查                                                           | v2.0 历史结果                                                                                                                                                |
|----------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `git rev-parse HEAD`、`git describe`、`git status`、`git diff` | 退出 0；首轮记录 46 个跟踪文件改动、13 个未跟踪文件                                                                                                          |
| `git diff --check`                                             | 退出 0；有 LF/CRLF 提示                                                                                                                                      |
| Extensions `go list -deps`                                     | 退出 0；未发现 WeKnora internal 依赖                                                                                                                         |
| Extensions `go build -mod=readonly ./...`                      | 退出 0                                                                                                                                                       |
| Extensions `go vet -mod=readonly ./...`                        | 退出 0                                                                                                                                                       |
| `gofmt -l .`                                                   | 无输出                                                                                                                                                       |
| `check_module_boundary.py`                                     | 首次超时；复跑通过，332 个 import                                                                                                                            |
| Python scripts unittest                                        | 58 项通过，4 项因平台/选择性集成门槛跳过                                                                                                                     |
| `go test -mod=readonly ./... -count=1`                         | 退出 1；`business`、`corrections`、`parser` 出现 Windows 文件发布/renameat 句柄错误及解析归档 503；若干 store/taggov/outbox/management/host/retrieval 包通过 |

以上是 v2.0 文件记录，不是 v2.1 实施后的测试结果。P0 必须在当前 commit
重跑，并区分环境问题、代码缺陷和真实回归。

## 16.3 尚未验证

v2.0 明确未验证：

- 上游完整构建与测试；
- Linux race；
- shared 混合写负载；
- 合库迁移和增量拆回；
- 真实 RAG/LLM；
- 前端构建；
- Windows 桌面部署；
- 生产数据库只读盘点；
- 实际运行二进制的 SQLite WAL-reset 修复状态。

v2.1 继续把这些列为实施门禁，不得写成已通过。

# 第十七章 最终冻结决议

## 17.1 架构决议

| ADR    | 决议                                            | 状态 |
|--------|-------------------------------------------------|------|
| ADR-01 | 生产长期目标为单物理数据库 `weknora.db`         | 冻结 |
| ADR-02 | 保留 Native / Governance 双逻辑业务域           | 冻结 |
| ADR-03 | 首发保留 Core / Host 两进程                     | 冻结 |
| ADR-04 | 扩展业务表继续使用 `ext_` 前缀                  | 冻结 |
| ADR-05 | Core 写原生表，Host 写扩展表                    | 冻结 |
| ADR-06 | 原生与扩展迁移历史分别管理                      | 冻结 |
| ADR-07 | Bridge v1 保留                                  | 冻结 |
| ADR-08 | Outbox、Saga、receipt 和对账按业务需要保留      | 冻结 |
| ADR-09 | 治理事实不以原生标签作为权威来源                | 冻结 |
| ADR-10 | `DocumentGovernanceView` 作为统一逻辑读模型     | 冻结 |
| ADR-11 | 不将共享数据库文件误认为跨进程全局事务          | 冻结 |
| ADR-12 | shared 必须通过双驱动 WAL、虚表、负载和拆回门禁 | 冻结 |
| ADR-13 | separate 作为迁移兼容与回滚模式保留             | 冻结 |
| ADR-14 | 不改变现有 RAG 核心算法和 fail-closed 原则      | 冻结 |
| ADR-15 | 文件原件与解析产物继续独立存储                  | 冻结 |

## 17.2 正式实施顺序

``` text
P0 源码/运行/驱动审计 + C-10 修复
  ↓
P1 DocumentGovernanceView
  ↓
P2 标签去投影
  ↓
P3 Shared 原型与 SQLite 准入
  ↓
P4 合库工具、切换状态机、增量拆回
  ↓
P5 业务/安全/性能/桌面联合验收
  ↓
P6 生产切换与稳定观察
  ↓
P7 旧库归档和兼容代码退役
```

## 17.3 最终完成定义

只有同时满足以下条件，专项才可标记完成：

- Core 和 Host 访问同一个经过身份校验的 `weknora.db`；
- 原生与扩展 Schema 仍可分别追溯；
- `ext_` 表所有权清晰；
- 常规运行不再需要跨库 ATTACH；
- 标签读取错误不会伪装为空标签；
- 治理事实展示不再依赖标签投影；
- 原生业务标签、权限和筛选语义保持完整；
- 生命周期、版本、关系、附件、反馈和修订闭环通过；
- RAG/Agent/MCP 的授权和 fail-closed 不退化；
- 双驱动 WAL 和原生虚表验证通过；
- 混合负载无数据丢失和未处理写锁错误；
- 首笔共享库真实写入后的增量拆回演练通过；
- 备份、RTO/RPO 和生产恢复流程有证据；
- Windows 桌面端真实验收通过；
- 上游升级回归和项目文档同步完成。

**最终目标：让 LanRAG-Next
建立在统一业务数据底座之上，同时保持原生能力与治理能力的模块化边界。单库解决数据分散问题，双逻辑域解决职责问题，Core/Host
双进程解决演进与隔离问题，`ext_` 前缀解决扩展 Schema
的所有权和上游兼容问题。**

------------------------------------------------------------------------

# 附录 A：SQLite 官方依据

1.  SQLite WAL：<https://www.sqlite.org/wal.html>。WAL
    的单写者、checkpoint、长读事务、同主机约束和 WAL-reset bug
    版本说明。
2.  SQLite Online Backup
    API：<https://www.sqlite.org/backup.html>。一致快照与在线备份行为。
3.  SQLite ATTACH
    DATABASE：<https://www.sqlite.org/lang_attach.html>。WAL 模式下多个
    ATTACH 数据库的事务不保证跨文件整体原子提交。
4.  SQLite
    PRAGMA：<https://www.sqlite.org/pragma.html>。`synchronous`、`busy_timeout`、`foreign_keys`、`query_only`
    等连接级设置及其语义。
5.  SQLite 3.51.3 Release
    Log：<https://www.sqlite.org/releaselog/3_51_3.html>。WAL-reset bug
    修复记录。

# 附录 B：实施前命令清单（建议）

以下命令用于 P0 采集，不代表本方案已经执行：

``` bash
# Git 基线
git rev-parse HEAD
git describe --tags --always
git status --short --untracked-files=all
git diff --check
git diff --stat

# Core / Host 实际构建与依赖
go list -m all
go env GOMOD GOWORK
go test ./...

# SQLite runtime（必须分别通过 Core 和 Host 的真实连接采集）
SELECT sqlite_version();
SELECT sqlite_source_id();
PRAGMA compile_options;
PRAGMA journal_mode;
PRAGMA synchronous;
PRAGMA busy_timeout;
PRAGMA foreign_keys;
PRAGMA wal_autocheckpoint;

# 数据库对象盘点
SELECT type, name, tbl_name, sql
FROM sqlite_schema
ORDER BY type, name;

# 完整性
PRAGMA integrity_check;
PRAGMA foreign_key_check;
```

实际生产数据库盘点应通过只读连接执行；命令、输出和数据文件必须保存在受控本机目录，不得把文档正文、凭据或敏感知识库内容上传到公开日志。

------------------------------------------------------------------------

**文档状态：实施冻结版。**

冻结范围为目标架构、业务边界、数据所有权、迁移原则、验证门槛和阶段顺序。具体
DDL、配置值、生产数据数量、迁移执行时间及最终 RTO/RPO，必须在 P0/P4/P5
的实际证据形成后填写。本文不代表已完成代码改造、数据库迁移、部署或生产验收。
