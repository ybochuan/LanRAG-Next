# E-03 反馈闭环隔离验收（2026-11-30）

## 状态

E-03 的功能链已在隔离 Core/Host 上跑通：Quick QA 反馈绑定精确原生 chunk、重试只生成一条待审核记录、审核后冷静期结束可激活；文档反馈、跨租户/撤销分享 ACL、多轮 Agent 纠错引用、manual 与 binary 两种正式修订发布均通过。M5-FAMILY-TAG 的 business E2E 失败是既有基线变更后的测试语义不匹配，不是本轮 E-03 发布链失败，详见下文。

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

## 结果

| 运行 | 结果 | 关键输出 |
| --- | --- | --- |
| manual 功能链 | 退出 0 | `[RAG-ACTIVE]`、`[PROVENANCE-RAG]`、`[M5-QA-FEEDBACK]`、`[DOCUMENT-FEEDBACK]`、`[FEEDBACK-MATERIALS-ACL]`、`[AGENT-CORRECTION-MULTIROUND]`、`[FEEDBACK-MATERIALS-PUBLISH]` 全部 PASS；发布方式为 manual。 |
| binary 功能链 | 退出 0 | 同 manual，`[FEEDBACK-MATERIALS-PUBLISH]` 发布方式为 binary。 |
| business E2E | 退出 1 | `[M5-FEEDBACK]`、`[M5-PUBLISH-GATE]`、`[M5-PUBLISH]`、`[M5-PUBLISH-LEGACY]`、`[M5-PUBLISH-DEPENDENCY]` 及前置 RAG/Agent 检查 PASS；最后 `[RESULT] FAIL: native family projection lost a business tag or did not attach the family`。 |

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

## M5-FAMILY-TAG 基线不匹配

business E2E 的失败只出现在最后一项 family 标签断言：

```
[RESULT] FAIL: native family projection lost a business tag or did not attach the family
```

scratch 目录：`/mnt/d/LanRAG-Next/tmp/e3-business-scratch/governance-e2e-ippta3my`。

现场事实：

- `ext_revision_proposals` 有 published target `31fbbfbc-ec53-471b-b7b1-0601d5ff50b1`、source `02ba675c-5e49-43c5-83bf-68acdb9ba5a7`、family_id `4fe00767a5a3fbd8f6a20d3b9491576e`。
- `ext_business_document_family_members` 与 `ext_business_family_member_history` 均为 0 行。
- `family_tag` outbox 两条均为 done。
- `ext_kb_tag_mapping` 只有 `gov:state:active` / `gov:state:superseded`，没有 family 映射。
- native `knowledge_tags` 只有 gov:state 四标签和 `fixture-business-label`（id `8a1d7cbc-665f-4471-90de-0f94d6863b0c`）；`knowledge_tag_relations` 的 source 有 user+superseded，target 只有 user tag。

根因是既有基线变更，不属 E-03：

1. commit `b09461e96`（`refactor(family): 移除投影开关并支持干净环境初始化`）修改 `extensions/taggov/family.go` 的 `publishedFamily`，现在只读 `ext_business_document_family_members`，删除了旧逻辑对 `ext_revision_proposals` 中 published/superseded family 的回退查询。
2. `extensions/business/revision.go` 的 `finalizeRevision` 只对 source/target enqueue `family_tag` 意图，从不插入 `ext_business_document_family_members`。该表的插入只发生在 `extensions/business/family.go:153` 的 `addFamilyMemberTx`、`family_backfill.go` 和 `family_suggestion_review.go`。
3. `extensions/scripts/business_e2e.py:516-541` 只创建 revision source/user tag，没有建立业务族成员；`extensions/scripts/business_e2e.py:656-676` 却用 `ext_revision_proposals.family_id` 拼 `gov:family:`，并期待 source/target 都带 family tag。该断言在新语义下必然失败。

因此本项应记录为既有测试与新 family 投影语义不匹配，不能据此判定 E-03 的正式修订发布链失败。是否补建业务族 fixtures 或调整 `business_e2e.py` 的 M5-FAMILY-TAG 断言，需单独授权，不在本轮 E-03 范围内。

## 限制

- 未执行真实生产安装版、真实模型服务或真实用户语料；本地模型夹具只验证控制流和引用传播。
- 修订前后回答文本差异没有独立指标；本轮证明的是新版本入库/索引、新版本证据和旧 correction 归档，不可外推为答案质量提升。
- M5-FAMILY-TAG 仍需在单独任务中修正测试或补齐业务族初始化；本轮未修改 `extensions/taggov/family.go`、`extensions/business/revision.go` 或 `business_e2e.py`。
- 所有 scratch、日志与临时二进制均在 `tmp/`，不属于交付物。
