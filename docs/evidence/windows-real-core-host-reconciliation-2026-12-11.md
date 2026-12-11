# Windows 原生 Core／Host 对账验收（2026-12-11）

## Windows 桌面路径断言

基线取自 `git archive 57eb7925de3bf676d99cf0863291269f80eec9aa`，解到独立目录。候选使用 `sync/v0.9.1` 的实际工作区，HEAD 为 `e61fc3bf6b70ce3766cf702ea3b54aec23dfa5c3`。两个 checkout 串行使用同一 Windows 用户、同一 PowerShell、同一命令。运行前令 `HOME` 和 `USERPROFILE` 指向同一个隔离 `prefs-home`，`TMP`／`TEMP` 指向隔离 `prefs-tmp`，`XDG_CONFIG_HOME` 指向隔离 `prefs-config`，禁用 Go workspace，启用现有 CGO 工具链和构建 include。基线和候选均为退出码 `1`，四项签名完全一致。

| 断言 | 两边实际表现 |
| --- | --- |
| `TestUseDesktopFilesDirReplacesDockerDefault` | 对 `/Users/dev/custom-files` 期望 `false`，实际是 `true`。该路径没有 Windows 卷号。 |
| `TestConfigureDesktopFileStorageUsesHomeWeKnora` | 期望 `prefs-tmp/<测试目录>/001/.weknora/data/files`，实际落到 `prefs-home/.weknora/data/files`。测试只覆盖 `HOME`，Windows 的 `os.UserHomeDir` 取 `USERPROFILE`。 |
| `TestConfigureDesktopFileStorageMigratesFromTheBundleDir` | 找不到测试预期的 `prefs-tmp/<测试目录>/001/.weknora/data/files/1/a.txt`。其 HOME 根与上一条有同样差异。 |
| `TestProjectDirsRoundTrip` | 返回 `project directory must be absolute: "/Users/dev/My Project"`。 |

```powershell
go test -mod=readonly -buildvcs=false -tags 'desktop,sqlite_fts5,production' ./cmd/desktop -run '^(TestUseDesktopFilesDirReplacesDockerDefault|TestConfigureDesktopFileStorageUsesHomeWeKnora|TestConfigureDesktopFileStorageMigratesFromTheBundleDir|TestProjectDirsRoundTrip)$' -count=1 -v
```

完整日志保存在 `tmp/evening-live-proof-20261211/prefs-baseline.log` 与 `prefs-candidate.log`。两份相关源码在基线与候选间无差异，本轮保留断言和实现。

## 原生 Core 与 Shared Host

同一原生 Windows Lite Core 二进制来自 `57eb7925d`。两份 Host 均从该提交与前四份 Host 补丁构建，候选只额外加入第 5 份观察批写。对照的临时启动入口复用 `host.Serve` 并监听动态回环端口。三次构建退出码均为 `0`。

| Windows 二进制 | SHA-256 |
| --- | --- |
| `core.exe` | `1BF9B040806F510F0D4E8FA7E1B45C723A93E52B1134EF4627BD49E67C4F8B16` |
| `host-before.exe` | `0EE4AA41668BDBF403111DDB77BB687A2274A09A182104463A7A067F5CB62B86` |
| `host-after.exe` | `AC10555B05072BF9B23DC97AF0F706DAA877166667BF774501640641DC0B3FD4` |

小样本先实测原生文件上传、解析完成、SQLite 中的正文 chunk 和 Host 生命周期。原生 `/health` 返回 HTTP 200，Host `/readyz` 就绪。真实目录库对账后为 `observed`，文件状态为 `active`，无权限库进入 `retrying/listing`，正文摘要及原生目录记录前后一致。矩阵运行中的小样本上传至解析完成用时 144.5 ms，对账含启动和健康探针用时 333.5 ms。Host 通过关闭标准输入正常退出，退出码 `0`。测试 Core 完成后由脚本终止，Windows 进程退出码 `1`。

隔离目录含 9,999 条可再生的合成原生目录记录和 1 个通过 Core HTTP 实际上传并解析的文件。目录记录用于测试分页、共享 SQLite 和已存在观察的刷新，实际并行导入走原生上传和解析流程。解析调用本机回环上的固定向量测试端点。万文档为目录规模，只有真实上传的文件有本轮实测正文和解析索引。所有读写指向临时 profile。

```powershell
python -u tmp/evening-live-proof-20261211/live_reconcile.py
python -u tmp/evening-live-proof-20261211/live_reconcile.py --matrix
```


## 首轮并行导入中止

首轮空闲对照各完成一次。前四补丁 Host 的列表 P50／P95 为 36.57／53.02 ms，对账 20,841.9 ms。仅多第 5 补丁的 Host 分别为 36.88／53.61 ms、9,586.1 ms。两边均取到 200 页，刷新 10,000 条观察，且健康库完成、无授权库返回 HTTP 403 并单独重试。

首轮并行导入在对照 Host 运行时有 Core 文件达到终态 `failed`，错误为 `database is locked`。首轮脚本在该终态抛错，矩阵退出码 `1`。重跑按固定节奏提交相同的合成正文，逐篇记录终态。首轮结果保存在 `tmp/evening-live-proof-20261211/live-matrix.log`，以下重复对照单独计数。

