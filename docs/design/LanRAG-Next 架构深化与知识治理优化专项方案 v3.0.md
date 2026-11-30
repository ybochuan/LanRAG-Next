# LanRAG-Next 架构深化与知识治理优化专项方案 v3.0

**版本：** v3.0  
**编制日期：** 2026-11-30  
**项目：** LanRAG-Next  
**审查基线：** `sync/v0.9.1`  
**基线提交：** `05d50e66c3014605a1cca113c110038be6d5cfc3`  
**方案性质：** 架构优化与信息治理专项  
**实施原则：** 保留现有功能、渐进式重构、单库优先、兼容上游、可验证交付。

---

# 一、项目背景

## 1.1 项目发展阶段

LanRAG-Next 已经从 WeKnora 的功能增强项目，逐步发展为具有独立信息治理能力的本地知识管理系统。

此前已经完成或建立的主要能力包括：

1. 桌面端单物理 SQLite 数据库。
2. Core / Host 双进程运行架构。
3. Native / Governance 双逻辑业务域。
4. 文档生命周期管理。
5. 文档版本族及关系管理。
6. 附件管理与文档关联。
7. 文档阅读中心。
8. 治理标签及检索范围控制。
9. 反馈审核与文档修订基础流程。
10. 入库终态 Hook 与治理事件处理。
11. 后台 Outbox 和任务监督。
12. 本地模型管理与资源检测。

当前主要矛盾已经不再是基础功能是否能够运行，而是各业务能力之间能否保持一致，以及系统规模增长后能否继续稳定运行。

## 1.2 本次专项的核心判断

现阶段不应该重新建设数据库架构，也不应该大规模替换原生 WeKnora。

需要解决的是以下六个问题：

- 单库架构的实际收益尚未完全释放。
- 治理事实存在多种表达形式。
- 检索、溯源和阅读等模块的治理判断需要统一。
- 入库对账与后台任务需要进一步增量化。
- 前端工作台及业务领域存在职责集中问题。
- RAG 质量评估与反馈修订闭环尚需完善。

因此，本次专项定位为：

**在现有架构基础上，完成信息治理收敛、检索链路优化、运行可靠性增强、产品体验完善和知识智能化提升。**

## 1.3 专项总体目标

建立一套：

- 单库运行。
- 双进程隔离。
- 统一治理事实。
- 可信检索。
- 可追溯证据。
- 可管理生命周期。
- 可验证知识修订。
- 可持续合并上游。

的本地智能知识管理系统。

---

# 二、现状与架构基线

## 2.1 当前架构

```text
LanRAG-Next
│
├── Desktop Runtime
│   ├── Wails
│   ├── WebView2
│   ├── 进程管理
│   └── 安装升级
│
├── Frontend
│   ├── 知识库
│   ├── 文档工作台
│   ├── 阅读中心
│   ├── RAG / Agent
│   └── 模型管理
│
├── Core
│   ├── WeKnora 原生业务
│   ├── 文档解析
│   ├── 索引
│   ├── ACL
│   ├── 检索
│   ├── 重排序
│   └── 问答
│
├── Host
│   ├── Lifecycle
│   ├── Family
│   ├── Relation
│   ├── Revision
│   ├── Feedback
│   ├── Retrieval Policy
│   ├── Provenance
│   ├── Outbox
│   └── Worker Supervisor
│
└── Database
    └── weknora.db
        ├── Native Domain
        └── Governance Domain
```

## 2.2 已经确定的架构决策

以下决策继续有效，不在本专项中重新讨论：

| 事项 | 冻结决策 |
|---|---|
| 数据库 | 单物理 SQLite |
| 业务域 | Native + Governance |
| 运行架构 | Core + Host 双进程 |
| 扩展表 | `ext_` 前缀 |
| 数据库模式 | WAL |
| Core 定位 | 原生业务与基础能力 |
| Host 定位 | 信息治理与扩展业务 |
| Bridge | 稳定 DTO、HTTP 通信 |
| 上游关系 | 尽量保持 WeKnora 薄补丁 |
| 桌面端 | 主要交付形态 |
| 历史数据 | 不进行无必要的全量回测 |

## 2.3 代码审查证据边界

本方案依据以下源码及项目材料形成：

- `extensions/host/application.go`
- `extensions/host/runtime.go`
- `extensions/host/supervisor.go`
- `extensions/ingest/reconcile.go`
- `extensions/retrieval/policy.go`
- `extensions/retrieval/attachments.go`
- `extensions/provenance/policy.go`
- `extensions/store/shared.go`
- `extensions/management/list.go`
- `extensions/business/service.go`
- `extensions/modelsupervisor/manager.go`
- `extensions/modelsupervisor/http.go`
- `frontend/src/views/lifecycle/LifecycleView.vue`
- `frontend/src/views/document-reader/`
- `docs/evidence/`
- `PROJECT_CONTEXT.md`
- `TASK_BACKLOG.md`
- `PATCHES.md`

注意：本次审查为远程分支定向源码审查，并未完整执行本地构建、全量测试和压力测试。

