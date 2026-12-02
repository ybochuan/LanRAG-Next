# 原生标签治理 TG-03 三入口与阅读中心验收

2026-12-02，`sync/v0.9.1`，工作基线 `de10a986c`（`batch6-145-gde10a986c`）。方案依据 `docs/design/LanRAG-Next-Native-Tag-Governance-v1.0.md` 第 7.2 节与第 10 节 TG-03。本轮只处理前端三入口、阅读中心与健康面板，未改 Go 与 `internal/`。

## 源码核对

| 路径 | 基线情况 | TG-03 处理 |
| --- | --- | --- |
| `frontend/src/views/knowledge/components/KnowledgeTagPicker.vue` | 标签选择器可勾选、可改名、可新建任意标签 | 治理标签锁定为只读，不参与勾选也不提供改名入口；保留前缀在输入时提示 `knowledgeBase.tagGovernanceReserved`，且不出现创建项。锁定项保留 `title` 依据文案与 `aria-label` |
| `frontend/src/views/knowledge/components/KnowledgeTagFilter.vue` | 单一标签列表，无分组 | 普通与治理分组展示，锁定项可筛选、可查看依据，清空操作带 `aria-label` |
| `frontend/src/views/knowledge/components/KnowledgeTagPopover.vue` | 保存按勾选结果整体替换，会丢弃治理关联 | 保存只提交普通子集加已有治理 ID，治理项只读；`hasGovernanceTags && !disabled` 时显示工作台链接，普通标签不显示 |
| `frontend/src/views/knowledge/components/KbTagManageDrawer.vue`、`UploadConfirmDialog.vue`、`FAQEntryManager.vue` | 上传与 FAQ 沿用同一批标签写入口 | 复用锁定规则并保留既有治理标签，不在上传、FAQ 或批量工具栏中提供治理项删除 |
| `frontend/src/utils/tagDisplay.ts`、`frontend/src/utils/governanceDisplay.ts` | 状态与前缀识别分散 | 统一前缀判定与七种状态文案，六语键集一致 |
| `frontend/src/views/lifecycle/LifecycleView.vue` | 深链直接打开文档，未校验所属库 | `openLinkedDocument` 要求 `route.query.kb === kb.value`，跨库链接先由 `route.query` 侦听切库再打开，消费后移除 `document` 参数；工作区视图已打开时不劫持 |
| `frontend/src/views/lifecycle/GovernanceHealthPanel.vue` | 仅显示四类 outbox 计数，重试按钮无前置条件 | 先渲染确认范围条带（`role="group"`、`aria-label` 取 `workbench.workspace.healthScope`，含库 ID、阻塞数、范围提示），再渲染目录、outbox 与明细卡片；目录未就绪时重试禁用并提示 `knowledgeBase.tagGovernanceRetryAfterReady`，就绪且范围一致时才确认并调用 `retryBlocked` |
| `frontend/src/views/document-reader/ReaderPane.vue` | 阅读区不显示治理状态 | 只读展示治理摘要与状态来源；读取失败或未核验显示 `knowledgeBase.tagGovernanceUnverified`；切换文档先清空状态，被取代的旧读不得回写 |
| `frontend/src/views/document-reader/DocumentReaderView.vue` | 返回工作台只带文档 | `returnToWorkbench` 携带库、文档与返回位置（`readerOrigin` / `readerReturn`），阅读页不提供治理标签编辑 |

## 本轮回归

- `frontend/src/views/lifecycle/component.test.ts`（38 项通过）：新增「a cross-library workbench deep link switches the knowledge base before opening the document」，覆盖跨库链接先切库再开文档并移除参数；`mountSetup` 增加 `knowledgeBases` 形参以便提供第二个库。原有「a workbench deep link opens the document inside the current knowledge base and clears the parameter」「does not hijack an open workspace view」继续通过。
- `frontend/src/views/knowledge/components/KnowledgeTagPopover.test.ts`（5 项通过）：保存时请求仍为 `{ updates: { doc: ['a', 'gov'] } }` 且只发生一次变更，证明既有治理关联不被丢弃；治理标签出现只读工作台链接，普通标签没有链接且不产生写请求。
- `frontend/src/views/knowledge/components/KnowledgeTagPicker.test.ts`：输入 `  gOv:state:pending  ` 时出现 `knowledgeBase.tagGovernanceReserved`，无创建项且创建请求为 0。
- `frontend/src/views/document-reader/readerEvidence.test.ts`（21 项通过）：切档后旧读不回写，读取失败保留未核验文案而非上一次状态。
- `frontend/src/views/lifecycle/GovernanceHealthPanel.test.ts`（2 项通过）：范围条带先于三张卡渲染且含库 ID 与阻塞数；目录未就绪时重试禁用，就绪后确认范围再重试并回显 `retryBlockedDone`。
- `frontend/src/utils/governanceDisplay.test.ts`：治理状态文案与未核验回退。

