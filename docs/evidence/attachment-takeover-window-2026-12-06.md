# 附件标签与全库纳管：接管窗口受控时序验证（2026-12-06）

本文件记录 2026-12-06 收尾批次的两项验证：受控时序下的接管补标（不重传、不点重试）、以及运行期重绑的真实停机时长测量。验证对象是日用 Windows Lite 安装（`C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite`）与本地 profile（`C:\Users\ybochuan\AppData\Local\LanRAG Lite`），源码基线 `a2f731d2f`（`batch6-153-ga2f731d2f`）。

## 1. 结论

- 受控时序通过：测试库在 Host 未纳管时完成解析并建立附件归属（父件 + 1 个图片附件），开放纳管后 **3.2 秒** 补齐 7 个 `gov:state:*` 与 `gov:family:attachment`，文档 ID 未变化（未重传、未重新解析），未点手动重试。
- 幂等通过：再次重启后标签关系数 4 → 4、重复关系 0、`gov:family:attachment` 仍 1 条，人工标签 `manual-keep-*` 保留。
- 待办闭环：纳管前导入失败留下的 `ext_attachment_tag_tasks` 行在补标成功后自动置 `applied`（本次修掉「补标成功但任务仍 pending」的旧行为）。
- 重绑测量：`agentrag_scope_changed` 的 `host_down_ms` 只量「旧 Host 子进程取消 → 退出」（9–18 ms），**不是**用户可感知停机；旧 Host 停止到新 Host worker 就绪实测约 0.4–1.1 秒（秒级日志），到 `agentrag_mcp_ready` 约 0.45–1.15 秒。
- 撤权：现有权限检查不按角色重判（见 §5），已改为失败即停：撤权或范围收缩且签新密钥失败时，先停旧 Host、撤销旧密钥，再退避重试重绑；两个夹具用例覆盖「库仍存在但被撤权」与「撤权后签密钥失败」，均通过；单 owner 实机仍无法自降权，未做实机撤权。

## 2. 受控时序方法

利用开关只影响治理范围、不影响解析范围这一事实构造时序：

- `AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS=0` 时，`parserScope` 仍取本租户全部库（`snap.IDs`），解析与附件抽取可用；治理范围只含白名单主库。
- 此时新建 document 库并上传 `annex-04.docx`：解析完成、父件与图片附件建立 `metadata.is_attachment` 与父关系，但该库没有治理目录（`ext_kb_tag_mapping` 0 条、库标签 0 个），投影留在 outbox `pending`，附件标签写失败进入 `ext_attachment_tag_tasks(pending)`。
- 给父件加一个人工标签，再把开关改回 `1` 并重启：新 Host 启动时建立治理目录、跑对账与附件补标，观察标签、生命周期、outbox、待办、关系数。
- 再重启一次验证幂等，最后删除测试库并恢复开关。

脚本：`tmp/takeover-timing.py`（本机临时文件，不入库）。

## 3. 结果

| 阶段 | 观测 |
|---|---|
| 纳管前（开关 0） | 解析 completed 用时 12.1 s；库治理标签 `[]`；`ext_kb_tag_mapping` 0；`ext_lifecycle_current` 1（对账观察）；outbox `pending` 2；`ext_attachment_tag_tasks` `pending` 1；父件与附件 `tags` 均为空 |
| 纳管后（开关 1） | `elapsed_since_ready` 3.2 s 时：治理标签 8 个；`ext_lifecycle_current` 2；附件带标签 1/1；父件标签 `gov:state:active` + `manual-keep-*`；附件标签 `gov:family:attachment` + `gov:state:active`；outbox `done` 4；待办 `applied` 1；`ext_kb_tag_mapping` 8；标签关系 4；重复关系 0；文档 ID 与纳管前一致 |
| 幂等（再重启） | 关系 4（前 4）、重复 0、生命周期 2、mapping 8、人工标签保留、8 个治理标签齐全 |

说明：纳管前 `ext_lifecycle_current` 已有 1 行，是因为该库在 `AGENTRAG_KB_IDS` 内、ingest 对账会写生命周期观察；真正缺失的是治理目录与治理标签投影，不是生命周期事实本身。

## 4. 重绑时长测量

在运行中的应用上新建再删除一个 document 库，读取 `core.log` 的 `agentrag_scope_changed` 与 `extension-host.log` 的 `host_stopped` / `host_workers_started`：

| 触发 | `elapsed_ms` | `host_down_ms` | 旧 Host 停止 | 新 Host worker 就绪 | `agentrag_mcp_ready` |
|---|---|---|---|---|---|
| 新建库 | 2011 | 9 | 20:49:48 | 20:49:49 | 20:49:49.144 |
| 库变更 | 2018 | 13 | 20:50:12 | 20:50:13 | 20:50:13.075 |

- `elapsed_ms`：从 watch 首次发现范围差异到重绑完成（含签新密钥、停旧子进程、撤销旧密钥）。
- `host_down_ms`：只从 `down := time.Now()`（停旧子进程之前）量到旧子进程退出，**不含**新 Host 启动与就绪，不能当作可感知停机。
- 可感知中断按「旧 Host 停止 → 新 Host worker 就绪」估算约 0.4–1.1 s；日志为秒级，无法更精确。

## 5. 撤权与写入边界

先核对现有权限检查能否拒绝撤权后的旧 Host 写入：