本方案将问题分为四种状态：

| 类型 | 含义 |
|---|---|
| 已实现事实 | 当前源码可以确认 |
| 已确认限制 | 当前实现存在的能力边界 |
| 待验证风险 | 源码存在潜在问题，尚未复现 |
| 目标设计 | 本专项计划实现的能力 |

不得将目标设计提前标记为已完成。

---

# 三、总体目标架构

## 3.1 架构演进原则

本次不改变双进程和单物理数据库，而是完善各层职责。

```text
┌──────────────────────────────────────────┐
│              Desktop Runtime             │
│          Wails / WebView2 / Windows       │
└────────────────────┬─────────────────────┘
                     │
┌────────────────────▼─────────────────────┐
│                Frontend                   │
│                                          │
│ Knowledge Base / Workbench / Reader      │
│ RAG / Agent / Model Supervisor           │
└────────────────────┬─────────────────────┘
                     │
          ┌──────────┴──────────┐
          │                    │
┌─────────▼─────────┐ ┌────────▼──────────┐
│       Core        │ │       Host        │
│                   │ │                   │
│ Native Business   │ │ Governance        │
│ Ingestion         │ │ Lifecycle         │
│ Parsing           │ │ Family            │
│ Indexing          │ │ Relation          │
│ ACL               │ │ Revision          │
│ Retrieval         │ │ Feedback          │
│ Agent             │ │ Provenance        │
│                   │ │ Retrieval Policy  │
│ Thin Hooks        │ │ Outbox / Workers  │
└─────────┬─────────┘ └────────┬──────────┘
          │                    │
          └──────────┬─────────┘
                     │
┌────────────────────▼─────────────────────┐
│               weknora.db                  │
│                                          │
│ Native Domain      Governance Domain     │
│ 原生业务表          ext_*                 │
│ 原生索引            治理事实               │
│ 文档与分块          审计与事件             │
│ 向量                Outbox                │
└──────────────────────────────────────────┘
```

## 3.2 各层职责

### Core

负责：

- 原生知识库。
- 原件管理。
- 文档解析。
- 分块和索引。
- Embedding。
- 原生 ACL。
- 检索候选生成。
- 原生问答和 Agent。
- 必要的薄 Hook。

禁止：

- 直接决定治理生命周期。
- 绕过 Host 修改治理事实。
- 将治理规则重复实现到原生业务中。
- 将治理数据库操作扩散到原生业务代码。

### Host

负责：

- 生命周期。
- 版本族。
- 文档关系。
- 附件治理。
- 修订发布。
- 反馈审核。
- 检索许可。
- 证据溯源。
- 任务调度。
- 治理审计。

禁止：

- 直接修改 Native 原生表。
- 绕过 Core 原生授权扩大检索范围。
- 在数据库事务内等待远程 HTTP。
- 将 LLM 判断作为正式治理事实。

### Frontend

负责：

- 业务展示。
- 用户交互。
- 阅读与研读。
- 治理任务处理。
- 问答和反馈。

不负责：

- 维护治理事实。
- 自行计算全库文档排序。
- 直接判断制度是否有效。
- 将缓存作为最终许可依据。

---

# 四、专项一：统一治理事实与判断体系

优先级：P1  
目标：消除不同业务模块对同一文档的不同理解。

## 4.1 建立统一文档治理模型

建议形成：

`DocumentGovernanceView`

包含七类信息：

| 维度 | 内容 |
|---|---|
| Identity | 文档身份、租户、知识库 |
| Content | 原件、解析产物、分块、指纹 |
| Lifecycle | 状态、生效时间、失效时间 |
| Version | 业务版本族、正式版本 |
| Relation | 附件、补充、解释、废止等关系 |
| Evidence | 来源、证据资格、检索许可 |
| Governance | 反馈、审核、修订、审计 |

注意：

统一读模型不意味着合并所有数据库表。

底层仍然保持领域独立，统一的是查询契约和展示语义。

## 4.2 统一治理判断原语

新增或整理：

```text
extensions/governance/policy/
├── identity.go
├── lifecycle.go
├── effective_date.go
├── publication.go
├── dependency.go
├── attachment.go
└── reason.go
```

将重复的基础判断提取出来：

- 文档是否存在。
- 文档是否属于当前知识库。
- 生命周期是否可读。
- 生效日期是否满足。
- 是否存在待发布替代版本。
- 是否存在无效依赖。
- 附件父件是否有效。
- 来源版本是否发生变化。

但不同业务场景不能使用完全相同的授权规则。

必须分别保留：

1. 阅读许可。
2. 普通检索许可。
3. 历史版本研读许可。
4. 正式制度引用资格。
5. 修订和发布操作权限。

核心原则：

**可阅读不等于可检索，可检索不等于可作为现行制度依据。**

## 4.3 统一错误原因

所有治理判断使用稳定的机器可读原因码：

```text
source_unknown
source_inactive
source_not_effective
source_changed
source_dependency_invalid
publication_pending
attachment_parent_invalid
permission_denied
source_unverified
```

