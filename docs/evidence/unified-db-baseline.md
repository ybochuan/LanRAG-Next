# 统一数据架构与信息治理专项 P0 基线

2026-11-28。实施基线是 `sync/v0.9.1` 上的 `c05942701540a780331205cbdbb812363a5398e1`，`git describe --tags --always` 返回 `batch6-127-gc05942701`。`git merge-base --is-ancestor v0.9.1 HEAD` 返回 1，本地 `v0.9.1` tag 并非当前 HEAD 的祖先。上游冻结记录为 WeKnora v0.9.0 / `f17ee8a`。开工时已跟踪文件无改动，实施冻结版方案是用户已有的未跟踪文件。

| 采集项 | 结果 |
| --- | --- |
| WSL2 Ubuntu | 内核 `6.18.58.1-microsoft-standard-WSL2`，Linux Go 1.26.0，Windows Go 1.27.0 |
| 运行环境 | 首次只读查询时 Ubuntu 为 Stopped。启动发行版后读取元数据，未观察到 Core / Host 服务进程 |
| 默认 WSL 数据目录中的原生文件 | `~/.local/share/agentrag/weknora.db`，ext4，device/inode `2096/29169`，1,949,696 B，WAL 0 B |
| 默认 WSL 数据目录中的扩展文件 | `~/.local/share/agentrag/agentrag_ext.db`，ext4，device/inode `2096/29595`，1,163,264 B，WAL 0 B |
| 当前数据覆盖 | `knowledges`、`knowledge_bases`、`chunks`、`resources` 及扩展 Outbox 计数均为 0。已只读核对有数据的历史成对备份 |
| 已找到的二进制 | 仓库根 `WeKnora-lite` 及已有 `data/launcher-run-0pJmW4/extension-host` 均含 Go 1.26.0 编译信息，依赖分别为 mattn 1.14.24 / sqlite-vec 0.1.6 和 modernc 1.61.0。Go 编译信息没有 VCS revision；这两份静态产物未作为当前运行版本证明 |
| 文件资源 | 原件和附件资源从 Core `resources` 及存储后端绑定追踪。Host 已有 `AGENTRAG_CORRECTION_DIR`、`AGENTRAG_PARSER_ARTIFACT_ROOT`，仅 parser 模式还可能使用 `.parser-state.sqlite`。启动器及桌面端可设置不同路径。空数据目录无可供抽样的业务资源，代表性副本仍须核对原件、附件、解析产物及路径映射 |
| 发布顺序 | WSL 启动器 separate 工作模式先启动 Host 再启动 Core。shared 方案要求先由原生 migrator 完成，再执行 Host migration，启动顺序须在 P3/P4 验证 |

## P0 实现和阶段状态

C-10 源码修复复用原生 Viewer/KB 授权及直接返回错误的 `GetKnowledgeTags`，只有查询成功且确实无关联时才返回 `tags: []`。新版显式响应标注 `tags_verified: true`，否则 Host 拒绝投影。扩展仅在确认收到原生路由器的旧版缺路由响应后读取旧 DTO。该行为支持发布前识别同名但仍存在旧缺陷的 Core。

已采集两库的对象目录、迁移账本与只读完整性结果。原生文件有 14 张与扩展库重名的空表，当前扩展文件仍是只有版本号的旧迁移账本，待在候选库明确这些对象的处置并核对历史 DDL。WSL 隔离驱动夹具发现 Core 的实际链接版本未满足共享 WAL 门槛。P1/P2 维持 separate，权限、消费者和实时服务验收需要代表性夹具。

## 成对备份覆盖

| 备份 | Native 行数 | Governance 行数 | 用途 |
| --- | --- | --- | --- |
| `data/backups/p1-20261107-143930` | 1 个库，79 份文档，13,565 个 chunk，201 条资源记录 | 69 条生命周期 current，140 条 Outbox，700 条历史标签失败 | 旧 Schema、有数据的迁移与资源路径验收候选。该代没有业务发布头和附件链接表 |
| `data/backups/kb-reset-20261128-163723` | 1 个库，1 份文档，1 个 chunk，8 个生命周期标签与 1 条关联 | 1 条生命周期 current，1 条文档版本，2 条已完成标签投影，10 条标签失败 | 当前 schema 51/41 的迁移兼容与投影历史候选。两库完整性为 ok，外键违规为 0，无版本发布头、附件链接或关系 |

两组数据可用于不同阶段的对比验证。当前 Schema 下的版本族发布头、跨库关系、附件及撤销权限需用代表性夹具补足。备份以只读方式核对，没有复制或恢复到运行数据目录。

## 验证记录

| 检查 | 退出状态与结果 |
| --- | --- |
| Windows Core `go test -mod=readonly ./internal/handler -run 'Test(GetKnowledgeTagIDs\|ParseCommaSeparatedTagIDs)' -count=1` | 定向覆盖严格标签查询和故障注入 |
| WSL Core `go test -mod=readonly -tags sqlite_fts5 ./internal/handler -run 'Test(GetKnowledgeTagIDs\|ParseCommaSeparatedTagIDs)' -count=1` | 0。首轮模块代理 TLS 超时，复验使用本机模块下载缓存 |
| WSL 扩展 `go test -mod=readonly ./... -count=1` | 0 |
| Windows 扩展 `go test -mod=readonly ./taggov ./weknora ./host ./integration -count=1` | 0 |
| Windows 扩展 `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`gofmt -l .` | 0，无格式问题 |
| `go env GOMOD GOWORK`、`go list -deps -f '{{.ImportPath}}' ./...`、`python scripts/check_module_boundary.py` | 扩展独立 module，无 workspace。依赖检查 332 个包，WeKnora internal 依赖为 0 |
| `python -m unittest discover -s scripts -p '*_test.py' -v` | 0，58 个用例中 54 通过、4 跳过 |
| WSL `CGO_ENABLED=1 go build -mod=readonly -tags sqlite_fts5 -o <临时目录>/WeKnora-lite ./cmd/server` 与 `python3 extensions/scripts/governance_e2e.py` | 均为 0。脚本从当前扩展源码构建 worker 并启动两个进程，使用临时 SQLite 和回环模型夹具。覆盖有效文档、转 stale、Agent/MCP 归档许可、授权列表和 Host 失联时零生成 |
| Windows 扩展 `go test -mod=readonly ./... -count=1` 实施前基线 | 1。business、corrections、parser 的 `renameat` 无效句柄和档案 503 在此环境复现。WSL 扩展常规全量通过 |
| Windows Core `go test -mod=readonly ./internal/handler -count=1` | 1。失败点为 `TestDataSourceScheduleAPIRejectsInvalidCron` 和两个 `TestBatchDownloadKnowledge*` 用例 |
| WSL 扩展 `CGO_ENABLED=1 go test -mod=readonly -race ./... -count=1` | 1。Host 的 `TestParserHostConfigAndRealMountedRoute` 在 5 秒内未观察到启动事件。该用例单独运行仍超时，使用未修改的 HEAD 单独运行耗时 4.917 秒并通过。全量 race 门禁保持未通过 |

本轮以本机隔离构建代替直接启动现有服务。生产 Core/Host 成对发布、真实知识库、真实模型、前端部署和 Shared 写负载仍需对应阶段验收。

- [SQLite 双驱动实测](sqlite-driver-compatibility.md)
- [Schema 与迁移账本盘点](native-extension-schema-inventory.md)
- [标签投影生产与消费点](tag-projection-consumer-inventory.md)
- [跨进程写锁审计](cross-process-write-lock-audit.md)
