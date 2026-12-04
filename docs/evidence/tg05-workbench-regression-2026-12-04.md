---
verified_at: 2026-12-04
status: 工作台回归与共享撤销通过，分页 P95 未稳定升高
---

# TG-05 工作台组合筛选回归与分页复测

基线为 `1283639a912f7a775d88b512cda61f38bcdc638e`，候选为 `5475f8ddac418c6344527e3e1a516d571b83851b`。两版 Core 和 Host 从对应源码构建。使用同一台 Windows、同一份合成 SQLite 快照和 Windows Lite Shared 临时 profile。目标库有 1,205 份主件，另一知识库有一份对照文档和跨库标签。每次启动从相同快照复制数据库，Core 与 Host 都访问该次临时 profile 的 `weknora.db`。真实库和 TG-04A 放行记录未纳入测试。

## 复跑命令

在两个版本各自的 checkout 下使用相同的 Go 参数构建。将 `$rev` 分别设为 `1283639a` 和 `5475f8dd`，`$bin` 设为本机忽略目录 `D:/LanRAG-Next/tmp/tg05-regression-20261204`。

```powershell
$env:GOWORK = 'off'
$env:CGO_ENABLED = '1'
$env:CGO_CFLAGS = '-I D:/LanRAG-Next/tmp/nsis-1283639a/payload/build-include -Wno-deprecated-declarations'
go build -mod=readonly -tags 'lite,sqlite_fts5,production' -ldflags '-X github.com/Tencent/WeKnora/internal/handler.Edition=lite' -o "$bin/core-$rev.exe" ./cmd/server
Set-Location extensions
$env:CGO_ENABLED = '0'
go build -mod=readonly -o "$bin/host-$rev.exe" ./cmd/extension-host
```

回到隔离分支根目录运行。可省略最后两项浏览器参数，独立复跑 API、共享撤销与性能用例。启用浏览器时复用[首轮验收](tg05-workbench-tag-filters-2026-12-04.md)留下的 Workbench Web 产物和本地 Playwright 夹具。

```powershell
python -B extensions/scripts/workbench_tag_regression.py `
  --binaries D:/LanRAG-Next/tmp/tg05-regression-20261204 `
  --resources "D:/LanRAG-Next/tmp/nsis-1283639a/payload/LanRAG Lite/resources" `
  --scratch D:/LanRAG-Next/tmp/tg05-regression-20261204 `
  --web D:/LanRAG-Next/tmp/tg05-results/web-final `
  --browser-script D:/LanRAG-Next/tmp/tg05-results/probe-ui.mjs
```

## 功能与授权

工作台请求使用 `GET /api/v1/knowledge-bases/{kb}/lifecycle`、`list_mode=main`、`sort_by=title`、`sort_order=asc`。功能用例默认每页 2 条，便于验证两份命中从未筛选第 2 页移至筛选第 1 页。每例的实际授权租户、知识库、请求、预期和实测 ID／总数都写进本机 `report.json`。

固定主件 ID 为 `unknown=b2330670-e895-5c69-89f4-3b0ee41983a8`、`stale=a59565ec-3c89-52d2-b02c-cece61ae9532`、`purchase=608690e1-1f6b-5ea4-a196-100a9e97877c` 和 `control=f87eedc2-f958-526a-94f4-01a4914462c7`。

| 请求／授权 | 预期主件与总数 |
| --- | --- |
| 所有者，未筛选第 2 页 | `purchase`、`control`，总数 1,205 |
| 所有者，v2 普通组「采购或内控」与生命周期组「有效」，第 1 页 | `purchase`、`control`，总数与有效计数均为 2 |
| 所有者，v2 生命周期组内「有效或过期」并保留普通组，第 1 页每页 3 条 | `stale`、`purchase`、`control`，总数 3 |
| 所有者，现有知识库 v1 请求使用 `tag_ids` | `unknown`、`stale`、`purchase`、`control`，总数 4 |
| 所有者，组合筛选后主动清空 | 第 1 页恢复为 `unknown`、`stale`，总数 1,205 |
| 所有者，选择有效但未关联主件的标签 | 空页，总数 0 |
| 所有者，错组、软删、跨库 ID | HTTP 400，不返回主件或计数 |
| 另一租户读者，未共享／获授组织 Viewer／撤销后同一 JWT | 先拒绝。获授后返回 `purchase`、`control`，总数 2。撤销后带条件和无条件的请求均拒绝，响应不含主件、总数或统计字段，读者仍能访问组织，所有者仍能查看原结果 |

共享用例通过本地组织、邀请和知识库共享 API 建立授权，再通过原生共享删除 API 撤销。它使用两个合成租户和同一个读者 JWT，不依赖重新登录或伪造授权。v1 用例只回归既有 OR 行为。

基线 2 项、候选 14 项 API 用例全部通过。撤销前读者响应为 HTTP 200，包含预期两份主件和总数 2。撤销后两次均为 HTTP 403，没有文档 ID、总数或统计字段，读者同一令牌仍可访问所属组织。构建后的浏览器工作台通过真实的应用和清空操作。

## 无筛选第 2 页

在 Windows 10.0.26340 的同一机器上使用 `list_mode=main`、`title asc`、每页 20 条。同一 SQLite 快照为每个进程组合重新复制，Host 对账和轮询分别固定为 1 分钟和 1 秒。三轮的顺序为基线／候选、候选／基线、基线／候选。每次请求组合预热 10 次，再采样 40 次。每个样本都校验 HTTP 状态、文档 ID 顺序和总数。延迟按本机 HTTP 端到端测量，P95 用最近秩法，单位为毫秒。

| 轮次 | 基线样本／错误 | 基线 P50／P95 | 候选样本／错误 | 候选 P50／P95 | P95 差值 |
| --- | --- | --- | --- | --- | --- |
| 1 | 40／0 | 17.29／34.55 | 40／0 | 18.33／41.41 | +6.86 |
| 2 | 40／0 | 15.16／39.30 | 40／0 | 15.19／38.51 | −0.79 |
| 3 | 40／0 | 14.99／37.04 | 40／0 | 13.90／32.66 | −4.38 |

首轮记录的 **33.07 → 39.93 ms** 保留在原证据。本次三轮的 P95 差值方向不一致，只有第 1 轮出现同方向升高。本机未稳定复现该差异，生产性能仍待独立评估。

## 候选 v2 第 1 页

在各候选轮次的无筛选采样结束后，单独预热和测量 v2 第 1 页。每页仍为 20 条，命中固定的两份主件。

| 轮次 | 样本数 | P50／P95（ms） | 错误数 |
| --- | --- | --- | --- |
| 1 | 40 | 13.68／33.41 | 0 |
| 2 | 40 | 13.48／29.13 | 0 |
| 3 | 40 | 12.75／31.88 | 0 |

合计 360 次计时请求和 90 次预热，错误均为 0。两版各自的 Core 和 Host 构建均自然退出 0，完整探针退出 0。本机原始请求断言、二进制哈希与样本见 `tmp/tg05-regression-20261204/tg05-shared-wdzjnwd_/report.json`，日志和临时数据库留在忽略目录。

## 未覆盖

本轮未连接真实库，未测生产规模、并发、安装版或干净 Windows。共享验证覆盖一条组织 Viewer 共享从授予到撤销的流程。知识库原生列表仍回归既有 v1，原生列表 v2 和 RAG／Agent 未接入。