前端负责将原因码映射为中文提示，避免不同接口使用不同语言描述同一问题。

## 4.4 验收

- 检索和溯源的基础治理判断保持一致。
- 历史版本不因普通检索路径而意外放行。
- 未知状态采用 fail-closed。
- 所有拒绝结果具有明确原因。
- 原有业务接口保持兼容。

---

# 五、专项二：Shared Retrieval Fast Path

优先级：P1  
目标：释放单物理数据库的检索性能优势。

## 5.1 当前问题

目前部分检索治理路径仍然需要通过 Core HTTP 获取原生元数据。

已审查到的实现包括：

- `extensions/retrieval/attachments.go`
- `extensions/weknora/attachment_read.go`
- `internal/extensionbridge/client.go`

当前存在每批 100 份文档、串行读取以及额外父件核验的调用路径。

Bridge 请求预算为 500ms。

随着文档规模增长，跨进程调用可能成为检索门禁的性能瓶颈。

## 5.2 目标架构

在 Shared Database 模式下：

```text
Core
 │
 │ 已经经过原生 ACL 的候选文档
 ▼
Host Retrieval Policy
 │
 ▼
SQLite Read Snapshot
 ├── Native Metadata
 ├── Governance State
 ├── Version
 ├── Relations
 └── Attachments
 │
 ▼
Policy Evaluation
 │
 ▼
Allowed Document Set
 │
 ▼
Core Retrieval
```

## 5.3 实施要求

1. Core 仍然是原生授权的权威来源。
2. Host 不得通过本地 SQL 扩大 Core 授权范围。
3. Native 数据只能通过只读路径访问。
4. 治理事实与原生元数据尽量在同一个一致性读快照中核验。
5. 需要核实来源新鲜度和版本指纹。
6. 不满足核验条件时，回退到原有权威 HTTP 核验路径。
7. 不允许使用未经验证的缓存替代实时许可。
8. 查询失败时继续 fail-closed。

## 5.4 兼容实施

采用三阶段：

**阶段 A：Shadow**

新旧路径同时执行，只比较结果，不改变正式检索许可。

**阶段 B：受控启用**

在等价性验证通过的知识库中启用新路径。

**阶段 C：默认路径**

确认性能、权限和异常处理均达标后，再将 Shared Fast Path 作为默认路径。

保留原 HTTP 路径作为兼容和故障回退机制。

## 5.5 验收

- 新旧许可结果一致率 100%。
- 跨租户错误放行 0。
- 已失效制度错误放行 0。
- 版本替代和附件父件规则保持一致。
- 10,000 文档规模下达到约定的检索延迟目标。
- 数据库故障时能够安全拒绝或回退。

性能目标：

| 指标 | 目标 |
|---|---:|
| 热态 P95 | ≤200ms |
| 典型检索门禁 | ≤100ms |
| 许可等价性 | 100% |
| 权限错误放行 | 0 |

上述为目标值，需要先建立实际基线。

---

# 六、专项三：标签投影治理与退役

优先级：P1  
目标：消除治理事实和原生标签的重复表达。

## 6.1 最终原则

治理事实是唯一权威来源。

原生人工标签继续用于：

- 主题分类。
- 部门分类。
- 用户自定义分类。
- 业务检索辅助。

不再将治理状态、业务版本族和关系作为普通可编辑标签维护。

## 6.2 目标结构

```text
Governance Source
       │
       ▼
DocumentGovernanceView
       │
       ├── Knowledge Base
       ├── Workbench
       ├── Reader
       └── Retrieval Policy

Native User Tags
       │
       └── 人工分类与辅助检索
```

## 6.3 退役步骤

1. 盘点所有 `gov:*` 标签消费者。
2. 将前端读取迁移到统一治理视图。
3. 将问答检索许可迁移到治理事实源。
4. 停止新治理标签投影。
5. 对历史映射进行核验。
6. 保留历史标签 UUID 的兼容解析。
7. 验证历史会话、过滤条件和旧 API。
8. 最后评估是否删除旧投影数据。

禁止直接删除所有历史治理标签。

必须先确认不存在仍然依赖旧标签的功能。

## 6.4 验收

- 治理状态不依赖原生标签。
- 前端中文展示完整。
- 旧会话和历史标签 ID 仍可解析。
- 治理事实与展示一致。
- 标签投影停止后没有功能回归。

---

# 七、专项四：入库增量对账

优先级：P1  
目标：由全量扫描主导转向事件驱动增量处理。

## 7.1 当前实现

已经具备：

- `ingest_lifecycle_event` Hook。
- Host 事件接收。
- `ext_ingest_events`。
- 容量 64 的 Core 内存队列。
- 容量 1 的 Host 唤醒通道。
- 周期性全量对账。
- 生命周期观察器。

目前仍存在全库扫描和事件丢失后恢复能力不足的问题。

## 7.2 目标架构

