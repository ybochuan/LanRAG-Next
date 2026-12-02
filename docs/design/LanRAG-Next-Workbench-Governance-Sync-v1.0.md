# 工作台抽屉治理同步条带设计 v1.0

2026-12-02，方案依据 `docs/design/LanRAG-Next-Native-Tag-Governance-v1.0.md` 第 7.2 节工作台入口「抽屉集中展示当前事实、关联状态、最近同步时间、受影响类别、重试」与第 206 行「新增可选展示字段、六语共用字典、键盘提示」。

## 1. 目标与范围

文档详情抽屉原先只靠副标题里的生命周期标签与来源文案表达治理状态。本设计在抽屉正文顶部、所有标签页之前增加一条只读「治理同步」条带，先给出四项事实再进入具体页签：

| 项 | 含义 | 数据来源 |
| --- | --- | --- |
| 关联状态 | 该文档的生命周期事实是否已核验 | `detail.governance.verified` |
| 最近同步 | 该文档最近一次投影成功写入 outbox 的时间（UTC，按界面语言本地化） | `detail.governance.last_synced_at` |
| 受影响类别 | 治理记录中仍缺失的事实类别 | `detail.governance.missing_facts` |
| 未核验依据 | 未核验时给出原因码对应的说明；已核验不显示 | `detail.governance.degraded_reason` |

范围只含工作台抽屉的只读展示与一次只读跳转：条带末尾提供「查看治理健康」按钮，切到同一知识库的治理健康工作区；不在条带内重试（重试仍属知识库级健康面板），不改阅读中心与知识库入口，不新增写操作。

## 2. 数据契约

- `DocumentGovernanceView` 新增可选字段 `last_synced_at`（RFC 3339，UTC）。后端由 `extensions/outbox` 的 `LastSyncedAt` 按 `aggregate_type='document'`、`aggregate_id=<document_id>`、`status='done'` 取 `MAX(processed_at)`；无记录时省略该字段。
- 缺失字段一律表示「尚未同步」，不推断、不用其他时间冒充。旧 Host 或旧数据不返回该字段时，条带显示「尚未同步」，不会显示成同步成功。
- `missing_facts` 的元素是稳定事实码（当前为 `lifecycle_current`）。界面按字典映射为文案；未知码原样显示并带 `title`，便于排查而不是静默丢弃。
- `verified` 为 false 时条带显示「未核验」，与阅读中心的 `knowledgeBase.tagGovernanceUnverified` 口径一致。
- `degraded_reason` 是逗号分隔的原因码（当前为 `lifecycle_inconsistent`、`native_database_unavailable`）。未核验时按字典映射为「未核验依据」，多个原因用与概览同一条分隔符连接；未知码原样显示，已核验时不显示依据项。

## 3. 布局与状态

条带位于 `SettingDrawer` 正文 `detail-drawer-body` 内、`detail` 就绪之后、页签内容之前，条目横向排列、窄屏自动换行，末尾固定一个只读跳转：

```
[关联状态: 已核验/未核验]   [最近同步: 2026-12-02 18:00 / 尚未同步]   [受影响类别: 标签… / 无]   [未核验依据: 说明…（仅未核验）]   [查看治理健康]
```

- 无 `detail` 或加载失败：条带不渲染，沿用原有加载与错误提示。
- `verified` 为 true：`t-tag` 主题 `success`；false：`warning`。
- 受影响类别非空：每个事实码一枚 `warning` 轻量 `t-tag`；为空显示「无」。
- 时间格式化复用抽屉内既有的 `date()`，跟随 `locale.value`，不硬编码时区。
- 未核验依据只在 `verified` 为 false 且 `degraded_reason` 非空时出现；已核验或没有原因码时不占位。
- 「查看治理健康」是 `variant="text"` 的小号 `t-button`，复用抽屉既有的 `showWorkspace('governance-health')` 路由跳转，与工作区页签同一入口；保存中沿用 `detailLocked` 禁用。

## 4. 六语文案

键统一放在 `workbench.lifecycle` 下，六个 locale 键集一致：`governanceSync`、`associationState`、`associationVerified`、`associationUnverified`、`lastSynced`、`lastSyncedNever`、`affectedCategories`、`affectedCategoriesNone`、`governanceBasis`、`governanceBasisLifecycleInconsistent`、`governanceBasisNativeDatabaseUnavailable`、`governanceHealthLink`、`governanceFact.lifecycleCurrent`。zh-CN、en-US 实译，zh-TW、ru-RU、ko-KR、ja-JP 各自译文，不复制中文。

## 5. 可访问性与视觉

- 条带为 `<section>` 并带 `aria-label`（`workbench.lifecycle.governanceSync`），三组「标签 + 值」为普通文本，屏幕阅读器按 DOM 顺序朗读。
- 事实码未知时 `t-tag` 带 `title`，鼠标与读屏均可获取原始码。
- 只用 TDesign token：背景 `--td-bg-color-secondarycontainer`、圆角 `--td-radius-medium`、正文 `--td-font-size-body-medium`、次要文字 `--td-text-color-secondary`，不新增硬编码颜色。

## 6. 限制与后续

- 该字段只在单文档详情返回；列表行 `governance` 不查询 outbox，避免列表每行一次聚合查询。列表仍以状态标签表达，进入抽屉后才显示同步时间。
- `missing_facts` 目前只有 `lifecycle_current` 一种生产者；业务族、关系类别的缺失事实需要各自生产者接入后再补字典项。
- 本轮不改阅读中心；阅读中心仍只显示只读治理摘要与状态来源。
- 条带的「查看治理健康」只切视图，不触发对账或重试；真正重试仍在健康面板内，需要知识库目录就绪与写权限。

## 7. 验收

- 前端：`npm run type-check`、`npm run build`、`npm run check-i18n`、`npm test`。
- 后端：`extensions/` 内 `gofmt -l .`、`go build -mod=readonly ./...`、`go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`、`python scripts/check_module_boundary.py`。
- 回归：outbox 只返回该聚合最新一次成功投影；未同步、其他聚合与空 ID 均不得报成已同步；抽屉在无治理记录时不渲染条带。
