# TG-04A 与 TG-04 第一轮 Windows 验收

## 基线与复现

本地分支 `sync/v0.9.1`、上游跟踪引用和 `git ls-remote --exit-code origin refs/heads/sync/v0.9.1` 均为 `dbeab660fb2dd86e34c3d5fc4f75d6c9d1d346d5`，远端命令退出 0。相对跟踪引用领先、落后均为 0。开始时工作树、暂存区、未跟踪文件均为空。候选由该提交及本轮工作树构建。

| 证据 | 基线发现 |
| --- | --- |
| 源码 | Host 已有原生目录初始化和分类写入，Windows supervisor 尚未配对作用域与写凭据。目录初始化与 Outbox 恢复分离。原生 Web 批量页会把公共标签集合替换到每份文档。 |
| 测试 | 旧端到端脚本在建目录后显式调用管理重试。Windows 拆库测试断言 41 条扩展账本，仓库已包含第 42 号迁移。 |
| 文档 | TG-02、TG-04 原记录是独立的历史验收。TG-04A 为本轮新增的桌面接通和验收。R-01 记录已指出固定账本数量的问题。 |

## 修改

- 桌面以原生 Core 确认的文档库与配置白名单的交集建立范围，配对一次启动内的专用凭据和已绑定机器键。Core 保留独立的标签白名单，原有附件授权范围继续使用通用配置。
- Host 先核验目录，未就绪、冲突、错配或停写时保留标签任务。恢复只处理生命周期目录缺失的精确阻塞原因和有最新已核验事实的文档。分类写路由继续核验原生权限与 ID。
- 批量编辑读取逐文档的已核验标签集合再合并用户增删。保护范围内的多文档更新映射要求新版编辑协议。原生显式全设或单文档入口沿用现有合同。
- Shared 拆回兼容试验从源账本推导期望，并逐项比对版本和校验和，保留数据、FTS、向量及一致性断言。

## Windows 候选验证

候选位于 `tmp/tg04a-20261203/candidate-final`。Core 使用 Lite、SQLite FTS5 和 production 构建参数，Web 用 Lite 配置。候选复用先前构建的 Jieba 字典及 llama.cpp 运行时，使用本轮编译的产品程序、Host 和 Web。二进制与 Web 摘要如下。

| 文件 | SHA-256 |
| --- | --- |
| LanRAG Lite.exe | `754a42bb556b732abdd032437a9a58d950c90a6592a4740e8a21f1a6a2616b1d` |
| LanRAG Desktop.exe | `534936db0756d850ae38abea079783c0a484d72e0932928cce11d0d2c6bfaafe` |
| extension-host.exe | `d48dbd889f4efde1784bf84bc1547b0f272c2672ca3723242be1e418c071316e` |
| model-supervisor.exe | `c131735e121b33f20e9e73b36b0473bcd579e6d64ed53247cf5c9bc0d1056847` |
| resources/web/index.html | `ff93c765b4a40d7e3dbfecef2d51e520e029e392a3c0b7bfbc701474524acb74` |