```text
Core Ingest
    │
    ▼
Terminal Event
    │
    ▼
Host Event Receiver
    │
    ├── Event Persist
    │
    └── Wake Signal
           │
           ▼
    Incremental Reconcile
           │
           ▼
    Lifecycle Observer
           │
           ▼
    Governance Update

Periodic Reconcile
           │
           ▼
    Full Consistency Check
```

## 7.3 三层对账机制

### L1：增量对账

根据事件中的：

- tenant_id
- knowledge_base_id
- document_id
- event_id
- terminal_state
- source_revision

精确核验单份文档。

事件只触发核验，不直接决定生命周期状态。

### L2：周期差异对账

使用稳定分页、版本指纹或更新时间检查点，发现事件丢失和遗漏变化。

### L3：全量对账

用于：

- 异常恢复。
- 历史一致性核验。
- 数据迁移后检查。
- 定期完整性检查。

## 7.4 关键约束

- 事件处理幂等。
- 不重复创建治理记录。
- 不能因为部分扫描失败就认定文档被删除。
- 全量对账必须完成后才能提交完整扫描结果。
- 对账失败保留检查点。
- 不持有 SQLite 写事务等待 Core HTTP。

建议采用扫描代次和检查点机制。

## 7.5 验收

- 单文档入库不触发完整知识库扫描。
- 队列溢出后能够恢复。
- Host 重启后能够继续对账。
- 重复事件不会重复写入。
- 部分分页失败不会误删治理记录。
- 对账结果与原生文档集合一致。

---

# 八、专项五：Worker 健康与运行可靠性

优先级：P1

## 8.1 当前问题

现有 Supervisor 已经具备任务监督能力，但仍需加强：

- 任务长时间阻塞识别。
- 连续失败识别。
- 数据新鲜度检查。
- Worker 关闭等待上限。
- 任务级健康状态。
- 不同任务的关键性区分。

## 8.2 健康模型

建立四级健康状态：

| 级别 | 检查内容 |
|---|---|
| Liveness | 进程是否正常 |
| Readiness | 必要组件是否可用 |
| Freshness | 对账、投影等数据是否新鲜 |
| Capability | 具体功能是否可用 |

例如：

Embedding 服务停止不应该导致阅读中心不可用。

但是检索许可无法核验时，应限制相关检索能力。

## 8.3 Worker 运行契约

建议建立统一状态：

```go
type WorkerHealth struct {
    Name                string
    LastStartedAt       time.Time
    LastSucceededAt     time.Time
    ConsecutiveFailures int
    PendingCount        int
    NextRunAt           time.Time
    DegradedReason      string
}
```

## 8.4 任务分级

- Critical：影响核心治理安全。
- Important：影响特定业务功能。
- Maintenance：后台维护。
- Optional：建议生成、统计和辅助任务。

不应让所有后台任务异常都造成整个 Host 不可用。

## 8.5 验收

- 每个 Worker 能够报告运行状态。
- 连续失败能够识别。
- 长时间无进展能够识别。
- 关闭流程存在明确超时。
- 单个非关键任务故障不会影响无关功能。

---

# 九、专项六：业务领域解耦

优先级：P2

## 9.1 当前问题

`business.Service` 仍然承担较多领域分发职责。

建议逐步拆分：

```text
extensions/business/
├── family/
├── related/
├── revision/
├── repeal/
├── feedback/
├── clause/
└── corrections/
```

## 9.2 目标架构

保留现有兼容业务门面：

```text
Business API
     │
     ▼
Compatibility Facade
     │
     ├── Family Service
     ├── Relation Service
     ├── Revision Service
     ├── Repeal Service
     ├── Feedback Service
     └── Clause Service
     │
     ▼
Shared Transaction Executor
     │
     ├── Idempotency
     ├── Audit
     ├── Outbox
     └── Repository
```

## 9.3 实施顺序

1. 文档族。
2. 废止。
3. 反馈。
4. 条款关系。
5. 修订发布。
6. 拆分发布。

## 9.4 保留机制

- 原有 API。
- 原有 Action。
- 幂等回执。
- 事务审计。
- Outbox。
- 原生副作用补偿。

不引入重量级 DDD 框架。

---

# 十、专项七：文档工作台重构

优先级：P1 / P2

## 10.1 当前问题

`LifecycleView.vue` 已达到较大规模，承担多个页面职责。

同时存在：

- 前端局部排序。
- 后端分页。
- 附件与主件依赖当前加载集合。
- 大量业务状态集中。
- 列表和治理任务耦合。

## 10.2 后端查询能力

建议增加：

```text
sort_by
sort_direction
cursor
page_size
lifecycle_state
title_query
business_family_id
parent_document_id
```

数据库负责全局筛选、排序和分页。

排序必须使用稳定的二级排序键，例如 `document_id`，防止分页过程中重复或遗漏。

## 10.3 主件与附件

推荐主件分页、附件按需加载。

```text
Document Page
    │
    ▼
Parent Documents
    │
    ├── Parent A
    │      ├── Attachment 1
    │      └── Attachment 2
    │
    └── Parent B
           └── Attachment 1
```