## 验证命令

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| `cd frontend && npm run type-check` | 0 | `vue-tsc --build` 无输出 |
| `cd frontend && npm run build` | 0 | 7394 模块转换完成，产物写入 `frontend/dist` |
| `cd frontend && npm run check-i18n` | 0 | 16 项通过，六语键集一致 |
| `cd frontend && npm test` | 1 | 2683 项中 2678 通过、2 跳过、3 失败 |
| `git diff --check` | 0 | 无空白错误 |

`npm test` 的 3 项失败全部位于 `frontend/src/views/integrations/cliIntegration.test.ts`，报错 `Error: POSIX shell tests require the Git for Windows usr/bin shells`（`frontend/src/test-utils/posixShell.ts:15`）。该文件本轮未改动，属本机缺少 Git for Windows POSIX shell 的环境缺项，不是本轮回归。

## 未验证与限制

- 构建产物未部署到 `WEKNORA_WEB_DIR`（`/mnt/d/LanRAG-Next/web`，gitignored），未在桌面端硬刷新核对。六语实机、键盘焦点顺序、窄屏断点、返回位置回退与写权限可见性目前只有组件级断言，尚无浏览器验收。
- 设计 7.2 要求工作台抽屉展示「最近同步时间、受影响类别」。现有 `governanceHealth` 只提供目录就绪、缺失类别与 outbox 计数／最老待同步时长，逐文档最近同步与受影响类别缺少后端字段，本轮未新增，按 Baseline Limitation 记录。
- 本轮未改 Go，未执行扩展模块与上游 Go 门禁；`internal/` 下的改动为前序批次遗留，未在本轮核对。
- 未提交、未推送。
## 增量：工作台抽屉治理同步条带（同日追加）

设计见 [工作台抽屉治理同步条带设计 v1.0](../design/LanRAG-Next-Workbench-Governance-Sync-v1.0.md)。

| 路径 | 改动 |
| --- | --- |
| `extensions/outbox/store.go` | 新增 `LastSyncedAt(ctx, scope, aggregateID)`：按 `aggregate_type='document'`、`aggregate_id`、`status='done'` 取 `MAX(processed_at)`，空聚合 ID 拒绝，无记录返回 `ok=false` 而不是零值时间 |
| `extensions/management/read.go` | `documentGovernanceView` 新增可选字段 `last_synced_at`（UTC） |
| `extensions/management/lifecycle.go` | 单文档详情分支在构造治理视图后查询该文档最近一次成功投影；查询失败或未同步时不写入字段，列表行不查询以保持每页一次聚合 |
| `frontend/src/api/lifecycle.ts` | `DocumentGovernanceView` 补 `last_synced_at?: string` |
| `frontend/src/views/lifecycle/LifecycleView.vue` | 抽屉正文顶部新增 `governance-sync` 条带：关联状态（已核验/未核验）、最近同步（`date()` 本地化，无值显示尚未同步）、受影响类别（`missing_facts` 映射，未知码原样显示并带 `title`）；仅使用 TDesign token |
| `frontend/src/i18n/locales/*.ts` | 六语新增 `workbench.lifecycle` 下 9 个键，键集一致 |

回归：

- `extensions/outbox/store_test.go` 新增 `TestLastSyncedAtReportsOnlyTheNewestCompletedProjection`：未同步返回 `ok=false`；完成后返回该时间；第二条投影完成后返回更晚时间；其他聚合不串号；空聚合 ID 报错。
- `frontend/src/views/lifecycle/component.test.ts` 新增「the drawer states verification, last sync and affected categories from the governance record」：无治理记录时不渲染条带；`verified=false`、`last_synced_at` 原样透出；`lifecycle_current` 走字典、未知码原样保留；`verified=true` 且无同步时间时 `lastSynced` 为空字符串（界面显示尚未同步）。

验证命令：

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| `cd extensions && gofmt -l .` | 0 | 无输出 |
| `cd extensions && go build -mod=readonly ./...` | 0 | 通过 |
| `cd extensions && go test -mod=readonly ./... -count=1` | 0 | 全部通过，含新增 outbox 用例 |
| `cd extensions && go vet -mod=readonly ./...` | 0 | 通过 |
| `cd extensions && python scripts/check_module_boundary.py` | 0 | 独立模块边界通过 |
| `cd frontend && npm run type-check` | 0 | 通过 |
| `cd frontend && npm run build` | 0 | 7394 模块转换完成 |
| `cd frontend && npm run check-i18n` | 0 | 16 项通过 |
| `cd frontend && npm test` | 1 | 2684 项：2679 通过、2 跳过、3 失败（仍为 cliIntegration 的 Git for Windows POSIX shell 环境缺项） |

限制：`missing_facts` 目前只有 `lifecycle_current` 一种生产者；列表行仍不显示同步时间；条带未做真机窄屏与读屏验收。

