# Windows Lite 晚间补丁与验收（2026-12-11）

工作目录 `D:/LanRAG-Next`，分支 `sync/v0.9.1`。开工时 HEAD 与本地跟踪引用均为 `57eb7925de3bf676d99cf0863291269f80eec9aa`，工作区及暂存区为空。七个交付文件已读取 SHA-256，ZIP 的 15 份补丁全部与内部清单匹配。安装版仍为 `b731e0dc7`。本轮未更换正式安装、写主库或推送。

## 批次与应用结果

| 批次 | 实际结果 |
| --- | --- |
| Host 1–5 | `scoped-reconciliation-health`、`reconciliation-scale-baseline`、`dependency-snapshot-fast-path`、`rule-index-order`、`observation-touch-batch` 按序应用。第 2 份只新增规模测试和证据，第 5 份在依赖文件就位后一次通过。 |
| ZIP 14 | `review-scan-shared` 独立应用并重建 Host。 |
| ZIP 12–13 | `git -c core.whitespace=cr-at-eol am --no-3way --keep-cr` 在干净 worktree 成功。#6433 为 `701f932e1c52b3fdafba3d6a5b999234a9191216`，#6848 为 `e61fc3bf6b70ce3766cf702ea3b54aec23dfa5c3`，随后快进目标分支。首次快进因台账索引状态中止，已以保存的台账补丁恢复差异，核对内容哈希后刷新索引再快进。 |
| ZIP 01–10 | 01 手动补标，02 问答附件卡，03 换版对账，04 上传解析状态，05 卡片细节，06 下载历史，07 规模基准，08 概览刷新，09 原生分页，10 移除状态批读，均按原合集顺序应用。 |
| 跳过 | #6717、ZIP 11 定向读取护栏、单独的附件压力补丁、ZIP 15 Lite 在途退出探针。 |

16 份普通补丁均在各自顺序点执行正向预检、应用和反向预检，退出码均为 `0`。两份邮件补丁应用后反向预检退出 `0`。普通补丁留在工作区，两个邮件提交在本地分支。Core `internal/` 没有本轮源码差异。

## Host 对账与性能

第一批在 Windows 运行 `LANRAG_RECONCILE_SCALE=1 LANRAG_RECONCILE_BATCH=1 go test -mod=readonly ./ingest -run '^TestReconciliationScale/10000$' -count=1 -v`，退出 `0`。真实 Shared SQLite WAL，原生列表是每页 50 条的回环 HTTP 夹具，并发档由第二个 SQLite 连接写入模拟原生行。

| 每批观察 | 空闲整轮中位 | 并发写整轮中位 | 模拟原生写 P95 | 模拟写 BUSY |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 7.081 s | 9.334 s | 10.294 ms | 116 |
| 64 | 1.292 s | 1.352 s | 1.633 ms | 0 |
| 128 | 1.224 s | 1.327 s | 1.598 ms | 0 |

冷启动 56.345 s，请求 200 页，新增 10,000 条观察、20,000 条事件和 20,000 条 Outbox 意图。稳定轮新增事实、生命周期事件、投影意图均为 0。按库失败隔离与恢复、坏页不写观察、治理健康按库显示由测试覆盖。Outbox 投影线程未加入规模夹具，真实标签回读还需实机比较。模拟原生写 P95 为整次写请求耗时。

首次扩展全量在 Windows 沙箱因 `business`、`corrections` 的 `renameat: The handle is invalid` 退出 `1`，两项在干净 `57eb7925d` 的定向测试中同样退出 `1`。合并批次在普通 Windows 环境复跑时，两包通过，全量退出 `1`，失败集中在 Host 的 `TestHostCompletedObservationDailyCatchupAndRealPolicy` 和 `TestRuntimeStartsScopedWorkersRetriesAndClosesDatabase` 收敛超时，另伴随一个测试临时库仍被占用的清理错误。随后在同一环境串行执行 `go test -mod=readonly ./host -count=1`，基线 26.266 s、候选 25.863 s，均退出 `0`。首次模块边界运行与编译并发时超过其 60 秒超时，后续两次检查退出 `0`。首批健康面板／六语 20 项、类型检查、Host 和 Lite Web 构建均退出 `0`。