不能因为附件与父件分属不同分页而出现错误孤立展示。

附件搜索命中时，应能够返回对应父件及命中的附件。

## 10.4 前端拆分

```text
views/lifecycle/
├── LifecycleView.vue
├── components/
│   ├── DocumentTable.vue
│   ├── DocumentFilters.vue
│   ├── DocumentDetail.vue
│   ├── ReviewInbox.vue
│   └── CleanupPanel.vue
├── composables/
│   ├── useDocumentList.ts
│   ├── useDocumentDetail.ts
│   ├── useGovernanceActions.ts
│   └── useWorkbenchNavigation.ts
└── model.ts
```

## 10.5 功能定位

| 页面 | 职责 |
|---|---|
| 文档工作台 | 管理文档、状态、关系和治理任务 |
| 阅读中心 | 原件、解析内容和证据研读 |
| 知识库 | 知识组织与基础配置 |
| RAG | 知识应用与问答 |

不进行全局 UI 重写。

---

# 十一、专项八：阅读中心深化

优先级：P2

## 11.1 三视图

阅读中心统一提供：

1. 原件视图。
2. 解析视图。
3. 证据视图。

### 原件视图

负责：

- 原始文件。
- 原件分页。
- 表格与图片。
- 原始格式。
- 历史版本原件。

### 解析视图

负责：

- MinerU 解析内容。
- 标题层级。
- 段落结构。
- 表格结构。
- 图片 OCR。
- 解析异常。

### 证据视图

负责：

- Chunk。
- 来源文档。
- 页码与条款。
- 版本 ID。
- 内容哈希。
- 检索得分。
- 引用资格。

## 11.2 DocumentAnchor

建立统一定位协议：

```typescript
interface DocumentAnchor {
  knowledgeBaseId: string
  documentId: string
  versionId: string
  artifactId?: string
  chunkId?: string
  contentHash: string

  page?: number
  sectionPath?: string[]
  clauseNumber?: string

  sheetName?: string
  cellRange?: string
}
```

不同格式使用不同定位策略。

PDF 使用页码及位置。

DOCX 使用结构节点与内容偏移。

XLSX 使用工作表和单元格范围。

无法准确映射时必须标记定位不确定，不得伪造精确位置。

## 11.3 阅读引擎

- Zrimo 优先。
- 保留必要格式回退。
- 使用统一 Reader Adapter。
- 统一资源释放。
- 原件变化后清除过期定位。
- 支持历史版本阅读。

不再频繁更换预览引擎。

---

# 十二、专项九：模型管理器与资源调度

优先级：P1 / P2

## 12.1 当前问题

已实现本地模型启动、停止、日志、资源检测和运行状态管理。

但还需要处理：

- 启动与退出状态竞争。
- 探测结果过期。
- 多个启动请求同时通过显存检查。
- 显存估算不准确。
- 模型与索引版本缺少统一关联。

## 12.2 进程状态机

建议：

```text
Stopped
   │
   ▼
Starting
   │
   ├── Success ──> Running
   │
   └── Failure ──> Failed

Running
   │
   ▼
Stopping
   │
   ├── Success ──> Stopped
   └── Failure ──> Failed
```

为每代进程增加 `generation_id`。

启动、退出、探测和停止操作必须绑定对应代次，防止旧探测结果覆盖新实例状态。

## 12.3 资源预留

采用原子资源预留：

```text
Check Capacity
      │
      ▼
Reserve Resources
      │
      ▼
Start Process
      │
      ├── Success: Commit Reservation
      └── Failure: Release Reservation
```

资源预算考虑：

- 模型权重。
- KV Cache。
- GPU Offload 层数。
- 上下文长度。
- 并发数。
- 多模态投影模型。
- 其他 GPU 使用者。
- 安全余量。

CPU 模型不应该被 GPU 容量门禁错误拒绝。

## 12.4 运行策略

建立：

- 均衡模式。
- 入库模式。
- 推理模式。

允许在不同任务之间调整模型驻留和资源优先级。

## 12.5 索引版本指纹

索引配置至少关联：

- Embedding 模型名称。
- 模型版本。
- 向量维度。
- 归一化方式。
- 分块配置。
- 解析器版本。

不兼容的向量空间不能直接混用。

---

# 十三、专项十：RAG 评估与 Decision Plane

优先级：P1 / P2

## 13.1 目标

由单纯追求检索结果，转向验证检索是否真正支持正确回答。

## 13.2 建立 Gold Set

第一批建立约 100 道真实制度问题。

覆盖：

| 分类 | 示例 |
|---|---|
| 单制度查询 | 某项采购审批要求 |
| 历史版本 | 旧制度规定 |
| 版本替代 | 新旧制度差异 |
| 制度冲突 | 两份制度规定不一致 |
| 日期适用 | 某个日期应适用哪个版本 |
| 附件查询 | 附件中的具体表格 |
| 条款定位 | 精确引用某条规定 |
| 跨制度推理 | 多份制度共同判断 |
| 无依据问题 | 知识库没有相关内容 |
| 反馈修订 | 根据错误反馈重新核验 |

