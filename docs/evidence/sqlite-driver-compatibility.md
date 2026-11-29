# P0 SQLite 双驱动基线

在 WSL2 Ubuntu ext4 的临时目录使用当前仓库依赖。Core 夹具使用 Lite 构建标签 `sqlite_fts5`、sqlite-vec 注册和 Core 的原生 DSN。Host 夹具调用当前 Host 使用的 `store.OpenDurable` 及 `ViewNative`。以下为实际隔离连接输出。已有 Core 和 Host 服务均未运行，活跃生产连接的版本、Source ID 和逐连接 PRAGMA 尚未采集。

| 连接 | 驱动 | SQLite | Journal | synchronous | busy timeout | FK | autocheckpoint | query_only |
| --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: |
| Core Lite | mattn/go-sqlite3 v1.14.24 | 3.46.1 | WAL | NORMAL | 5000 ms | 1 | 1000 | 0 |
| Host writer | modernc.org/sqlite v1.61.0 | 3.54.1 | WAL | FULL | 5000 ms | 1 | 1000 | 0 |
| Host 独立 reader pool | modernc.org/sqlite v1.61.0 | 3.54.1 | WAL | NORMAL | 5000 ms | 1 | 1000 | 1 |
| Host `ViewNative` 附接 reader | modernc.org/sqlite v1.61.0 | 3.54.1 | WAL | FULL | 0 ms | 0 | 1000 | 1 |

`sqlite_source_id()`：

```text
Core  2024-08-13 09:16:08 c9c2ab54ba1f5f46360f1b4f35d849cd3f080e6fc2b6c60e91b16c63f69a1e33
Host  2026-10-16 14:45:20 555e07ef33f69a0957d24d8e555b702464a131d6f1607f4c3c1e4551e8e6ca76
```

两驱动启用 `ENABLE_FTS5`，`THREADSAFE=1`，并使用 4096 字节默认页大小。Core 的 Lite 夹具成功创建 FTS5 和 `vec0` 虚表。Host 附接后可以查询原生普通表，读取夹具 `vec0` 会报告 `no such module: vec0`。P3 的普通表白名单和原生索引验证须覆盖这项区别。附接连接的 busy timeout 和 FK 设置与 Host reader pool 不同，不能将池设置填作该连接的实测值。