最终 `go test -mod=readonly -p 1 ./... -count=1` 在普通 Windows 环境退出 `0`，Host 包用时 25.265 s。当前安装 profile 只读核对到验收库 `WB-2026206-acceptance` 有 43 条文档记录，未发现运行中的本机推理进程。缺少具备一致配置的 10,000 文档 Windows 真实 Core 基线与候选。Core 列表 P95、正常导入耗时、真实 Core／Host 锁争用、导入中对账、实际状态与标签一致性列为待比较。

## Shared 复核扫描

Windows `go test -mod=readonly ./review ./host -count=1` 退出 `0`，Shared writer 用 13 条空复核日期和一条逾期记录验证。空日期不报原系统目录授权错误，重复扫与重复投递只产生一次通知。重建 `shared-review/extension-host.exe` 退出 `0`。已安装产品的启动日志及实际到期样本待验。

## 上游邮件补丁

- #6433 的本地日历与夏令时边界组件测试通过。最终 Lite Web 的 Edge 用 `America/New_York`、固定本地时间及模拟会话验证了 Today、Yesterday、Last 7 Days、Last 30 Days 分组，退出 `0`。
- #6848 使用 10 秒读请求头和 120 秒空闲连接预算，响应和请求体没有新增总期限。Windows 回环 HTTP 实际读到间隔 250 ms 的两个 SSE 帧，退出 `0`。实际桌面 WebView2 运行真实模型流式问答和在途退出探针均未执行。
- Windows 桌面包全量测试退出 `1`，四项失败集中在既有 `prefs_test.go` 的目录默认值、迁移与平台路径断言。使用 `desktop,sqlite_fts5,production` 构建标签独立运行 `-run 'DesktopHTTP|Download'`，5 项通过，退出 `0`。

## 附件 01–10

- 08 的组件夹具确认纯中间解析进度只刷新附件快照，Overview 在终态刷新；隐藏窗口和换文档的旧响应均有覆盖。本机实际网络抓包待验。
- 09 的 HTTP 夹具覆盖 250 条分页、超限从头用 100 条重读及跨库坏页拒绝。对同一套 10,000 条夹具，基线由候选副本只逆向移除 09、10 的扩展变更得到，依序运行两次基线及两次候选。两条链路原生列表请求均为 100 → 40，批查次数分别保持 3 和 1。
- 10 的 Windows 局部 SQLite 基准读 512 个主件，逐主件查询为 512 次、39.00–42.70 ms/op，批读为 4 次、4.90–6.80 ms/op。其作用域和版本过滤、128 条边界及结果一致性用例通过。
- 定向 Go 六包与前端 79 项均退出 `0`。最终前端全量 2,869 项通过、3 项跳过、退出 `0`，类型检查与 Lite Web 构建退出 `0`。明确提到的附件、同号歧义收起、历史来源和原件绑定由 Go／组件夹具验证。真实模型的回答、引用、工具调用和已安装桌面中的旧版本下载仍待验。

| Windows 合成串行复测 P95 | 基线 1 | 候选 1 | 基线 2 | 候选 2 |
| --- | ---: | ---: | ---: | ---: |
| 问答附件补充 | 61.02 ms | 62.05 ms | 117.78 ms | 48.26 ms |
| 附件待办 | 55.74 ms | 49.55 ms | 112.66 ms | 48.03 ms |

## 产物与回滚点

输出根目录为 `tmp/evening-candidate-20261211`。各批目录保存 `SHA256SUMS.txt`，包含该批二进制及 Web 文件的逐项摘要。

| 产物 | SHA-256 |
| --- | --- |
| `host-first/extension-host.exe` | `AA32EEA83889FBE2234012CE4C53FB3C8E1DD7FB326BF49B8AF5FC7F6CDA8139` |
| `host-first/SHA256SUMS.txt` | `8F4D723F1D15809615051E99E4CB79D457A3C8D00E66F211C3FAE891F8359009` |
| `shared-review/extension-host.exe` | `C1DFE79395955995AAD61B1F515B9B5B17819E8F1B1906339BCE4B244E82C729` |
| `combined/extension-host.exe` | `573FEB55B5F781492EC2598D5708558414552A4F111723C2F2C85E73835D8E1D` |
| `combined/SHA256SUMS.txt` | `C69563A4AF1C425DDC15369B816BBC90F1F845A7B7D4370B47EEC3942312F635` |

源码起点 `57eb7925d`，两份邮件补丁是独立提交。正式安装仍为 `b731e0dc7`，既有程序和 profile 回滚点仍在 `tmp/ui-six-preupgrade-20261210`。本轮产物为独立候选，未执行安装回滚或 profile 恢复。
