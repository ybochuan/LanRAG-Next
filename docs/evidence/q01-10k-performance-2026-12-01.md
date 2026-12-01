# Q-01 10,000 文档性能与桌面 UI 实测（2026-12-01）

## 结论

- 10,000 文档（10,204 个主文档）主列表默认模式 P95 为 **321.68 ms**（P50 262.39 ms，P99 336.41 ms），1,000 文档同场景 P95 为 **59.48 ms**；10 倍数据放大为 **5.4 倍**，保持亚线性。
- 排序与过滤：标题排序 P95 319.18 ms，状态排序 358.97 ms，业务族排序 375.67 ms，生效日期排序 346.23 ms，标题过滤 276.70 ms，无命中 255.08 ms，状态过滤 274.31 ms；深页（page=100、size=100）P95 394.37 ms。
- 附件密集：子文档与附件展开 P95 188.80 ms；孤儿文档列表 P95 189.07 ms。
- 同数据旧入口（legacy_default，10,000 文档）P95 335.72 ms，新主入口 P95 321.68 ms，新入口低 **4.2%**。P5 历史热态参考 134.0 / 162.4 / 117.6 ms 未复现，本轮主入口分别约 **2.4× / 1.7× / 2.4×**；不宣称达到历史基线，原因与限制见下文。
- 13 个 API 场景、每个 60 个样本，共 780 个有效请求，HTTP 200 与解析成功 100%；无慢查询告警阈值可依（见“查询成本”），最大单请求 436.35 ms。
- 降级探针：10,000 文档 P95 330.26 ms、P99 361.51 ms，响应 `degraded=true`、`reason=lifecycle_inconsistent`；写锁 BUSY 探针：P95 329.01 ms、P99 355.98 ms，0 错误、0 超时。
- 桌面 UI：1,000 文档工作台首屏约 **230–305 ms**（三轮首个非零帧），10,000 文档约 **570–607 ms**；截图显示 1k「1204 主文档 · 152 个附件」、10k「10204 主文档 · 1052 个附件」，无空白页或崩溃。

## 环境与夹具

- 源码 HEAD：`4444bc87110fb576f9dbd2c0dec97a95fcd1317d`（`batch6-142-g4444bc871`）；安装版资源 `D:\LanRAG Lite\resources\REVISION` = `b6a81da6e27136b97460aff9e986cea848d4d4d1`。Q-01 改动自 `b6a81da6e` 候选起未变化，性能测量使用安装版二进制。
- 环境：Windows 11 Pro Insider 26340，Intel i5-13500HX，32 GB RAM，RTX 4060 Laptop 8 GB，SQLite 3.53.4（WAL）。
- 隔离 profile：从真实 `%LOCALAPPDATA%\LanRAG Lite` 复制 `shared-storage/weknora.db`、WAL/SHM、`agentrag-desktop.json`、`jwt.key` 到 `tmp/q01/profile/LocalAppData/LanRAG Lite/`，不改动真实库。启动脚本 `tmp/q01/launch.ps1` 把 `LOCALAPPDATA/APPDATA` 重定向到该目录后启动 `LanRAG Lite.exe`。
- 10k 夹具：`tmp/q01/seed.py` 生成 10,000 个主文档（`q01-doc-00001..10000`）、200 个待初始化文档（`q01-pend-*`）、400 个业务族与 2,000 个成员、3,334 条注解、200 个父文档 × 5 个附件（1,000 条链接）与 50 个孤儿；每个主文档有 1 条 `ext_lifecycle_events` + 1 条 `ext_lifecycle_current`，状态按 60% active / 30% superseded / 10% stale 分布，标题按中文、英文、归档名混合。业务族成员先落 `ext_lineage_node`，再落 `ext_document_version_family`，避免 FK 残留。
- 夹具完整性：10k 库 `schema_version=42`、`migration_rows=42`、`quick_check=ok`、`integrity_check=ok`、`foreign_key_check_count=0`、`journal_mode=wal`；`knowledges=11295`（含真实 45 篇）、`chunks=942`、`lite_embeddings=423`、`models=8`。10k 库 47,652,864 字节，SHA256 `65dd755316a7e27265540d27d1292a03ef2ec870d9887652de38930edcd5b33f`。
- 1k 夹具：同脚本以 `N=1000` 生成，`knowledges=1356`；库 26,431,488 字节，SHA256 `6fea8a6e24564942bdc3469250ab5618d33b2313d640551fc80148cc533dffd3`。

