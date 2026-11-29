---
verified_at: 2026-11-30
status: 扩展依赖首批拆分及源码验收
---

# 扩展依赖首批验收

源基线 `63ec50422`，`sync/v0.9.1`。工作区此前的 Host 监督和入库终态 Hook 改动一并参加扩展回归。

| 范围 | 实现 |
| --- | --- |
| 关系只读 | `business.Service.QueryRelated` 继续作为调用入口。`business/related` 负责先读候选、刷新目标原生版本再复核。`store/related_documents.go` 在调用方的同一事务内读取候选和附件展示性改版证据。附件工作台依赖只读关系接口。 |
| 管理端 | `management/server.go` 从 345 行减为 227 行。生命周期和问答反馈动作各有处理文件。文档族读取交给 `store`，生命周期历史通过 `lifecycle.Store.RecentEvents` 限量获取，按提交顺序从新到旧返回。路由、授权和错误码沿用现有入口。 |
| 依赖方向 | 将发布件标记归入 `contract`，仓储使用标量身份和发布标记检查旧版发布件。原生客户端直接调用包从 15 个降到 14 个。关系查询分包使 `store` 的直接调用从 24 个增至 25 个，CI 将 25 设为上限，原生客户端使用 14 个生产代码包的显式名单。 |

关系回归覆盖同库和跨库、撤销和待核验的目标变化、附件引用证据及其版本。生命周期新测试覆盖 100 条和 101 条历史的截断边界、跨库隔离以及提交顺序与生产者时间不一致的情况。

| Windows 验证 | 结果 |
| --- | --- |
| `gofmt -l .`、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python -B scripts/check_module_boundary.py` | 退出 0。边界统计 `store 25/25`、原生客户端 14。 |
| `python -B -m unittest discover -s scripts -p 'check_module_boundary_test.py' -v` | 9 项通过，退出 0。 |
| `go test -mod=readonly ./... -count=1` | 最终复跑退出 0；此前 `business/TestReviewedCorrectionPublicationReplacementAndMarkdown` 与 `corrections/TestCorrectionUpgradeBridgeManagementAndRetention` 的 Windows `renameat: The handle is invalid` 在补齐 042 迁移测试清理后未再出现。关系读子包通过业务门面回归覆盖，自身无测试文件。 |
| `go test -mod=readonly -race ./business ./lifecycle -run 'Test(RelatedRevocationDuringSourceVerification\|RecentEventsKeepsScopeAndTruncatesByAppendSequence)' -count=1` | `CGO_ENABLED=1`，退出 0。关系核验期间撤销和有界历史读取通过竞态检测。 |
| `python -B extensions/scripts/status_doc.py --check`、`git diff --check` | 在仓库根目录执行，退出 0。 |

Go 和脚本命令在 `extensions/` 执行。源码验收使用本地夹具，Windows 安装版和前端未在本轮重新验收。
