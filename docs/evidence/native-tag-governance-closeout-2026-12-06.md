# 原生标签治理专项收尾索引（2026-12-06）

## 判定口径

按功能、发布、实机三条线分开记录，不互相替代：功能指源码与夹具/隔离验证；发布指安装包与干净 Windows 验收；实机指日用机与真实库。TG-07 按用户指令冻结，不计入本轮欠账。

## 收口状态

| 任务 | 功能 | 发布 | 实机 | 证据 |
| --- | --- | --- | --- | --- |
| TG-00 盘点 | 已记录 | 安装版同批验收未做 | 主库只读核对完成 | [TG-00 至 TG-02](native-tag-governance-tg00-tg02-2026-12-02.md) |
| TG-01 配置与批量错配 | 通过 | 干净 Windows NSIS 待验 | 主库 13 篇已初始化目录并补标 10/10 附件 | [第一轮 Windows 验收](native-tag-governance-round1-2026-12-03.md) |
| TG-02 对账与恢复 | 通过 | 并入 TG-04 | 主库 outbox 42 条全 done、lifecycle 13 条全 active、无阻塞 | [TG-02 对账与恢复](native-tag-governance-tg02-reconcile-2026-12-02.md) |
| TG-03 只读入口 | 通过 | 已安装 `b778fb4a` 核验 | 主库真实数据对账完成 | [TG-03 验收](native-tag-governance-tg03-2026-12-02.md) |
| TG-04 安装/升级/卸载 | 隔离候选通过 | 同机隔离安装、覆盖升级、卸载与 profile 保留通过；干净 Windows 待验 | — | [TG-04 安装与核验](native-tag-governance-tg04-2026-12-02.md) · [同机隔离安装](windows-nsis-install-2026-12-03.md) |
| TG-04A 功能验收 | 功能通过；发布门槛此前已由用户授权放行 | 干净 Windows 实测未执行 | 主库真实库补标完成 | [第一轮 Windows 验收](native-tag-governance-round1-2026-12-03.md) |
| TG-05 工作台范围 | 工作台范围通过 | 安装版待验 | 真实库待验；原生列表保留旧 OR，RAG／Agent 扩展暂缓 | [首轮证据](tg05-workbench-tag-filters-2026-12-04.md) · [回归及复测](tg05-workbench-regression-2026-12-04.md) |
| TG-06 跨库读隔离 | 跨库读隔离与继承附件通过 | 安装版待验 | 真实库待验；业务族完整写入与投影、附件预览、多库性能待验 | [授权隔离证据](tg06-cross-library-authorization-2026-12-04.md) |
| TG-07 收尾实施 | 冻结（用户指令 m00558） | — | — | — |

## 2026-12-06 增量（全库纳管与接管窗口）

- 提交：`ed823b2dc`（附件标签基础）、`72070cce1`（运行期重绑与失败即停），已推送 `sync/v0.9.1`。
- 部署：`LanRAG Desktop.exe` 456,754,046 B，sha256 `E80B178229640BB5A88B559F7DA77DE9818E9D4E4E222CCD27ED424E846F25A9`，经 `LanRAG Lite.exe` 启动器运行；回滚点见 TASK_BACKLOG 全库纳管段。
- 21:22 只读探针：存活库 1 个（`bf97d19f-1043-40c4-a74f-7b004e8c8f1b`）、文档 13 篇、治理标签 8 个（7 个 `gov:state:*` + `gov:family:attachment`）、`ext_kb_tag_mapping` 8 条、`ext_lifecycle_current` 13 条全 active、`ext_projection_outbox` 42 条全 done、附件 10/10 带 `gov:family:attachment`。
- 观察项：`ext_attachment_tag_tasks` 有 2 条 pending，属于已软删测试库（`83d705ed-…`、`f618e6e9-…`）的删库竞态残留，主库无待办。

## 发布前待验

1. 干净 Windows 首装（含 WebView2、Core/Host 就绪）。
2. 跨发布版本升级：`b778fb4a` → 当前版本；以及卸载后保留 profile。
3. 第二账号撤权实机：单用户 Lite 不适用，多人部署时补验。
4. TG-05 工作台范围的安装版与授权真实库场景。
5. TG-06 业务族完整写入与投影、附件预览、多库性能的安装版与授权真实库场景。

## Lite 独立检查：删库或缩小纳管白名单后的密钥回收

期望：删库或缩小 `AGENTRAG_NATIVE_TAG_KB_IDS` 后旧 Host 停止、旧密钥失效；撤销失败要保留待撤销状态并重试。该检查不需要第二账号。

现状（只读核对 `72070cce1`）：

- 旧 Host 停止：`supervise` 在范围变化分支先 `stopChild()` 并等待退出（`cmd/desktop/agentrag/host.go:392-394`），空范围走 `retire`（`:524-531`）。夹具 `TestScopeShrinkRevokesOldKey`（`cmd/desktop/agentrag/scope_test.go:350`）、`TestEmptyScopeStopsChildAndRevokesKey`（`:366`）、`TestDeauthorizedLibraryLeavesGovernedScope` 覆盖。
- 撤销成功：`client.revoke(ctx, previous)` 成功后再启动新子进程（`host.go:399-401`），夹具断言 `revoke:1`。
- 撤销失败：只报 `agentrag_previous_key_revoke_failed` 并继续（`host.go:301-303`、`:399-401`、`:524-531`），随后状态已被新密钥替换或清空并 `saveState`，旧密钥 ID 不再保存；没有待撤销记录、没有重试，测试夹具也只有 `failKeyCreation`，没有撤销失败注入点。
- 重启后仍保留待撤销状态：无证据，因为该状态未实现。

结论：该检查当前只满足「旧 Host 停止」和「撤销成功」两段；「撤销失败保留待撤销状态并重试」未实现，单列待办 `PENDING-KEY-REVOKE-RETRY`。本轮不改代码，不以 `/readyz` 或单库实测代替。

## 两项 renameat 用例

- 2026-12-03 历史记录：`TestReviewedCorrectionPublicationReplacementAndMarkdown`（`extensions/business/corrections_test.go:182`）与 `TestCorrectionUpgradeBridgeManagementAndRetention`（`extensions/corrections/integration_test.go:177`）在当前工作区和干净 `dbeab660` 上均以 `renameat` 报 `The handle is invalid.` 失败，退出码 1。
- 2026-12-06 定向复跑：`go test -mod=readonly -p=1 -parallel=1 -count=1 -run '^Test(ReviewedCorrectionPublicationReplacementAndMarkdown|CorrectionUpgradeBridgeManagementAndRetention)$' ./business ./corrections`，退出码 0（`business` 0.285s、`corrections` 0.196s）。历史失败记录保留。

## 范围说明

- 本轮只改 `TASK_BACKLOG.md` 与本文件，未改代码、未部署、未推送。
- 卸载清理批次的 6 个文件（`STATUS.md`、`deploy/windows-lite.nsi`、`deploy/windows-lite-purge-user-data.ps1`、`docs/evidence/windows-uninstall-data-purge-2026-12-06.md`、`docs/evidence/windows-nsis-install-2026-12-03.md`、`docs/operations/Windows-Lite-Desktop.md`）保持原样，不并入本专项。