## 测量方法

- 测量入口：安装版 Desktop 拉起的 Host 管理端点 `POST http://127.0.0.1:8090/management/lifecycle`，请求 `{"action":"overview","tenant_id":1,"knowledge_base_id":"708fd159-5fb9-4025-abcd-6096168d2a7c",...}`，头 `Authorization: Bearer <management_key>` 与 `X-AgentRAG-Bridge-Version: 1`。
- Core 原生路由 `GET /api/v1/knowledge-bases/:id/lifecycle` 用桌面 `api_key` 直连返回 **403 `Forbidden: API key scope does not allow this operation`**；该路由对工作台只是薄透传，桌面路径实际经 Host 管理端点，故 Q-01 以 Host 端点作为测量对象。这是本轮的边界，不是功能失败。
- 采样：每个场景先 warm 3 次，再 3 轮 × 20 次，共 60 个样本；记录 P50/P95/P99、返回 `total`、`documents` 条数、`degraded` 标志。脚本 `tmp/q01/measure.py`，输出 `tmp/q01/measure-10k.json`（684 行、11,807 字节、SHA256 `8684f8c3b63f8fa40d11b96a4b8f472b4cf0521fbcc8143e970a24088efa6fea`）。
- 场景：`legacy_default`（无 list_mode，旧入口）、`main_default`、`main_size100`、`main_sort_title`、`main_sort_title_deep`（page=100, size=100）、`main_sort_state`、`main_sort_family`、`main_sort_effective`、`main_title_filter`、`main_title_no_hit`、`main_state_filter`、`children_attachments`（document_id=`q01-doc-00050`）、`orphans`。
- 分页上限：`extensions/management/read.go:161-164` 缺省 PageSize=20，允许 1..100；`page_size=200` 返回 400 `invalid_configuration` 属预期，因此深页统一用 page=100、size=100。
- 降级探针：`tmp/q01/degraded.py` 向 10k 库插入一条不改变 current 的 `q01-evt-degraded-00001` 事件，触发 `lifecycle_inconsistent`，30 个样本后 `finally` 删除并复核 `degraded=false`。
- BUSY 探针：`tmp/q01/busy.py` 用第二个 SQLite 连接执行 `BEGIN IMMEDIATE` 持写锁，随后以 10k API 采样 30 次，记录 HTTP 状态与错误码。

## API 结果（P50/P95/P99，ms）

| 场景 | 1,000 文档 | 10,000 文档 | 返回总数（1k / 10k） |
| --- | --- | --- | --- |
| legacy_default | 46.98 / 70.30 / 75.28 | 290.44 / 335.72 / 352.80 | 1356 / 11256 |
| main_default | 39.77 / 59.48 / 62.18 | 262.39 / 321.68 / 336.41 | 1204 / 10204 |
| main_size100 | 41.02 / 60.96 / 64.47 | 266.35 / 315.37 / 330.57 | 1204 / 10204 |
| main_sort_title | 43.11 / 64.52 / 69.21 | 275.11 / 319.18 / 328.55 | 1204 / 10204 |
| main_sort_title_deep | 38.66 / 66.49 / 68.15 | 350.32 / 394.37 / 424.33 | 0 / 100 |
| main_sort_state | 43.57 / 61.05 / 62.11 | 284.90 / 358.97 / 384.14 | 1204 / 10204 |
| main_sort_family | 39.32 / 60.06 / 64.55 | 279.94 / 375.67 / 395.85 | 1204 / 10204 |
| main_sort_effective | 43.92 / 58.35 / 65.13 | 274.16 / 346.23 / 377.37 | 1204 / 10204 |
| main_title_filter | 28.26 / 47.59 / 52.84 | 205.66 / 276.70 / 284.32 | 3 / 3 |
| main_title_no_hit | 32.24 / 52.32 / 57.86 | 217.98 / 255.08 / 256.09 | 0 / 0 |
| main_state_filter | 37.72 / 61.01 / 61.36 | 241.34 / 274.31 / 305.50 | 1000 / 1000 |
| children_attachments | 27.11 / 51.48 / 52.66 | 145.09 / 188.80 / 199.27 | 5 / 5 |
| orphans | 27.57 / 48.52 / 50.10 | 144.55 / 189.07 / 194.76 | 50 / 50 |