## 13.3 评估指标

| 指标 | 目标 |
|---|---:|
| Recall@10 | ≥90% |
| MRR / nDCG | 建立基线并持续提升 |
| 引用准确性 | ≥95% |
| 版本适用性 | ≥95% |
| 生命周期错误放行 | 0 |
| 无证据确定性回答 | ≤2% |

以上为建议验收指标，不代表当前实测结果。

## 13.4 Decision Plane

建议保留轻量决策架构：

```text
Query Planner
      │
      ▼
Retrieval Policy
      │
      ▼
Evidence Assessor
      │
      ▼
Applicability Checker
      │
      ▼
Answer Verifier
      │
      ▼
Response
```

必须遵循：

- 规则优先。
- LLM 辅助。
- Hard Gate 不可绕过。
- 先补充检索，再澄清，最后才 ABSTAIN。
- Judge 不直接决定拒答。
- 每次关键决策留下 DecisionTrace。

不建议直接引入重量级 Agent 框架。

---

# 十四、专项十一：反馈错误归因与知识修订闭环

优先级：P1

## 14.1 错误分类

反馈首先分类，不应直接进入文档修订。

| 错误类型 | 处理方式 |
|---|---|
| 原件内容错误 | 正式文档修订 |
| 生命周期错误 | 治理状态修正 |
| 解析错误 | 重新解析与索引 |
| 检索遗漏 | 优化检索策略 |
| 引用错误 | 修复证据映射 |
| 模型理解错误 | 调整决策或生成策略 |
| 制度冲突 | 人工裁决 |
| 用户偏好 | 用户配置 |

## 14.2 标准闭环

```text
用户反馈
   │
   ▼
错误分类
   │
   ▼
证据快照
   │
   ▼
修订建议
   │
   ▼
管理员审核
   │
   ▼
正式文档修订
   │
   ▼
新版本发布
   │
   ▼
重新解析与索引
   │
   ▼
Gold Set 回归
   │
   ▼
知识质量提升
```

## 14.3 必须记录的信息

- 原始问题。
- 原始回答。
- 引用证据。
- 文档版本。
- 错误类型。
- 修订建议。
- 审核人。
- 审核结果。
- 新版本 ID。
- 重新索引状态。
- 回归测试结果。

正式文档不得由 LLM 自动修改并直接发布。

---

# 十五、专项十二：发布工程与上游兼容

优先级：P1

## 15.1 版本信息统一

明确：

```text
LanRAG Product Version
WeKnora Upstream Version
Core Commit
Host Commit
Frontend Commit
Bridge Protocol Version
Native Schema Version
Governance Schema Version
Parser Version
Embedding Version
```

解决多组件版本不一致的问题。

## 15.2 数据迁移

继续使用单物理数据库。

迁移必须：

1. 备份数据库。
2. 检查迁移版本。
3. 执行迁移。
4. 检查完整性。
5. 检查索引。
6. 检查治理数据。
7. 启动 Core。
8. 启动 Host。
9. 执行功能验收。

不允许无验证的破坏性迁移。

## 15.3 上游兼容

- Core 保持薄补丁。
- Host 承载治理业务。
- 新功能优先通过 Hook。
- 不重复实现 WeKnora 已有能力。
- 上游升级先合并原生变化，再处理扩展兼容。
- 保留补丁清单和回归测试。

---

# 十六、18 项专项任务及优先级

| 编号 | 任务 | 优先级 |
|---|---|---|
| ARCH-01 | Shared Retrieval Fast Path | P1 |
| ARCH-02 | 统一治理判断原语 | P1 |
| ARCH-03 | DocumentGovernanceView | P1 |
| ARCH-04 | 治理标签投影退役 | P1 |
| ARCH-05 | 入库增量对账 | P1 |
| ARCH-06 | Worker 健康与关闭机制 | P1 |
| ARCH-07 | 业务领域解耦 | P2 |
| ARCH-08 | 工作台服务端全局排序 | P1 |
| ARCH-09 | 主附件分页重构 | P2 |
| ARCH-10 | 工作台组件化 | P2 |
| ARCH-11 | 阅读中心三视图 | P2 |
| ARCH-12 | DocumentAnchor | P2 |
| ARCH-13 | 模型进程状态竞争修复 | P1 |
| ARCH-14 | 模型资源预留与调度 | P2 |
| ARCH-15 | 索引与模型版本指纹 | P1 |
| ARCH-16 | RAG Gold Set 与证据评估 | P1 |
| ARCH-17 | Decision Plane 增强 | P2 |
| ARCH-18 | 真实反馈修订闭环验收 | P1 |

---

# 十七、实施计划

本专项以完成全部改造为目标，不以某个阶段性演示作为项目完成标准。

## P0：基线冻结

任务：

- 冻结代码提交。
- 记录数据库 Schema。
- 确认生产配置。
- 固定安装包基线。
- 建立性能基线。
- 记录当前测试通过率。

交付物：

- 基线审计报告。
- 架构依赖图。
- 数据迁移清单。
- 回归测试清单。

