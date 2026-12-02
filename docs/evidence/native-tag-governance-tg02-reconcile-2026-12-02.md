# TG-02 标签集合对账与恢复验收

2026-12-02，`sync/v0.9.1`，工作基线 `de10a986c`。本批改动位于扩展、验收脚本和项目文档。Core 复用已通过首批验收的 Windows 二进制。

## 只读集合对账

`tag-shadow -reconcile -native <快照> [-extension <扩展快照>] -scope <JSON 文件>` 支持 Shared 和 Separate。作用域包含 `tenant_id`、`knowledge_base_id` 与 `authorized_document_ids`。调用方应提供已核准的文档 ID，每批最多 1000 份。工具同时按原生文档的租户、知识库及存活状态复核边界，仅按数量报告被排除的文档。

| 输出 | 含义 |
| --- | --- |
| `matched` | 有可核验事实，实际关联与期望集合相同 |
| `drift` | 有可核验事实和标签身份，明确列出漏挂、多挂的治理码 |
| `unknown` | 没有可核验事实，保留关联并跳过差量 |
| `blocked` | 缺少可用目录、身份有冲突，或原生关联无法归类，给出核验原因 |

生命周期复用最新事件校验，业务族区分现有成员、明确移出和无记录。关系两端使用已核准关系事实，明确撤销可确认空集。目录汇总同时列出七项生命周期码及历史绑定异常。已有映射若只有名称或 `verified_at`，其旧原生 ID 需独立追溯，无法因此自动认领。扩展分类写入还会复核当前关联实际使用的绑定，已改名成普通显示名的旧 ID 不能绕过治理检查。

在分类试点下，工作台现有治理健康接口通过只读 SQLite 视图核对目录和扩展映射。原生标签缺行、已软删、旧 ID 或冲突绑定均不能把目录标为就绪。该状态反映目录完整性，文档关联差异仍以文档级对账结果为准。

## 当前桌面库只读核对

将 Shared 库主文件及 WAL 复制到隔离目录，在副本中生成 SQLite checkpoint，再用 `tag-shadow -inventory` 和 `-reconcile` 执行。源主文件、WAL 和 checkpoint 的 SHA256 前后一致。汇总命令退出 0。

| 项目 | 结果 |
| --- | ---: |
| 文档库／文档 | 1／6 |
| Core／扩展 schema | 51／42 |
| 能匹配已核验 `active` 事件的文档 | 6 |
| 原生标签／关联／扩展映射 | 0／0／0 |
| 缺失的生命周期目录项 | 7 |
| 状态 `blocked` | 6 |
| 业务族／关系 `unknown` | 各 6 |
| 指向这些存活文档且标记 `blocked` 的生命周期投影意图 | 12 |

旧回放与风险项继续记录在首批证据中。当前快照没有原生标签 ID 可供认领，SQLite 外的历史消费者与更早备份的额外状态仍需独立核对。实际启用目录与重试阻塞队列应走已有授权入口，并在限定批次完成后再对账。

## 验证

- 扩展 `go test -mod=readonly ./taggov ./cmd/tag-shadow ./management -count=1` 退出 0。覆盖等数量不同成员、未知或撤销事实、旧 ID 更名、同一原生 ID 多码和目录反向绑定冲突。HTTP 测试模拟写入成功后返回失败，重复处理只读取和核对同一关联。
- `python -B extensions/scripts/native_tag_e2e.py --core <Core> --host <Host> --shadow <tag-shadow> --scratch <隔离目录>` 退出 0，覆盖 Shared 和 Separate 的真实两进程。用隔离事实和 Outbox 验证业务族及关系两端投影，专用写凭据失配后记录重试，再以正确配置重启并收敛。显式移出和撤销只移除对应类别，普通标签和生命周期标签保留。脚本验证旧投影因目录缺失而阻塞时，目录初始化后可通过 Core 现有治理健康重试入口恢复。软删目录项会让健康状态退出就绪，恢复后重新就绪。两次 checkpoint 对账均验证文件字节不变。
- 扩展 `gofmt -l .` 无输出，`go build -mod=readonly -p 3 ./...`、`go vet -mod=readonly -p 3 ./...` 和模块边界检查均退出 0。Python `python -B -m unittest discover -s scripts -p '*_test.py' -q` 退出 0，共 93 项，4 项平台相关跳过。
- 扩展全量 `go test -mod=readonly -p 3 ./... -count=1` 退出 1，仍有 `business.TestReviewedCorrectionPublicationReplacementAndMarkdown` 与 `corrections.TestCorrectionUpgradeBridgeManagementAndRetention` 两项 Windows `renameat` 失败，首批已在原始 HEAD 独立复现。`tag-shadow`、`taggov`、`management` 和 `host` 通过。Core 全量、前端、Linux race 和新 Windows 安装版不在本批验收结果中。
- `git diff --check`、`git status --short --untracked-files=all` 和 `git diff --name-only` 均退出 0。复核扩展依赖 335 项，Core `internal` 依赖为 0。本批保留工作区原有核心改动与其他文档。