- 所有场景 `degraded=false`；10k 最大单请求 436.35 ms，无 HTTP 非 200，无解析失败。
- 1k 深页 page=100 越过 1,204 条主文档，返回 0 条，只代表空尾页；10k 深页返回 100 条，是有效深页样本。
- 返回总数：`main` 模式扣除 1,052 个附件文档；`legacy` 模式仍按原生表返回 11,256。

### 降级与 BUSY（10,000 文档，30 样本）

| 场景 | P50 | P95 | P99 | 结果 |
| --- | --- | --- | --- | --- |
| 降级（lifecycle_inconsistent） | 288.21 | 330.26 | 361.51 | 200，`degraded=true`，total=10204 |
| 写锁 BUSY | 222.25 | 329.01 | 355.98 | 200，errors=0，degraded=false |

早期 1k 探针结果：降级 25.99/48.24/57.39 ms、total=1204；BUSY 41.00/62.09/74.23 ms、0 错误。10k 数据以本表为准。

## 基线比较

| 指标 | P5 历史热态参考 | 本轮 10k 主入口 P95 | 倍数 |
| --- | --- | --- | --- |
| 文档列表 | 134.0 ms | 321.68 ms（main_default） | 2.40× |
| 状态筛选 | 162.4 ms | 274.31 ms（main_state_filter） | 1.69× |
| 标题搜索 | 117.6 ms | 276.70 ms（main_title_filter） | 2.35× |

- P5 参考来自 `docs/design/LanRAG-Next-Workbench-v1.1.md:60`；同文档明确其为热态参考，正式预算由可重复基准和 UI 使用成本确定。本轮数据是相同夹具、相同入口、60 样本的可重复结果，建议作为 10k 新基线，而不是把历史参考当作已达成。
- 同数据对照：`legacy_default` P95 335.72 ms，`main_default` P95 321.68 ms，主入口低 4.2%；说明新入口没有比同一数据的旧入口更慢。但旧入口不含 Q-01 的状态/业务族/附件 enrich，历史 134 ms 的查询范围与本轮主入口不同，不能直接等同。

## 查询成本

- `extensions/management/workbench_list.go:14-155` 的 `workbenchOverview` 在 `ViewNative` 单个只读事务内执行 3 条核心 SQL：按状态分组的 count、孤儿计数、分页文档列表（`ORDER BY <order> LIMIT ? OFFSET ?`）；`enrichOverviewRows`（`extensions/management/read.go:238-283`）再补族、注解等页级查询。
- `tmp/q01/plan.py` 对 `main_default` 的等价 SQL 取得 `EXPLAIN QUERY PLAN`：`MATERIALIZE scoped`；`SEARCH n USING INDEX idx_knowledges_folder_path (tenant_id=? AND knowledge_base_id=?)`；`SCAN k`；3 个 `CORRELATED SCALAR SUBQUERY` 均走 `ext_lifecycle_events` 的 covering index；`USE TEMP B-TREE FOR ORDER BY`。
- 因此 10k 的主要成本是：先把 10,204 个候选物化到 `scoped`，再对全量候选做 count + 排序临时 B 树，然后才分页。本轮未发现缺失索引的直接证据；加索引是否有效需单独以 `EXPLAIN` + 对比基准验证，Q-01 不改 schema 或索引。
- SQL 语句级计时未启用：驱动层没有开启 SQLite trace；本报告用端到端 P50/P95/P99 与最大请求替代，不虚报 SQL 次数或慢查询条数。错误率为 0/780。

