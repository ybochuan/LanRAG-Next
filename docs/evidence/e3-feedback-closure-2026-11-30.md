# E-03 反馈闭环隔离验收（2026-11-30）

## 状态

E-03 的功能链已在隔离 Core/Host 上跑通：Quick QA 反馈绑定精确原生 chunk、重试只生成一条待审核记录、审核后冷静期结束可激活；文档反馈、跨租户/撤销分享 ACL、多轮 Agent 纠错引用、manual 与 binary 两种正式修订发布均通过。business 修订发布链在 2026-12-01 按 ADR-Document-Family 的显式族成员语义修正 fixture 后整链通过，含 M5-FAMILY-TAG 与 M5-FACTS。

本轮不使用生产数据、不启动真实模型服务；所有 scratch 目录、日志和二进制位于 `tmp/`，不进入版本库。

## 环境

- 源码基线：`05d50e66c3014605a1cca113c110038be6d5cfc3`（`batch6-132-g05d50e66c`）。
- WSL Ubuntu 26.04，Go 1.26.0，隔离端口 8090。
- 隔离 Core 二进制：`/mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3`。
- 构建命令：

```bash
CGO_ENABLED=1 /usr/local/go/bin/go build -mod=readonly -tags=lite,sqlite_fts5 \
  -o /mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3 ./cmd/server
```

构建退出 0。E2E 脚本使用真实打补丁 Core + 真实 worker Host、隔离 SQLite 和本地模型夹具，原始用户文档未被修改。

## 运行命令

manual 正式修订发布：

```bash
AGENTRAG_QA_FEEDBACK_E2E=1 \
AGENTRAG_ANCHORED_FEEDBACK_E2E=1 \
AGENTRAG_CORRECTION_PUBLICATION_E2E=manual \
AGENTRAG_CORRECTION_ACL_E2E=1 \
AGENTRAG_BUSINESS_E2E=1 \
CORE_BINARY=/mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3 \
AGENTRAG_GOVERNANCE_REPORT=/mnt/d/LanRAG-Next/tmp/e3-governance-full.log \
AGENTRAG_E2E_TMPDIR=/mnt/d/LanRAG-Next/tmp/e3-full-scratch \
python3 extensions/scripts/governance_e2e.py
```

binary 正式修订发布：同上，将 `AGENTRAG_CORRECTION_PUBLICATION_E2E` 改为 `binary`，报告为 `tmp/e3-correction-binary.log`，scratch 为 `tmp/e3-correction-binary-scratch`。

business E2E：

```bash
AGENTRAG_BUSINESS_E2E=1 \
CORE_BINARY=/mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3 \
AGENTRAG_GOVERNANCE_REPORT=/mnt/d/LanRAG-Next/tmp/e3-business-e2e.log \
AGENTRAG_E2E_TMPDIR=/mnt/d/LanRAG-Next/tmp/e3-business-scratch \
python3 extensions/scripts/governance_e2e.py
```

2026-12-01 修复后复跑同一命令，报告改为 `tmp/e3-business-e2e-6.log`、scratch 改为 `tmp/e3-business-scratch-6`。

## 结果

| 运行 | 结果 | 关键输出 |
| --- | --- | --- |
| manual 功能链 | 退出 0 | `[RAG-ACTIVE]`、`[PROVENANCE-RAG]`、`[M5-QA-FEEDBACK]`、`[DOCUMENT-FEEDBACK]`、`[FEEDBACK-MATERIALS-ACL]`、`[AGENT-CORRECTION-MULTIROUND]`、`[FEEDBACK-MATERIALS-PUBLISH]` 全部 PASS；发布方式为 manual。 |
| binary 功能链 | 退出 0 | 同 manual，`[FEEDBACK-MATERIALS-PUBLISH]` 发布方式为 binary。 |
| business E2E（2026-11-30 首轮） | 退出 1 | `[M5-FEEDBACK]`、`[M5-PUBLISH-GATE]`、`[M5-PUBLISH]`、`[M5-PUBLISH-LEGACY]`、`[M5-PUBLISH-DEPENDENCY]` 及前置 RAG/Agent 检查 PASS；family 标签断言失败，原因见下节。 |
| business E2E（2026-12-01 修复后） | 退出 0 | `[M5-FEEDBACK]`、`[M5-PUBLISH-GATE]`、`[M5-PUBLISH]`、`[M5-PUBLISH-LEGACY]`、`[M5-PUBLISH-DEPENDENCY]`、`[M5-FAMILY-TAG]`、`[M4-RELATED]`、`[M5-FACTS]` 及后续 LIFECYCLE/RAG/AGENT/ARCHIVE/OFFLINE 全部 PASS；`[RESULT] Governance leak E2E PASS; exit=0`。 |

manual 与 binary 报告的完整 PASS 行：

- `[M5-QA-FEEDBACK] PASS: authorized Quick QA answer bound exact native chunk IDs; retries produced one staged feedback`
- `[DOCUMENT-FEEDBACK] PASS: shared excerpt, reviewed wording, controlled activation and exact citation match`
- `[FEEDBACK-MATERIALS-ACL] PASS: cross-tenant and revoked shares denied; viewer active preview, counts and download; governance-only archive and redacted audit export`
- `[AGENT-CORRECTION-MULTIROUND] PASS: native preflight, autonomous second search, exact evidence and persisted citations`
- `[FEEDBACK-MATERIALS-PUBLISH] PASS: manual active correction -> formal revision -> native indexing -> new version evidence; original bytes unchanged and authorized old correction archived`
- binary 仅将 `FEEDBACK-MATERIALS-PUBLISH` 的 `manual` 换为 `binary`。

