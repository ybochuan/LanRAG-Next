# 桌面端旧密钥撤销失败：持久化与重启重试（2026-12-06）

范围：`cmd/desktop/agentrag` 的 Host 密钥生命周期。不改 `internal/`，不动日用 profile，不部署、不推送；TG-07 保持冻结。

## 1. 结论

1. 旧密钥撤销失败不再只打一行 `agentrag_previous_key_revoke_failed` 就丢弃状态：`{tenant_id, api_key_id}` 写入现有 `agentrag-desktop.json`，只存 ID，不存密钥明文。
2. 失败后按轮询间隔指数退避重试（上限 30 s），在子进程存活期间与桌面端重启后都会继续；只有 Core 返回 2xx 或 404（密钥已不存在）才清除记录。
3. 范围收缩（删库、撤权、删到空范围）时旧 Host 不会因撤销失败被重新拉起；纯扩容失败仍保留旧子进程与旧密钥（既有 `TestRebindFailureKeepsChildAndOldKey`）。
4. 单用户夹具覆盖删库、缩小白名单、空范围与“撤销失败后重启恢复”四种路径；全部 24 个桌面端用例通过。

## 2. 改动

| 文件 | 改动 |
| --- | --- |
| `cmd/desktop/agentrag/state.go` | `state` 新增 `PendingRevokes []pendingRevoke`（JSON `pending_revoke_keys,omitempty`）；新增 `pendingRevoke{Tenant, KeyID}`，字段为 `tenant_id`、`api_key_id`，不保存密钥。 |
| `cmd/desktop/agentrag/core.go` | 删除只接受整份 `state` 的 `revoke`；新增 `revokeKey(ctx, tenant, id)`：DELETE `/tenants/{tenant}/api-keys/{id}`，404 返回 `errKeyNotFound`，tenant 或 id 为 0 直接成功。 |
| `cmd/desktop/agentrag/host.go` | 五处撤销调用点统一走 `revokeState`；新增 `rememberRevoke`/`forgetRevoke`/`retryRevokes`/`revokeRetryDelay`；`awaitChange` 增加轮询 tick 分支，`run` 在每轮快照后先重试待撤销；`retire` 清空当前密钥但保留 `PendingRevokes`。 |
| `cmd/desktop/agentrag/scope_test.go` | 夹具新增撤销失败/404 注入与撤销尝试记录；新增 `startScopeHost`（同一 profile 目录重启）与 6 个用例。 |

清除条件只有两种：DELETE 返回 2xx，或返回 404（密钥确实不存在）。网络错误、5xx、401/403 等一律保留记录并继续退避，避免把“没撤掉”误记为“已撤掉”。

## 3. 定向测试

命令（仓库根目录）：`go test -mod=readonly ./cmd/desktop/agentrag/... -count=1` → `ok ... 1.978s`，24 个 `--- PASS`、0 个 `--- FAIL`。

| 用例 | 覆盖 |
| --- | --- |
| `TestDeleteLibrarySuspendsOldHostWhenRebindFails` | 删库且签新密钥失败：停旧子进程、撤销旧密钥、报 `agentrag_scope_suspended`；放开后 `create:2`/`agentrag_scope_resumed`/`start:2`，治理范围只剩存活库。 |
| `TestWhitelistShrinkOnRestartGovernsOnlyRemaining` | 白名单是启动配置：同一 profile 重启且白名单由两项减为一项，复用原密钥（created 1/revoked 0），治理范围只剩 `kb-a`，关闭开关时解析范围仍是本租户全部库。 |
| `TestEmptyScopePersistsFailedRevocationAndRecoversAfterRestart` | 删到空范围且撤销 500：`pending_revoke_keys` 保留 `{7,1}`，当前密钥已清空；重启并恢复后待撤销清空，未启动子进程。 |
| `TestRevokeRetriesWhileChildKeepsRunning` | 收缩成功但撤销 500：待撤销落盘，子进程继续用新密钥运行；恢复后不重启子进程即清除记录（starts 2/stops 1/created 2/revoked 1）。 |
| `TestShrinkPersistsFailedRevocationAndRecoversAfterRestart` | 收缩后待撤销 `{7,1}` 与替换密钥 `key-2` 同时持久化；重启后先撤销旧密钥，再复用 `key-2` 启动（start:3）。 |
| `TestRevokeMissingKeyCountsAsRevoked` | 404 视为已撤销：不写待撤销、不报失败、当前密钥正常清空。 |

纯扩容可用性沿用 `TestRebindFailureKeepsChildAndOldKey`：签新密钥失败时 starts 1/stops 0/revoked 0，放开后 `create:2`/`stop:1`/`revoke:1`/`start:2`。

## 4. 门禁与构建

- `gofmt -l cmd/desktop/agentrag`：无输出，退出 0。
- `go build -mod=readonly ./cmd/desktop/agentrag`：退出 0。
- `go vet -mod=readonly ./cmd/desktop/agentrag/...`：退出 0。
- `go test -mod=readonly ./cmd/desktop/agentrag/... -count=1`：退出 0（24/24）。
- 桌面构建（`tmp/build-desktop.ps1`，未部署）：`BUILD_OK bytes=456794992 sha256=3F5A4FD3F8245A2976968B8FEBF1A4AE241712E4921435A5AF8495E22B0ABF50 seconds=51`；`REVISION=72070cce1`，`DIRTY_ENTRIES=12`（构建包含未提交改动，二进制内嵌 CommitID 仍为 HEAD）。
- `git diff -- internal/`：空。

## 5. 未验证项

- 未部署到日用 Windows Lite，也未重启桌面端；实机仍运行 2026-12-06 21:09 的失败即停版本（`E80B1782…`），本轮候选未替换。
- 未运行 `go test -race`（该包在 Windows 上缺 CGO 工具链时不可用），未做真实 Core 的 404/5xx 注入；404 语义由夹具模拟。
- 未验证真实桌面重启时的 2 s 轮询节奏；夹具使用 10 ms 轮询。

## 6. 回滚点

- 本轮只改源码，无部署产物；回滚即丢弃 `cmd/desktop/agentrag/{state,core,host,scope_test}.go` 的未提交改动。
- 若日后部署本候选，日用机现有回滚点为 `LanRAG Desktop.exe.bak-20261206-210905`（456,739,382 B）与 `C:\Users\ybochuan\AppData\Local\LanRAG Lite.bak-20261206-204817`。