- `internal/middleware/api_key_gate.go:14-37` 的设计注释写明 API Key 授权是独立权威，只按路由策略与 capabilities 判定，并写明「A capability never widens which knowledge bases a key may touch; KB scoping is enforced downstream by KBAccess guards and handler scope checks.」。
- `internal/router/rbac.go:568-580` 的 `KBAccessWrite` 走 `middleware.RequireKBAccess`，KB 范围取自密钥签发时的静态 `knowledge_base_ids`，不按密钥所属账号当前角色重判。
- 结论：撤权后旧密钥仍能通过 KB 守卫，**现有检查不能证明「撤权后不能写」**。因此改为失败即停（fail-closed）。

实现（`cmd/desktop/agentrag/host.go`）：`narrowed()` 判断一次已确认变化是否让治理范围或解析范围丢失库；丢失且签新密钥失败时，先停子进程、`retire` 撤销旧密钥，报 `agentrag_scope_suspended`，再退避重试重绑（`resumeNarrowed`，每次重试前取新快照，租户库清空则转 `agentrag_scope_empty`），成功才报 `agentrag_scope_resumed` 并重启子进程。纯扩容失败仍保留旧子进程与旧密钥。

夹具（`cmd/desktop/agentrag/scope_test.go`，共 18 例）：

- `TestDeauthorizedLibraryLeavesGovernedScope`：库仍存在但创建者转给他人 → 触发一次重绑，`spec.ids` 仍含该库（密钥范围不变），`tagScope` 与 `parserIDs` 移除该库，子进程环境 `AGENTRAG_NATIVE_TAG_KB_IDS` 与 `AGENTRAG_PARSER_*` 不再包含它。
- `TestDeauthorizationRebindFailureSuspendsOldHost`：撤权同时让签密钥失败 → `stop:1`、`revoke:1`（旧密钥在重试前已撤销）、`agentrag_scope_suspended`；放开后 `create:2`、`agentrag_scope_resumed`、`start:2`，子进程只拿到仍在授权内的库，`AGENTRAG_PARSER_SCOPES` 仍在。
- `TestRebindFailureKeepsChildAndOldKey`（既有）：纯扩容失败仍保留旧子进程与旧密钥。

## 6. 解析范围与治理范围的区别

| 维度 | 解析范围 | 治理范围 |
|---|---|---|
| 环境变量 | `AGENTRAG_PARSER_SCOPES`（空则不下发任何 `AGENTRAG_PARSER_*`） | `AGENTRAG_NATIVE_TAG_KB_IDS` |
| 来源 | 开关关闭：`snap.IDs`（本租户库列表）；开关打开：`snap.Authorized`（可治理子集，空则不下发） | `snap.Documents ∩ 白名单`，开关打开再并入 `snap.Authorized` |
| 语义 | 解析代理接受该库解析请求的身份白名单 | 允许写 `gov:*` 治理标签与补「附件」标签的库 |
| 与基线关系 | 关闭时与 `145a93dab` 一致：基线 `child(... ids ...)` 用本租户全部库 id 构造 `AGENTRAG_PARSER_SCOPES` | 关闭时与基线一致（白名单 ∩ document 库） |

- 「能列出来」不等于「能写」：`snap.IDs` 只是 `GET /api/v1/knowledge-bases` 的本工作区自有库列表，`snap.Authorized` 才按创建者或租户 owner/admin 过滤（`core.go` 的 `mayGovern`）。
- 关闭治理开关不会扩大解析权限：基线本来就把全部本租户库 id 交给解析代理；打开开关反而把解析范围收窄到可治理子集。

## 7. 门禁

| 范围 | 命令 | 结果 |
|---|---|---|
| 桌面端 | `gofmt -l cmd/desktop/agentrag`；`go build -mod=readonly ./cmd/desktop/agentrag`；`go vet -mod=readonly ./cmd/desktop/agentrag`；`go test -mod=readonly ./cmd/desktop/agentrag/... -count=1` | 无输出 / 0 / 0 / 0（18 例） |
| 扩展 | `gofmt -l .`；`go build -mod=readonly ./...`；`go vet -mod=readonly ./...`；`go test -mod=readonly ./... -count=1`；`python scripts/check_module_boundary.py`（均在 `extensions/`） | 无输出 / 0 / 0 / 0（全部 ok，含 `taggov` 6.263s、`store` 41.604s、`host` 26.556s、`parser` 15.140s、`management` 6.729s）/ 0（`module boundary passed: 335 imports`） |

## 8. 观察项与未验证项

- 观察项：清理测试库期间出现过一次 `reconciliation_failed code=upstream_http_error consecutive=1`（删除竞态），重绑后未再出现；持续出现再单独定位。
- 待办：本地模型停机时上传的文档解析失败后不会自动恢复（`embedding: send request ... 8081`），模型恢复后仍为 `failed`，需重新上传；本轮不改 Core、不做自动重传。
- 未验证：单 owner 账号无法自我降权，「撤权但库仍存在」的实机用例仍未做，只有夹具覆盖；`go test -race` 与真实 2 s 节奏压测未跑；干净 Windows/VM 首装与覆盖升级未验收。

## 9. 回滚点

- 程序：`extension-host.exe.bak-20261206-204817`（28,612,608 B，上一版）、`LanRAG Desktop.exe.bak-20261206-195201`（456,686,959 B，基线 `145a93dab` 的已装版本）、`resources\web.bak-20261206-183510`。
- 配置：`.env.lite.bak-20261206-163533`（407 B）；当前含 `AGENTRAG_NATIVE_TAG_GOVERNANCE=1`、`AGENTRAG_NATIVE_TAG_KB_IDS=bf97d19f-1043-40c4-a74f-7b004e8c8f1b`、`AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS=1`。
- 数据：`C:\Users\ybochuan\AppData\Local\LanRAG Lite.bak-20261206-204817`（434 文件，93,099,028 B）。