business E2E 的通过项包括：

- `[M5-FEEDBACK]`：真实 staging/approval -> 提前激活 409 -> 隔离夹具推进截止时间 -> 真实 API 激活/guidance；不声称等待 48 小时。
- `[M5-PUBLISH-GATE]`：已索引但未发布目标在 RAG 与 Agent 中不可见，治理提交后才切换 permit。
- `[M5-PUBLISH]`：激活反馈指导 -> 审核提案 -> 真实原生 Markdown 入库/索引 -> 替代；重复发布保持同一 target。
- `[M5-PUBLISH-LEGACY]`：旧格式 sidecar 在绑定前被抑制；重试 reconcile 同一原生 target。
- `[M5-PUBLISH-DEPENDENCY]`：不合格替换回滚切换，旧文档仍可检索。

## 覆盖矩阵

| 设计验收点 | 本轮证据 |
| --- | --- |
| 审核者与权限 | ACL 用例验证跨租户和撤销分享被拒绝；viewer 只能看 active preview/counts/download；治理归档与脱敏 audit export 成功。 |
| 引用版本绑定 | QA 答案绑定精确原生 chunk ID；文档反馈使用共享摘录、审核措辞、受控激活和精确引用匹配；多轮 Agent 记录持久化引用。 |
| 未发布版阻断 | `M5-PUBLISH-GATE` 证明已索引未发布目标在 RAG/Agent 中不可见，治理提交后才切换。 |
| 已索引后切换 | manual/binary 两条 `FEEDBACK-MATERIALS-PUBLISH` 均完成 active correction -> 正式修订 -> 原生索引 -> 新版本证据；原字节不变，旧 correction 归档。 |
| 失败/未知结果 reconcile 不重放 | `M5-PUBLISH-LEGACY` 使用旧格式 sidecar 重试并 reconcile 同一原生 target；`M5-PUBLISH` 的重复发布保持同一 target。 |
| 旧版本权限与修订前后差异 | 旧 correction 归档且原字节不变；跨租户/撤销分享被拒绝。修订前后答案文本的独立 A/B 指标本轮未输出，见限制。 |

## M5-FAMILY-TAG 修复（2026-12-01）

首轮 business E2E 在最后一项 family 标签断言失败：

```
[RESULT] FAIL: native family projection lost a business tag or did not attach the family
```

根因是既有基线变更后的测试语义不匹配：

1. commit `b09461e96`（`refactor(family): 移除投影开关并支持干净环境初始化`）修改 `extensions/taggov/family.go` 的 `publishedFamily`，现在只读 `ext_business_document_family_members`，删除了旧逻辑对 `ext_revision_proposals` 中 published/superseded family 的回退查询。
2. `extensions/business/revision.go` 的 `finalizeRevision` 只对 source/target 入队 `family_tag` 意图，从不插入 `ext_business_document_family_members`；该表只由 `extensions/business/family.go:153` 的 `addFamilyMemberTx`、`family_backfill.go` 和 `family_suggestion_review.go` 写入。
3. 旧 fixture 只创建 revision source 与人工标签，却用 `ext_revision_proposals.family_id` 期待 source/target 都带 `gov:family:` 标签，在新语义下必然失败。

修复遵循 `docs/design/ADR-Document-Family-2026-11-09.md`（§FAM-01：业务族成员由管理者显式创建/确认加入）：

- `extensions/scripts/business_e2e.py` 在反馈与修订前调用 `family_create` 并 `family_member_add` 登记 revision source；目标文档发布后再次 `family_member_add`，让两个版本都属于同一个显式业务族。
- M5-FAMILY-TAG 的等待条件改为直接观察两篇文档的原生标签出现同一个 `gov:family:` 标签 ID，不再用 outbox 行数代替投影结果；仍校验人工标签 `fixture-business-label` 未被删除，且新旧版本共享同一 family 标签 ID。
- `extensions/scripts/governance_e2e.py` 的意图断言改为 `count(DISTINCT aggregate_id) = 2`：成员登记会追加 `family_tag` 意图，按 aggregate 去重才能表达“source/target 各一”的验收语义。
- `run_family_cutover` 仍按 `ext_revision_proposals.family_id` 读取 legacy 族；该 legacy cutover 演练（`AGENTRAG_FAMILY_CUTOVER_E2E=1`）与本 fixture 互斥：本 fixture 已把两版本登记进业务族，cutover 需要仅有 legacy 历史的语料，本轮未运行该路径。

2026-12-01 重跑结果（`tmp/e3-business-e2e-6.log`）：

```
[M5-FAMILY-TAG] PASS: real worker projected the registered business family to both versions and preserved the business tag
[M5-FACTS] PASS: source superseded, single published proposal, two family projection intents and FK integrity
[RESULT] Governance leak E2E PASS; exit=0; local fixtures only, no cloud model claim
```

## 限制

- 未执行真实生产安装版、真实模型服务或真实用户语料；本地模型夹具只验证控制流和引用传播。
- 修订前后回答文本差异没有独立指标；本轮证明的是新版本入库/索引、新版本证据和旧 correction 归档，不可外推为答案质量提升。
- M5-FAMILY-TAG 已通过显式业务族 fixture 修复；本轮未修改 `extensions/taggov/family.go` 或 `extensions/business/revision.go` 的产品语义。
- legacy family cutover 演练（`AGENTRAG_FAMILY_CUTOVER_E2E=1`）需要仅有 legacy 历史的语料，与本次登记业务族的修订 fixture 互斥，本轮未运行；该场景仍由 FAM-03 的独立验收覆盖。
- 所有 scratch、日志与临时二进制均在 `tmp/`，不属于交付物。