## 增量：抽屉条带的未核验依据与治理健康入口

- `frontend/src/views/lifecycle/LifecycleView.vue` 的 `governanceSync` 增加 `basis`：`degraded_reason` 按 `lifecycle_inconsistent`、`native_database_unavailable` 映射到 `workbench.lifecycle.governanceBasis*`，多个原因用 `workbench.lifecycle.degradedSeparator` 连接，未知码原样显示；`verified=true` 时恒为空字符串，模板只在未核验时渲染该项。
- 条带末尾新增「查看治理健康」`t-button`（`variant="text"`、`size="small"`、`:disabled="detailLocked"`），复用 `showWorkspace('governance-health')` 跳到同一知识库的治理健康工作区；只切视图，不触发对账或重试。
- 六语新增 `governanceBasis`、`governanceBasisLifecycleInconsistent`、`governanceBasisNativeDatabaseUnavailable`、`governanceHealthLink`，键集一致。
- `frontend/src/views/lifecycle/component.test.ts` 新增「the drawer names the unverified basis and opens the governance health view」：两个原因码按字典与分隔符拼接、未知码保留、已核验为空、跳转携带 `kb` 与 `view=governance-health`；原条带用例补 `basis: ''` 断言，定向文件 40 项全部通过。

验证命令（本轮重跑）：

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| `cd frontend && npm run type-check` | 0 | 通过 |
| `cd frontend && npm run build` | 0 | 产物重新生成（`dist/assets` 时间戳 2026-12-02T15:13:54Z），仅有既有 chunk 体积/循环依赖告警 |
| `cd frontend && npm run check-i18n` | 0 | 16 项通过 |
| `cd frontend && npm test` | 1 | 2685 项：2680 通过、2 跳过、3 失败，均为 cliIntegration 的 Git for Windows POSIX shell 环境缺项 |

限制：未部署到 `WEKNORA_WEB_DIR`，未做真机窄屏与读屏验收；入口只切视图，重试仍需知识库目录就绪与写权限。

## 增量：健康面板的阻塞文档数

- `extensions/outbox/store.go` 的 `Stats` 增加 `BlockedDocuments`，与 `Blocked` 同一条 `Stats` 查询产出：`COUNT(DISTINCT CASE WHEN status='dead' AND last_error LIKE 'blocked:%' THEN aggregate_id END)`。阻塞条数仍是行数，文档数按 `aggregate_id` 去重，两份文档各有两次阻塞时读作 3 行、2 份文档。
- `extensions/management/governance_health.go` 的 `outbox` 视图增加 `blocked_documents`（JSON 同名字段），只做只读映射，不改变 blocked／dead 语义与重试入口。
- `extensions/outbox/store_test.go` 新增 `TestStatsCountBlockedDocumentsOncePerAggregate`：同一文档两条、另一文档一条全部 `Block` 后断言 `Blocked=3`、`BlockedDocuments=2`。
- `frontend/src/views/lifecycle/GovernanceHealthPanel.vue` 在 outbox 卡的阻塞标签下新增一行「涉及 {n} 份文档」，仅当 `blocked > 0` 显示；六语新增 `workbench.workspace.outboxBlockedDocuments`，键集一致。
- `frontend/src/views/lifecycle/GovernanceHealthPanel.test.ts` 夹具补 `blocked_documents: 2` 并断言该文案出现，覆盖「先给确认范围与阻塞规模」的读序。

验证命令（本轮重跑）：

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| `cd extensions && gofmt -l .` | 0 | 无输出（`gofmt -w management/governance_health.go` 后复查） |
| `cd extensions && go build -mod=readonly ./...` | 0 | 通过 |
| `cd extensions && go test -mod=readonly ./... -count=1` | 0 | 全部包通过，含新增 `TestStatsCountBlockedDocumentsOncePerAggregate` |
| `cd extensions && go vet -mod=readonly ./...` | 0 | 通过 |
| `cd extensions && python scripts/check_module_boundary.py` | 0 | 335 imports，无 WeKnora 依赖或启用 workspace |
| `cd frontend && npm run type-check` | 0 | 通过 |
| `cd frontend && npm run build` | 0 | 产物重新生成，仅有既有 chunk 体积告警 |
| `cd frontend && npm run check-i18n` | 0 | 16 项通过 |
| `cd frontend && npx tsx --test src/views/lifecycle/GovernanceHealthPanel.test.ts src/views/lifecycle/component.test.ts` | 0 | 42 项通过 |
| `cd frontend && npm test` | 1 | 2685 项：2680 通过、2 跳过、3 失败，均为 cliIntegration 的 Git for Windows POSIX shell 环境缺项 |

限制：设计文档要求的「上次对账范围」仍无数据源（对账运行未持久化），本轮只补文档数；面板未做真机窄屏与读屏验收。