## P1：治理与检索收敛

任务：

- ARCH-01
- ARCH-02
- ARCH-03
- ARCH-04
- ARCH-05

重点：

完成统一治理事实、检索快速路径、标签投影退役及增量对账。

验收：

- 新旧许可等价。
- 治理事实统一。
- 标签退役不影响历史数据。
- 增量对账正常。
- 原生权限不发生回归。

## P2：运行可靠性

任务：

- ARCH-06
- ARCH-13
- ARCH-14
- ARCH-15

重点：

- Worker 健康监控。
- 进程竞态。
- 模型资源预留。
- 索引版本一致性。

验收：

- 任务异常能够识别。
- 进程状态准确。
- 显存资源不会被并发启动超额占用。
- 模型与向量索引兼容。

## P3：产品体验

任务：

- ARCH-08
- ARCH-09
- ARCH-10
- ARCH-11
- ARCH-12

重点：

- 文档工作台全局排序。
- 主附件分页。
- 工作台组件化。
- 阅读中心三视图。
- 文档锚点。

验收：

- 大规模文档列表排序正确。
- 附件关系稳定。
- 原件与解析内容可关联。
- 证据可追溯。

## P4：智能化提升

任务：

- ARCH-07
- ARCH-16
- ARCH-17
- ARCH-18

重点：

- 领域模块解耦。
- RAG 评估。
- Decision Plane。
- 反馈修订闭环。

验收：

- Gold Set 回归。
- 证据质量可量化。
- 错误归因准确。
- 正式文档修订能够完成重新索引。
- 质量改善有前后对比证据。

## P5：联合发布验收

所有阶段完成后进行：

- 数据库完整性测试。
- 安装升级测试。
- Windows 重启测试。
- Core / Host 进程异常恢复。
- 长时间运行测试。
- 文档解析回归。
- 检索权限回归。
- 反馈修订回归。
- RAG 质量回归。
- 上游合并兼容检查。

只有全部关键验收通过，才允许正式结项。

---

# 十八、任务依赖关系

以下关系是实施顺序的约束：

```text
P0 Baseline
    │
    ├── ARCH-02 Governance Policy
    │       │
    │       ├── ARCH-01 Retrieval Fast Path
    │       └── ARCH-03 Governance View
    │                  │
    │                  └── ARCH-04 Tag Retirement
    │
    ├── ARCH-05 Incremental Reconcile
    │       │
    │       └── ARCH-06 Worker Health
    │
    ├── ARCH-13 Process Race Fix
    │       │
    │       └── ARCH-14 Resource Scheduler
    │                  │
    │                  └── ARCH-15 Index Fingerprint
    │
    ├── ARCH-08 Server Sorting
    │       │
    │       ├── ARCH-09 Attachment Paging
    │       └── ARCH-10 Workbench Components
    │
    └── ARCH-11 Reader Views
            │
            └── ARCH-12 Document Anchor

ARCH-02 + ARCH-03
        │
        ▼
ARCH-16 RAG Gold Set
        │
        ▼
ARCH-17 Decision Plane
        │
        ▼
ARCH-18 Feedback Closure
        │
        ▼
P5 Final Acceptance
```

可以并行实施的任务，应避免共享同一批核心文件造成合并冲突。

---

# 十九、测试与验收体系

## 19.1 数据库测试

- `PRAGMA integrity_check`
- `PRAGMA foreign_key_check`
- WAL checkpoint。
- 并发读写。
- 事务回滚。
- 迁移中断恢复。
- Core / Host 同时运行。
- 原生表写入隔离。
- 扩展表访问权限。

## 19.2 治理测试

重点验证：

- 租户隔离。
- 知识库隔离。
- 生命周期。
- 有效日期。
- 版本替代。
- 附件父件。
- 补充制度依赖。
- 待发布状态。
- 历史版本。
- 溯源权限。

## 19.3 检索测试

- 旧路径和新路径 Shadow 对比。
- 大量候选文档。
- 附件。
- 版本变化。
- 失效制度。
- 跨租户。
- 数据库异常。
- Bridge 超时。

## 19.4 桌面测试

- 安装。
- 升级。
- 覆盖安装。
- 卸载保留数据。
- 用户切换。
- 系统重启。
- Core 崩溃。
- Host 崩溃。
- WebView2 异常。
- 模型服务异常。

## 19.5 RAG 测试

- Recall@10。
- MRR。
- nDCG。
- 引用准确性。
- 版本适用性。
- 无证据拒答。
- 反馈修订前后对比。

---

# 二十、风险与控制