## 桌面 UI

- 窗口：安装版原生窗口 1280×800（高 DPI 150% 下逻辑窗口 1920×1200；窗口矩形约 213,56–1493,856）。脚本 `tmp/q01/ui-timing4.ps1` 先点击知识库列表，再点击「文档工作台」，每约 60 ms 采样内容区暗像素，首个非零帧作为首屏时间。
- 1,000 文档：三轮首个非零帧 **296 / 230 / 305 ms**；截图 `tmp/q01/knowledge-1k.png`（SHA256 `5eab323a32976f0a86ba86afa85c0f1530d0cc5e27c6f6ec7a9dde11d8b7fa5e`）显示「1356 个文档」；`tmp/q01/workbench-1k.png`（SHA256 `7fa40e14169452ff659635e1b6cf54ccbe46eb691ef42c4b6799ad9083095ed2`）显示「1204 主文档 · 152 个附件」。
- 10,000 文档：三轮首个非零帧 **607 / 571 / 570 ms**；`tmp/q01/workbench-10k.png`（1920×1200，167,757 字节，SHA256 `0e48b070fe16b5aee4fd60167876408c664c19d0a8a343782bd3ce07b86944cb`）显示「10204 主文档 · 1052 个附件」，侧栏「知识库 / 文档阅读中心 / 文档工作台 / 模型进程管理 / 工具箱」完整渲染，无空白页、无错误提示。
- 首屏只测“点击后内容区首次非零”，不含窗口冷启动、Host 首次扫描或模型加载；10k 比 1k 慢约 265–301 ms，与 API P95 增量方向一致。

## 限制与未验证项

- 单机、单进程、热缓存；不是冷启动、不是网络盘、不是多用户并发。10k 库含真实 45 篇文档与合成夹具，标题/正文分布不代表全部生产语料。
- Core 原生 API 直连因 `api_key` scope 返回 403，只测 Host 管理端点；若以后开放 Core 直连需另测。
- 降级探针是人工插入不一致事件，BUSY 探针是单写锁；不是真实磁盘满、WAL 损坏或长事务压力。
- 桌面 UI 仅 1k/10k 工作台首屏与静态截图，不覆盖附件展开、分页滚动、错误态与暗色主题；1k 首屏脚本的 RENDER_AT 未触发，但 series 首个非零帧明确可见，故记录 230–305 ms。
- 历史 134.0 / 162.4 / 117.6 ms 热态参考未复现，不宣称“达到旧基线”；如需正式性能预算，需产品/设计确认是否接受本轮 10k 新基线。

## 复现命令

```powershell
# 10k 夹具
python tmp/q01/seed.py "D:/LanRAG-Next/tmp/q01/profile/LocalAppData/LanRAG Lite/shared-storage/weknora.db"
# 启动隔离安装版
powershell -NoProfile -File tmp/q01/launch.ps1 -Root 'D:\LanRAG-Next\tmp\q01\profile'
# API 采样
python tmp/q01/measure.py
# 降级 / BUSY
python tmp/q01/degraded.py
python tmp/q01/busy.py
# 桌面首屏
powershell -NoProfile -File tmp/q01/ui-timing4.ps1
```

临时脚本与截图位于 `tmp/q01/`，不属于交付物；证据数据为 `tmp/q01/measure-10k.json`、`measure-1k.json`、`ui-timing10k.txt`、`ui-timing4.txt` 与上述截图。