| 命令 | 退出 | 实测范围 |
| --- | --- | --- |
| `python -B extensions/scripts/native_tag_windows_e2e.py --candidate tmp/tg04a-20261203/candidate-final --fixture-core tmp/tg04a-20261203/core-fixture.exe --scratch tmp/tg04a-20261203/desktop-e2e --legacy-core "tmp/r01-20261130/candidate/LanRAG Lite/LanRAG Desktop.exe"` | 0 | Windows Lite 主程序与子 Host 使用隔离 Shared profile。验证 Web 根资源哈希、授权库七项、旧件补标、真实新件入库与列表回读、状态切换、停写、重启 ID、FAQ 和未选库不打标。备份在另一空白 Shared profile 恢复，扩展账本、标签关联与分块计数一致。使用本地确定性嵌入夹具。旧 Core 二进制 `b6a81da6e27136b97460aff9e986cea848d4d4d1` 搭配候选 Host 和 Web 时，任务保持 pending 且重试计数为 0，原有人工和治理标签保留。 |
| `python -B extensions/scripts/native_tag_e2e.py --core tmp/tg04a-20261203/core-fixture.exe --host tmp/tg04a-20261203/candidate-final/extension-host.exe --shadow tmp/tg04a-20261203/tag-shadow.exe --legacy-host tmp/tg04-20261202/bin/extension-host.exe --scratch tmp/tg04a-20261203/process-e2e` | 0 | Windows 真实 Core／Host。启动使用候选的 Jieba 字典。核对分类写入和撤销、目录冲突停写、未知事实、无关阻塞、旧批量写 HTTP 409、凭据错配、旧 Host 实际全量写 HTTP 409、人工和治理关联保留。关闭新 Host 后重新启动并完成到期投影。 |
| `go test -mod=readonly -tags 'desktop,sqlite_fts5,production' ./cmd/desktop -run '^TestDesktopSharedWAL$' -v -count=1` | 0 | 环境提供独立 `store.test.exe` 和 Host 程序。SQLite 3.53.4，Core 和 Host 并发各 40 次写入，PASSIVE busy 0。崩溃恢复、Separate 兼容迁移和拆回保留 41 条 Core 数据、40 条 Host 数据、完整账本及 FTS5／vec0。 |
| `go test -mod=readonly ./cmd/desktop/agentrag ./internal/types ./internal/handler -run 'Test(BootstrapUsesOnlyLocal|ProtectNativeTags|ApplyKnowledgeTagBatch|ValidateKnowledgeTagBatchEditor|.*GovernedTag|.*NativeTag)' -count=1` | 0 | 桌面作用域、已授权 Core 薄改动、旧单件和显式全设入口。 |
| `go test -mod=readonly ./host ./taggov ./outbox -count=1` | 0 | 扩展定向检查。 |
| `go env GOMOD GOWORK`、`gofmt -l .`、`go list -deps -f '{{.ImportPath}}' ./...`、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python -B scripts/check_module_boundary.py` | 0 | 扩展 module 独立，workspace 关闭，无 WeKnora internal 依赖。 |
| `go test -mod=readonly ./... -count=1` | 1 | `extensions/business` 和 `extensions/corrections` 各一项在 Windows `renameat` 返回无效句柄。改用工作区临时路径定向复跑仍退出 1。标签治理相关包通过，未扩改反馈修订。 |
| `python -B -m unittest discover -s extensions/scripts -p '*_test.py'` | 0 | 改用工作区临时目录后运行 94 项，4 项跳过。 |
| `npm.cmd test -- --test-reporter=dot`、`npm.cmd run type-check`、`npm.cmd run check-i18n`、`npm.cmd run build` | 0 | 全量前端测试在沙箱外复跑通过，标签定向 9 项通过。沙箱内 Git Bash 的命名对象被拒绝。 |

## 收尾复核

TG-04A 功能验收通过。隔离环境已验证旧文档补标后保留人工标签，以及版本错配时任务继续排队且重试计数为 0。发布验收仍待 NSIS 实机验证。

用 `git archive --format=zip` 从 `dbeab660fb2dd86e34c3d5fc4f75d6c9d1d346d5` 提取干净源码，并核对 ZIP 注释中的提交 ID。当前工作区与基线分别在各自的 `extensions` 目录串行执行同一命令，均使用 Go 1.27.0、Windows amd64、`CGO_ENABLED=1`、`GOWORK=off` 和相同的 `TEMP`、`TMP`。全程保留当前工作区的源码和暂存状态。

```powershell
go test -mod=readonly -p=1 -parallel=1 -count=1 -v -run '^Test(ReviewedCorrectionPublicationReplacementAndMarkdown|CorrectionUpgradeBridgeManagementAndRetention)$' ./business ./corrections
```

| 用例 | 当前工作区 | 干净 `dbeab660` |
| --- | --- | --- |
| `TestReviewedCorrectionPublicationReplacementAndMarkdown` | `business/corrections_test.go:182`，`renameat` 报 `The handle is invalid.` | 同行、同一错误 |
| `TestCorrectionUpgradeBridgeManagementAndRetention` | `corrections/integration_test.go:177`，`renameat` 报 `The handle is invalid.` | 同行、同一错误 |
| 命令退出码 | 1 | 1 |

两项失败均可在基线上复现，记为既有 Windows 文件句柄问题，反馈修订源码保持原样。原始输出位于 `tmp/tg04a-20261203/closeout/` 下的 `current-feedback-tests.log` 和 `baseline-feedback-tests.log`。

重新核对 `candidate-final` 的五项 SHA-256，均与上表一致。该候选目前为便携目录，尚无本轮 NSIS 安装包。Windows 本机未找到 `makensis.exe`，缓存为 Debian 包。Hyper-V 的 `Get-VM` 查询被账户权限拒绝，Windows Sandbox 功能查询要求提升权限，系统目录也未找到 `WindowsSandbox.exe`。本轮未找到可用的独立验收环境。

| 本轮候选 NSIS 项目 | 状态 |
| --- | --- |
| 干净 Windows 首装及启动 | 待验 |
| 覆盖升级 | 待验 |
| 卸载 | 待验 |
| 卸载后保留 Shared profile | 待验 |

旧安装包的结果保留在历史记录中。TG-05 继续待确认，真实库的 6 份已核验文档保留为后续单批补标候选，等待本轮发布验收结束后另行授权。

## 待验范围

- 干净 Windows NSIS 首装、启动、卸载及 profile 保留，和本次改动相关的覆盖升级待验。Hyper-V 已安装，当前账户查询 VM 被拒绝。沿用上轮安装证据作为历史记录。
- 旧 Core 和旧 Host 二进制已实跑。旧 Web 以实际 HTTP 请求格式对候选 Core 实跑，新 Web 对旧 Core 未核验回包使用前端夹具。未遍历其他历史安装包组合。Windows 全量扩展 Go 测试仍有上述两项失败，Linux race 未执行。
- 第一轮停在 TG-04A、TG-04 和对应 R-01。未进入 TG-05。

## 真实库只读差异

对日用 Shared 的主库及 WAL 仅执行文件读取。复制前后源文件及副本 SHA-256 分别一致。SQLite 以只读模式打开副本。结果为一个文档库、扩展账本 42 条。七项规范目录均缺，未发现冲突和存活人工标签。12 条缺目录阻塞任务涉及 6 份文档，12 条均关联当前已核验状态，未发现其他来源的生命周期死信。本轮尚待该库初始化及补标的单批授权。