| 风险 | 影响 | 控制措施 |
|---|---|---|
| 新旧检索路径不一致 | 权限错误 | Shadow 与等价性测试 |
| 标签投影过早删除 | 历史数据异常 | 分阶段退役 |
| 增量事件丢失 | 生命周期延迟 | 周期对账兜底 |
| 全量扫描中断 | 数据误判 | 扫描代次和完整性屏障 |
| SQLite 写锁竞争 | 响应变慢 | 短事务和指标监控 |
| Worker 阻塞 | 治理任务停滞 | 心跳及新鲜度监控 |
| 进程状态竞争 | 模型管理异常 | generation_id |
| 显存超额 | 模型崩溃 | 原子资源预留 |
| 前端组件拆分 | 功能回归 | 逐模块替换 |
| 阅读定位失效 | 引用错误 | 内容指纹与定位核验 |
| 上游版本冲突 | 升级困难 | 薄补丁与兼容测试 |
| 反馈错误归因 | 错误修订知识 | 人工审核与证据快照 |

---

# 二十一、回滚与兼容策略

本项目采用渐进式改造，不进行一次性数据结构替换。

必须遵守：

1. 每个阶段独立提交。
2. 每个数据库迁移有明确版本。
3. 迁移前创建可恢复备份。
4. 不直接删除历史治理事实。
5. 新旧检索路径在切换期保持可比较。
6. 新读模型可以回退到旧接口。
7. 前端组件可以逐页回退。
8. 进程管理器保留原有模型配置。
9. 数据库破坏性变更必须有经过验证的恢复方案。
10. 不以重新初始化知识库作为常规回滚方式。

优先使用前向修复，而不是尝试对已经产生业务数据的迁移执行未经验证的逆向 SQL。

---

# 二十二、项目交付物

专项完成后应形成：

| 交付物 | 内容 |
|---|---|
| 架构设计文档 | 最终架构和职责边界 |
| Governance Policy | 统一治理判断 |
| Governance View | 统一查询模型 |
| Retrieval Fast Path | 单库检索优化 |
| Ingest Reconciliation | 增量对账 |
| Worker Health | 后台任务健康管理 |
| Model Supervisor | 模型进程与资源调度 |
| Workbench | 完成组件化与分页优化 |
| Reader | 原件、解析、证据三视图 |
| DocumentAnchor | 统一内容定位 |
| RAG Gold Set | 评估测试集 |
| Feedback Workflow | 反馈修订闭环 |
| Migration Report | 数据库迁移验收 |
| Windows Acceptance | 桌面端验收 |
| TASK_BACKLOG.md | 完整任务及状态 |
| STATUS.md | 最终项目状态 |
| PATCHES.md | 上游补丁记录 |

---

# 二十三、完成标准

本专项不能以代码提交数量或者页面完成数量作为结项标准。

必须满足以下条件：

**架构方面**

- 单库运行稳定。
- Core / Host 边界清晰。
- Native / Governance 权限隔离有效。
- 上游升级路径清晰。

**治理方面**

- 文档事实统一。
- 生命周期判断一致。
- 版本族及关系可信。
- 标签投影安全退役。
- 审计可追溯。

**运行方面**

- 增量对账稳定。
- Worker 可观测。
- 进程状态准确。
- 模型资源可控。

**产品方面**

- 工作台全局查询正确。
- 附件分组可靠。
- 阅读中心三视图可用。
- 原件与证据可定位。

**智能化方面**

- Gold Set 可以重复执行。
- 证据质量能够评估。
- 反馈能够准确分类。
- 正式修订可以完成重新索引。
- 问答质量改善有数据支撑。

**发布方面**

- Windows 独立验收通过。
- 数据库迁移通过。
- 长时间运行通过。
- 历史功能回归通过。

全部满足后，专项正式结项。

---

# 二十四、最终架构决策

本方案冻结以下决策：

1. 保留桌面端单物理数据库 `weknora.db`。
2. 保留 Core / Host 双进程。
3. 保留 Native / Governance 双逻辑域。
4. 保留 Core 薄 Hook 和独立 Host 扩展。
5. 治理事实作为唯一权威来源。
6. 原生人工标签继续作为辅助分类。
7. 检索许可必须实时、可验证、fail-closed。
8. Shared Retrieval Fast Path 必须经过 Shadow 等价性验证。
9. 入库增量事件不直接决定生命周期。
10. 阅读中心采用原件、解析、证据三视图。
11. RAG 质量必须通过 Gold Set 验证。
12. 反馈不能绕过管理员审核直接修改正式知识。
13. 不引入不必要的微服务、消息中间件和独立数据库。
14. 不进行无必要的 WeKnora 原生功能重写。
15. 所有架构变更必须有独立验收和回滚方案。

## 最终定位

LanRAG-Next 的长期发展方向不是建设一个功能繁多的通用 AI 平台，而是建设一套：

**以可信文档为基础、以信息治理为核心、以证据驱动问答为应用、以反馈修订为持续增强机制的本地智能知识管理系统。**

v3.0 是下一阶段架构深化和知识治理优化的实施基线。

后续所有开发任务应以本方案为总体依据，以 `TASK_BACKLOG.md` 为具体执行清单，以实际源码、测试记录和验收证据作为完成依据。

---

**文档版本：v3.0**  
**状态：专项方案，待实施验收**  
**代码基线：sync/v0.9.1 / 05d50e66c301**  
**本文件不代表任何专项任务已经完成。**