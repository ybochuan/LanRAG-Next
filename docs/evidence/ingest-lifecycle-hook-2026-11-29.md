---
verified_at: 2026-11-29
status: 入库终态 Hook 首批接线及 Host 隔离验收
---

# 入库终态 Hook 首批验收

基线 `63ec50422`，`sync/v0.9.1`。首批事件为 `terminal` 阶段的 `completed` 和 `failed`，接线包括索引后的直接终态、子任务耗尽或清退后的完成、以及 Lite 和队列共用的重试耗尽回调。取消、替换、停滞恢复以及解析、分块、索引中间事件的覆盖另行验证。

Core 在原生写入成功后对同一文档快照使用其 UTC 更新时间作为 `source_event_id`。已知的原生尝试号随 DTO 发送，缺省为 `0`。队列最多等待 64 个事件，单个投递限时 500 毫秒。队列满或投递失败时记录固定事件码，周期对账恢复原生当前状态。Core 在通知送达前退出时，原始事件历史可能缺失。

Host 使用版本 1 和独立凭据，按租户与知识库校验范围。扩展 schema 42 将原始事件存入 `ext_ingest_events`。事务持久提交后返回 `accepted`、`duplicate` 或 `stale`。同键异内容或相同最新时间的矛盾状态返回 409，写入失败返回 503。迟到记录保留供审计。Host 同步比较已持久化的原始事件和最近一次原生对账时间。

收件事务独立确认原始事件。较新的事件唤醒已有对账，连续扫描至少间隔 5 秒或既有扫描间隔中的较短值。对账仍以 Core API 返回的当前状态为依据。生命周期事件、当前状态和 Outbox 复用既有原子写入路径。

| Windows 验证 | 结果 |
| --- | --- |
| `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python scripts/check_module_boundary.py`，在 `extensions/` 执行 | 退出 0。边界检查验证 334 项依赖（含新增 ingest 包），扩展模块独立。 |
| `go test -mod=readonly ./... -count=1`，在 `extensions/` 执行 | 最终复跑退出 0。新测试所在的 `bridge`、`host` 及 `contract`、`ingest`、`lifecycle`、`store` 均通过；此前 `business`、`corrections` 的 Windows `renameat: The handle is invalid` 在补齐 042 迁移测试清理后未再出现。 |
| `go test -mod=readonly ./bridge ./contract ./host ./ingest ./store -count=1`，在 `extensions/` 执行 | 退出 0，五包通过。 |
| `go test -mod=readonly -race ./bridge ./host -run 'Test(IngestEventDurableACK\|WorkerIngestEventWakesVerifiedReconciliation\|IngestCredentialRequiresDedicatedWorkerKey)' -count=1`，在 `extensions/` 执行 | 退出 0，Bridge 和 Host 新增用例通过。 |
| Core 定向测试，`CGO_ENABLED=1`，使用 `sqlite_fts5` | 退出 0。Bridge 验证确认收件的格式和 500 毫秒时限。Repository、Service、Router 和桌面进程启动包的定向回归通过。 |
| `python -B extensions/scripts/status_doc.py --check` 和 `git diff --check` | 退出 0。 |

Core 定向命令在仓库根目录执行。

```powershell
$env:CGO_ENABLED = '1'
go test -mod=readonly -tags sqlite_fts5 ./internal/extensionbridge ./internal/application/repository ./internal/application/service ./internal/router ./cmd/desktop/agentrag -run 'Test(IngestEvent|FinalizeSubtask|CompleteProcessingWithoutSubtasks|TaskPendingOps_DrainUnclaimed|.*DeadLetter|.*Knowledge.*(Processing|Status)|Finaliz.*State|SavedDesktopState|BootstrapUses)' -count=1
```

隔离验证使用真实回环 HTTP 与临时 SQLite。覆盖专用凭据和范围、版本及请求大小、写入故障与回滚、重开后重复收件、冲突、迟到通知和核实原生完成后才推进治理。未执行安装包发布或真实桌面文档入库验收。
