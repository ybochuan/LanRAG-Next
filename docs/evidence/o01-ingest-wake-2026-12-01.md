# O-01 终态事件唤醒复验（2026-12-01）

## 背景

`TASK_BACKLOG.md` 的 O-01 在 2026-11-30 记录：工作树与未改动的 `05d50e66c` 各三次串行运行 `TestWorkerIngestEventWakesVerifiedReconciliation`，均为两次通过、一次 EOF；全量并行另出现一次 503。本文件记录 2026-12-01 在 HEAD `b6a81da6e` 上的复验。

## 环境

- 源码：`b6a81da6e`（`batch6-133-gb6a81da6e`），工作树干净（除本路线图未提交改动）。
- `git log --oneline 05d50e66c..HEAD -- extensions/host extensions/ingest` 无输出：两目录自基线以来未改动。
- Windows：go1.27.0 windows/amd64，原生 Go 工具链。
- WSL：Ubuntu 26.04，`/usr/local/go/bin/go` go1.26.0，`GOWORK=off`、`GOFLAGS=-mod=readonly`。

## 命令与结果

| 运行 | 命令 | 结果 |
| --- | --- | --- |
| Windows 串行 8 次 | `go test -mod=readonly ./host -run TestWorkerIngestEventWakesVerifiedReconciliation -count=8 -v` | 8/8 PASS，单次 10.09–10.14s，包 80.961s |
| WSL 串行 12 次 | 同上，`-count=12` | 12/12 PASS，单次 10.09–10.20s，包 121.743s |
| WSL 整包 2 次 | `go test -mod=readonly ./host -count=2` | `ok ... 49.851s` |
| WSL 全模块 2 次 | `go test -mod=readonly ./... -count=2` | 全部 `ok`，host 49.958s，无 FAIL/EOF/503 |

两平台合计 20 次串行目标用例、4 次整包/全模块运行，未复现 EOF，也未复现 503。

## 单次 10 秒耗时归因

临时插桩（已还原，`git checkout -- extensions/host/ingest_test.go`，工作树无残留）测得：

```
phase first-scan 5.1361364s
phase verified 10.140926s
phase shutdown-start 10.1414346s
```

10 秒由两次唤醒合并窗口构成，不是关停停滞：`extensions/ingest/reconcile.go:126-147` 的 `waitFor` 在收到 `Wake` 后只把等待缩短到 `min(delay, 5*time.Second)`，以免大批量入库逐条扫描全库；`extensions/host/application.go:191` 建立容量 1 的 `ingestWake`，`:195` 交给 `Reconciler.Wake`。因此每次 `post` 之后约 5 秒才发生下一次扫描，两次 post 即约 10 秒。关停本身在 0.001 秒内完成（`phase verified` 与 `phase shutdown-start` 差约 1 毫秒）。

## 结论与限制

- 当前 HEAD 上 O-01 的 EOF 未复现；`05d50e66c..HEAD` 未改动 `extensions/host`、`extensions/ingest`，因此这不是“代码修复后转绿”，而是运行环境差异下的未复现。
- 2026-11-30 的 EOF 与 503 出现在受沙箱限制的执行环境中；本轮复验在原生 Windows 与 WSL 上完成，未再出现。不能据此宣称终态事件路径已证明零缺陷。
- 真实负载（大批量入库、Core 与 Host 同机竞争、生产安装版）仍未压测，保留为待验项。