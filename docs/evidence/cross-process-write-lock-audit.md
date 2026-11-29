# P0 跨进程写锁源码审计

| 路径 | 当前写入和等待位置 | Shared 验收关注点 |
| --- | --- | --- |
| Core 检索 → Host `before_retrieve` | `internal/extensionbridge/client.go` 的 500 ms 本机请求，`search_parallel.go` 在原生检索执行前调用，Host 使用治理读事务判定 | 用重叠写负载核对当前策略读延时及 fail-closed，禁用跨进程写锁等待 |
| Core 文档删除 → Host 附件回收 | Core `executeKnowledgeDelete` 在修改原生状态前调用 `before-attachment-delete`，Host 写回收意图后 ACK。后续执行器才调用原生接口 | 对删除、重试和未知 ACK 注入，验证两侧写事务都不跨越同步调用 |
| Host 标签 Outbox → Core | `outbox.Store.Claim` 单事务领 lease 后交给分派器；`taggov.Writer` 串行执行读/合并/替换/回读；标签映射和失败记录单独提交 | 持续检查 lease 提交/重领，原生手工并行编辑的覆盖窗口按 P2 处置 |
| 修订、拆分、清理/回收 → Core | `business/revision.go`、`business/split.go` 先持久化 intent / 状态，再发远端请求，根据回执和对账更新事实；`cleanup/service.go` 通过事务边界前后驱动状态和原生调用 | 用挂起网络与 WAL 持锁夹具验证跨进程往返与中断恢复，未知结果先对账 |
| Parser/附件/来源文档 | parser 需要持久化任务意图、文件屏障与 ACK 的顺序；Core 侧还有解析副作用、附件及 source run Bridge 调用 | 用失败注入覆盖目录落盘、数据库提交、已发远端请求与 ACK 遗失。可见的代码顺序不能替代双进程验收 |
| 管理列表/计数、清理与归档检索 | `store.ViewNative` 对 ext 文件和 Native 文件以 `mode=ro` 打开并临时 `ATTACH DATABASE AS weknora`；调用点包括 `management/list.go`、`cleanup/service.go`、`attachmentcleanup/{service,reclaim}.go` 和 `mcp/archive.go` | shared 使用固定普通表字段查询，验证同一文件不 self-ATTACH、读事务不会因远端 I/O 被拉长 |

`management/list.go` 的 `titleFallbackPage` 在打开扩展只读事务并扫描时批量调用 Core 标题接口。这不是写锁环，但长读可能拖住 WAL checkpoint，应纳入 shared 持锁与 WAL 增长测试。附件清理有按 ID 查询 `weknora.knowledges` 的路径，读适配时须逐个核对入口约束和结果作用域，不能只批量替换表前缀。

当前是 separate 源码点位审计。双写、跨进程等待环的实测留在 shared 写负载和故障验收。普通共享库连接不应访问 `lite_embeddings_fts`、`vec0` 或影子表。
