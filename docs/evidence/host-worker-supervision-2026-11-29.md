---
verified_at: 2026-11-29
status: Host 任务监督首批实现，Windows 隔离验收通过
---

# Host 任务监督首批改造

源码基线为 `63ec50422`。`application.go` 负责组装存储、治理接口和后台任务，`runtime.go` 管理监听及关闭顺序，`supervisor.go` 处理意外退出。

| 任务类别 | 循环 | 意外退出处理 |
| --- | --- | --- |
| 关键 | 对账、Outbox、业务期限、生命周期依赖、附件清理、清理扫描、证据留存 | 撤销就绪，取消在途 HTTP 请求，关闭 Host。停止各任务后释放解析连接、标签写入器和数据库。 |
| 可独立恢复 | 勘误投影、附件标题同步、复核／附件／反馈／清理通知、复核扫描、业务族建议扫描 | 在后台按指数退避和抖动重启。退避上限 30 秒，重启后连续运行 30 秒退出降级列表。 |

监督对象是任务循环的意外返回。循环内部已有的单次处理错误、重试和对账策略继续由各任务处理。就绪检查沿用 HTTP 状态与 `status`、`scope` 字段，降级任务名称在 `degraded_workers` 中返回。`/metrics` 以固定任务名统计 `host_worker_exits_total` 和 `host_worker_restarts_total`，退出事件记录受控结果类型。

故障注入使用独立临时数据库和回环 HTTP。可选任务退出时，有效文档仍获准，未知文档仍被排除。关键任务退出时，就绪、在途检索和后续检索均返回 503。收尾测试确认其余任务退出前数据库保持可用。虚拟时钟测试验证重启观察期结束后清除降级状态。

| Windows 验证 | 退出状态 |
| --- | --- |
| `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python -B scripts/check_module_boundary.py` | 0 |
| `go test -mod=readonly ./host ./bridge -count=1` | 0 |
| `go test -mod=readonly ./... -count=1` | 最终复跑退出 0。新增 042 迁移后曾出现 `business` 的 `TestReviewedCorrectionPublicationReplacementAndMarkdown` 与 `corrections` 的 `TestCorrectionUpgradeBridgeManagementAndRetention` 的 Windows `renameat: The handle is invalid`；补齐测试库 042 表清理后全量通过。 |
| `go test -mod=readonly -race ./host -run 'Test(OptionalWorker\|CriticalWorker)' -count=3` | 重复运行时 Windows ThreadSanitizer 报告 `failed to restore address`。 |
| `go test -mod=readonly -race ./host -run '^TestCriticalWorkerExitFailsClosedAndJoinsWorkersBeforeClosingDatabase$' -count=1` | 0 |
| `go test -mod=readonly -race ./host -run '^TestOptionalWorker' -count=1` | 0 |

模块边界检查首跑退出 0。复跑时，脚本内的 `go list` 超过 60 秒。最终七个 Go 改动文件另做了原生 `internal` 导入扫描，退出 0。

这批交付为扩展源码和隔离验收。安装版部署、上游和前端检查沿用各自的发布验收。