**Shared WAL 当前不放行。** Core 实测 3.46.1 且源码标识早于 WAL-reset 修复。官方列出的首次修复版本是 3.51.3，已列出的旧分支修复版本为 3.44.6 和 3.50.7。Host 3.54.1 已在修复版本范围内。Core 需要带修复的实际链接版本或可验证的补丁证据，再用两套发布产物逐连接验证并发写、checkpoint、备份恢复、FTS5 与 vec0。当前保留 Host FULL，未调整 WAL 参数。 [SQLite WAL 文档](https://sqlite.org/wal.html#the_wal_reset_bug)

## Windows 桌面共享库隔离验收（2026-11-28）

- Windows x64、Go 1.27.0。使用桌面源码和 `sqlite_fts5` 编译的测试驱动实际链接 `go-sqlite3 v1.14.50` / SQLite 3.53.4，Source ID 为 `2026-07-24 19:02:57 bf7c7f30031888f4e796e429ab3978879485813aaca6f641c7b33e4e09459bcc`。Core 连接实测 WAL、NORMAL、5000 ms、FK 开启、1000 页自动 checkpoint。独立 Host Store 进程以共享模式打开同一文件，启动校验要求修复版本、WAL、FULL、5000 ms、FK 开启及 1000 页自动 checkpoint。
- 离线合库经实际 Extension Host 命令构建候选，桌面的校验与发布函数选中新文件。旧文件仍在，重复迁移检查返回成功。Core 在候选库上成功查询 FTS5 与 vec0。Core 持有写锁后释放，两个进程分别提交 41 条和 40 条记录。杀死持有未提交事务的 Host 进程后未出现该记录，原提交记录仍在，TRUNCATE checkpoint、完整性和外键检查通过。
- 扩展 Store 定向验证源库字节、行标识、自增高水位和独立迁移账本。匹配已知迁移 DDL 的重名空表仅在候选库替换，任一重名表有数据时拒绝。共享模式下 Host 写连接拒绝原生写入。同库启动的 Host HTTP 测试验证工作台的租户过滤、原生标题、待处理与过期状态、检索允许与排除。共享模式的附件回收重启和 MCP 归档检索授权测试通过。独立探针进程在 127.0.0.1:8090 返回 `healthz` HTTP 200。
- 扩展构建、vet、模块门禁和 Windows 探针模式夹具通过。Windows 全量扩展测试中 `business`、`corrections`、`parser` 的文件发布失败在基线 `c05942701` 独立复现。真实安装、真实数据迁移、长时写负载及合库后新增数据拆回待验。
- 完整桌面包用 `desktop,sqlite_fts5,production` 标签完成 Go 测试编译与程序构建，均退出 0。安装入口的隔离测试使用临时打包目录和真实 Extension Host 子进程，连续 10 轮退出 0，覆盖配置锁冲突、候选库发布和显式迁移重试。安装器和完整程序交互式启动留待发布验收。

## P5 便携启动、升级与持续写入（2026-11-28）

- 构建基线为 `c05942701540a780331205cbdbb812363a5398e1` 与当前工作树。桌面、启动器、Host 和模型管理器重新构建，当前前端以 Lite 模式构建，均退出 0。便携目录为 `tmp/unified-desktop-p5/LanRAG Lite`。本机已有的 llama.cpp 运行资源复用前核对为 b12431。
- 便携版首次初始化 Core 后，在生成的临时数据库副本中种入一个测试知识库。完整程序启动后的 `scripts/test-windows-lite.ps1` 退出 0，Core 健康、Host 就绪、`StorageMode=shared`、限域知识库为 1，未知文档和匿名 MCP 请求均被拒绝。单个 `weknora.db` 有原生知识库和 41 条带校验和的扩展迁移记录。关窗后进程退出 0，Core 地址文件被清理。
- 另用实际 Core 初始化的原生 Schema 和扩展迁移生成隔离双库。完整程序以 `separate` 启动并关窗，便携启动器的 `--unify-database` 退出 0。重启后探针以 `shared` 通过。候选库保留治理标记与 41 条迁移记录，完整性和外键检查通过，两份源库 SHA-256 与合库前一致。带配置锁的独立命令验证也通过，锁占用时退出 1，释放后合库及重试均退出 0。
- Windows `TestDesktopSharedWAL` 用 `LANRAG_TEST_SHARED_SOAK=1` 持续 181.931 秒。同一 WAL 上每侧提交 1,200 笔，抽样 WAL 峰值 119,512 字节，PASSIVE checkpoint 的 busy 返回累计为 0，Core 写入 P95 为 0.508 ms，P99 为 12.349 ms。Host 崩溃回滚和事后 checkpoint 通过。该结果是双写夹具的测量值，三组同数据性能对照另验。
- 增量拆回演练从同一份已写入共享库通过 Core SQLite Backup API 构建快照，再用 Host 驱动将已验证的扩展对象和数据导出。拆出的候选保留 41 条原生记录、40 条扩展记录、扩展迁移历史与 FTS5／vec0 查询能力。两库完整性和外键检查通过，共享源库记录保持一致。演练只生成和读取临时副本。
- `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、模块门禁及 `go test -mod=readonly ./store ./host ./management ./attachmentcleanup ./mcp -count=1` 均退出 0。沙箱无法解析 NSIS 下载地址且自动审批拒绝提权请求，本轮交付形态为便携候选。WebView2 初始化和原生窗口关窗已实测，调试端口未暴露，界面逐项交互、真实历史备份及完整 RAG 联合矩阵待验。

## P5 工作台索引修正与检索故障恢复（2026-11-28）

原生 `knowledges.tenant_id` 为 INTEGER，扩展生命周期、附件关系和附件语义键为 TEXT。原查询在原生与扩展域关联时扫描扩展表。在同一份 1,000 文档只读副本上，`EXPLAIN QUERY PLAN` 从 `SCAN c LEFT-JOIN` 和附件索引扫描改为使用生命周期主键及附件索引查找，状态计数结果一致。单次 SQLite 状态计数从 44.785 ms 降至 2.627 ms。修正位于 `extensions/management/list.go`，使用原生租户 ID 的十进制文本进行关联，保留租户、知识库、文档匹配及有效事件校验。

测试使用同一便携 Core、启动器及资源，以及重新构建的 `extension-host.exe`。未修正的候选在 1,000 文档已完成三轮，列表热态 P95 为双库 419.884 ms、单库 397.564 ms。未修正的双库与单库候选在 10,000 文档的首个列表请求均返回 HTTP 503。双库基线执行在该请求退出 1。单库单独复测确认相同返回。修正后两种模式均以克隆的合成知识库和相同记录运行三轮，交替顺序。每轮每接口记录一次 Host 就绪后的首个请求和 30 次后续请求。每次校验 HTTP 成功、非降级、匹配数、各状态计数和 20 条以内的文档顺序。

| 文档数 | 存储 | 接口 | 首次中位数 ms | 热态 P50 ms | P95 ms | P99 ms |
| ---: | --- | --- | ---: | ---: | ---: | ---: |
| 1,000 | 双库 | 列表 | 59.289 | 42.078 | 61.994 | 74.157 |
| 1,000 | 单库 | 列表 | 24.085 | 19.761 | 40.674 | 47.682 |
| 1,000 | 双库 | 状态筛选 | 62.125 | 44.051 | 61.725 | 81.537 |
| 1,000 | 单库 | 状态筛选 | 25.449 | 22.346 | 38.887 | 42.888 |
| 1,000 | 双库 | 标题搜索 | 48.392 | 38.926 | 57.821 | 75.022 |
| 1,000 | 单库 | 标题搜索 | 24.923 | 17.824 | 35.949 | 46.611 |
| 10,000 | 双库 | 列表 | 146.258 | 141.784 | 168.793 | 181.513 |
| 10,000 | 单库 | 列表 | 97.474 | 113.100 | 133.955 | 137.747 |
| 10,000 | 双库 | 状态筛选 | 143.261 | 175.296 | 212.593 | 237.549 |
| 10,000 | 单库 | 状态筛选 | 131.314 | 143.550 | 162.436 | 178.795 |
| 10,000 | 双库 | 标题搜索 | 121.861 | 135.665 | 158.594 | 169.983 |
| 10,000 | 单库 | 标题搜索 | 84.555 | 104.399 | 117.638 | 260.602 |

`python -B tmp/unified-desktop-p5/perf-p5.py` 在重建候选上退出 0。10,000 文档的共享标题搜索出现一次长尾。本轮覆盖同一实现的双库和单库对照。冻结方案 B 组依赖 P1 治理读模型和 P2 标签去投影，两项仍待补齐。

`python -B tmp/unified-desktop-p5/rag-p5.py` 在重建候选上退出 0。隔离便携应用使用本地确定性模型夹具与实际 Core／Host。通过正式接口发布文档、索引并等待 Host 对账为 active。有来源的正文进入模型并生成答案。经生命周期接口将文档变为 stale 后，同一会话和已知文档 ID 的请求在模型与重排输入均未携带正文、描述或旧答案标记。八个并发规则保存请求返回一个 HTTP 200、七个 HTTP 409，规则版本前进一次。停止隔离 Host 后，Core 记录 fail-closed，生成调用为零。Host 自动重启恢复就绪，失效状态可读。关闭桌面进程退出 0，并清理 Core 地址文件。

`python -B tmp/unified-desktop-p5/attachment-p5.py` 在重建候选上退出 0。通过正式接口上传父文档与独立 DOCX 附件，校验同一数据库中的原生文档和唯一活动所有权记录。改名同步到 Core 并可通过工作台标题查找。解除关联后下载返回 HTTP 403，恢复后可下载与上传字节一致的原件。正向测试配置本地确定性模型和 Office DocReader 夹具。未配置 DocReader 时曾复现 `DOCREADER_UNAVAILABLE`。等待父文档对账后，早期出现的一次工作台列表 HTTP 400 未在成功轮复现。

重建候选通过 `scripts/test-windows-lite.ps1`。完整 WebView 页面交互仍受桌面自动化连接故障阻塞。生产版本的解析服务、Agent／MCP 完整矩阵、真实历史数据及 NSIS 安装和升级仍待验证。源数据库使用先前合成夹具的 SQLite 备份。

扩展模块内的 `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`go list -mod=readonly -deps -f '{{.ImportPath}}' ./...`、`go test -mod=readonly ./management ./store ./host ./attachmentcleanup ./mcp -count=1` 和模块门禁均退出 0。`python -B -m unittest discover -s scripts -p "*_test.py" -v` 退出 0，共 58 项、跳过 4 项。Windows 全量 `go test -mod=readonly ./... -count=1` 退出 1，失败仍在此前基线复现的 `business`、`corrections`、`parser` 三包。便携候选二进制校验清单位于 `tmp/unified-desktop-p5/patched/SHA256SUMS.txt`。

## P5-3 读性能复测（2026-11-29）

用户确认 P5-2 独立 Windows 验收通过。使用 `tmp/p5-2-20261129/new-candidate` 复核 699 项 SHA256，并用同一台 Windows 主机、同一候选和同一合成种子，交替运行 separate 与 shared。复用 `tmp/unified-desktop-p5/perf-p5.py` 的工作台 HTTP 检查。每次请求校验匹配数、生命周期计数、顺序及非降级响应。1,000 文档两种模式各完成两轮，每接口记录 60 个热态样本。

| 接口 | 双库 P50/P95/P99（ms） | 单库 P50/P95/P99（ms） |
| --- | --- | --- |
| 列表 | 44.584 / 73.295 / 108.352 | 19.121 / 39.175 / 43.603 |
| 失效状态筛选 | 49.635 / 77.815 / 105.269 | 22.249 / 45.435 / 48.749 |
| 标题搜索 | 50.240 / 72.273 / 78.900 | 18.349 / 41.560 / 44.422 |

自动审批以可能向未确认信任的 Visual Studio 遥测端点发送环境或运行数据为由拒绝继续，桌面复测缺少退出记录。原始结果保留在 `tmp/p5-3-20261129/read-storage-comparison.json` 和 `read-storage-comparison.log`。1,000 文档第三轮及 10,000 文档桌面测量仍待执行。

10,000 文档标题诊断使用此前隔离性能夹具的数据库及 WAL 副本。Python SQLite 3.40.1 只读执行 `extensions/management/list.go` 的标题总数、分页和生命周期统计查询。两份输入的原生文档、生命周期事实及附件表计数签名完全匹配，各 10,000 篇和 5,000 条失效记录。两种模式的总数及分页查询计划逐项相同，分别 38 步和 71 步。每种配置交替测三轮，热态各 90 个样本。双库 P50/P95/P99 为 39.983 / 57.780 / 73.801 ms，单库为 39.532 / 76.873 / 92.775 ms。第一轮 P95 接近，单库在后两轮出现较大波动。原候选桌面标题搜索 260.6 ms 的 P99 归因仍待实机复测。采样和计划见 `tmp/p5-3-20261129/title-readonly-sql.json`，离线诊断命令退出 0。

冻结 v2.1 §12.6 要求 A、B、C 各至少三轮并采集混合读写、RAG、WAL、checkpoint 和恢复指标。B 组仍依赖完整 P1 治理读模型与 P2 标签投影退役。这批数据仅覆盖当前候选双库与单库的初步读性能和离线 SQL 诊断。