## 万文档重复对照

每条结果都从同一份已预热的 profile 快照克隆。按 Windows 原生列表 50 条／页实测 200 页，P50／P95 取回环代理向真实 Core 发出请求到完整读完响应的时间。对账从健康库第一页请求计到 Host 首次报告该库已观察，包含分页、批次处理和状态探测。空闲档没有主动导入，Host 保持常规后台工作。导入档在另一个获授权的库按每秒一个的目标节奏提交 12 个真实 TXT 上传，实际在列表阶段启动并延续到分页结束后，与对账共享 SQLite。两组交换了前后版本的运行顺序。

| 重复 | 负载 | Host | 列表 P50／P95 (ms) | 对账 (s) | 导入完成／计划 | 导入用时 (s) | 因锁失败 | Core／Host 锁日志行数 |
| ---: | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 空闲 | 前四份 | 36.86／53.93 | 20.71 | — | — | — | 0／0 |
| 1 | 空闲 | 前四份 + 第 5 份 | 37.21／54.17 | 9.64 | — | — | — | 0／0 |
| 1 | 并行导入 | 前四份 | 37.12／55.95 | 21.82 | 9/12 | 11.33 | 3 | 10／0 |
| 1 | 并行导入 | 前四份 + 第 5 份 | 36.43／55.36 | 9.71 | 12/12 | 11.21 | 0 | 0／0 |
| 2 | 空闲 | 前四份 | 35.25／52.52 | 20.84 | — | — | — | 0／0 |
| 2 | 空闲 | 前四份 + 第 5 份 | 34.71／53.78 | 9.43 | — | — | — | 0／0 |
| 2 | 并行导入 | 前四份 | 35.41／54.91 | 22.06 | 12/12 | 25.53 | 0 | 10／0 |
| 2 | 并行导入 | 前四份 + 第 5 份 | 34.75／57.20 | 10.46 | 12/12 | 11.21 | 0 | 0／0 |

四组配对中，第 5 份补丁使对账缩短约 52.6%–55.5%，Core 列表 P95 保持在 52.52–57.20 ms。并行导入两轮对照共完成 21/24，候选完成 24/24。对照第二轮的 12 篇均完成，但其中一篇上传至解析完成耗时 15.33 秒，Core 仍有 10 条锁相关日志。锁日志是显式报错行数，可能含同一故障的多条记录，也不包含内部等待时间。

每轮均覆盖全部 200 页并刷新 10,000 条观察。健康库的 10,000 个原生文档 ID、标题、描述、解析与启用状态，10,000 个 active 生命周期状态、101 条标签关联及原生上传样本文本 chunk 摘要保持一致，快照摘要为 `2dbff307214c7784520a5401eded8a19282612f3a09a0807052f7f683b40954a`。无权限库每轮真实返回 HTTP 403，只进入自身的 `retrying/listing`。并行导入中每篇已完成文件都回查正文 chunk。

重跑矩阵总退出码 `0`，各 Host 子进程正常退出码 `0`。临时 Core 由脚本在验证结束后终止，进程退出码 `1`。回环代理在尝试向个别已中止的连接写响应时记录了 WinError 10053，同次矩阵仍收齐全部分页并满足完整性断言。逐轮 JSON 及原生小样本记录见 `tmp/evening-live-proof-20261211/live-matrix-v2.log`。该轮小样本上传至解析完成为 97.1 ms，对账含启动为 255.1 ms。

## MCP 真实模型三题

本轮未发现可用的本机测试推理进程。只使用回环固定向量端点辅助真实导入，未发起 Gold Set 问答。当有可用的本机测试模型后，按 [三题口径](../../extensions/eval/mcp/README.md) 分别记录工具证据、最终回答、引用和越权零漏放。模型未运行期间这些项均待验。

## 安装版待验与回滚点

上一轮综合候选目录为 `tmp/evening-candidate-20261211/combined`，其 `SHA256SUMS.txt` 摘要为 `C69563A4AF1C425DDC15369B816BBC90F1F845A7B7D4370B47EEC3942312F635`，Host 摘要为 `573FEB55B5F781492EC2598D5708558414552A4F111723C2F2C85E73835D8E1D`。实读正式安装的 `resources/REVISION` 为 `b731e0dc762af692ad7032302712fb941494155b`。同版本程序恢复包为 `tmp/ui-six-release-20261210/LanRAG-Lite-windows-amd64-setup.exe`，其 payload REVISION 一致，安装包 SHA-256 为 `523D2996BD63170F0EF21522BCB748FDD585EAD0F0BDFA36CD8DF69F9A110625`。更早的程序与 profile 回滚点 `tmp/ui-six-preupgrade-20261210` 仍在，清单 SHA-256 为 `ACA0D10364482DC9FF20A53483EF2F3C1291A42EAF2148969307EB93D0B5D222`。本轮无原位升级、profile 备份或恢复。

- Shared 启动日志确认原同因复核扫描告警消失，到期复核通知只产生一次。
- 同一正式版本的原生 WebView2 检查附件相关入口和状态，核对旧版下载返回指定旧版原件。
- 检查安装版桌面流式问答是否正常结束。已有 Edge、HTTP 回环 SSE 和夹具结果见[晚间补丁证据](windows-evening-patches-2026-12-11.md)。
