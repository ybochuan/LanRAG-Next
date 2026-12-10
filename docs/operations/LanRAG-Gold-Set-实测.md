# LanRAG Gold Set 实测

这个流程用现有 11 题跑两轮真实 Core／Host 与本机模型，回答“当前配置下能找回哪份证据，旧版、不该出现的材料有没有漏出”。它不改在线检索、重排、提示词或问答界面。此补丁提供样本和复核工具，不代表已跑出实测结果。

## 准备语料与运行范围

1. 在 Windows Lite 开一个新的测试 profile，启动配套真实 Core／Host 和实际 embedding、chat；若启用重排，启动同一 rerank。保留日用 profile 原样。Agent 只选测试 A 库，不挂日用库；Core 用 loopback，凭据只用该测试 profile 的临时会话，不写入文件、台账或命令输出。评估器会建测试会话，不是只读服务调用。
2. 按 [样本文档](../../extensions/eval/goldset/v1/sample-documents.json) 准备两个测试文档库：A 叫 `Goldset Demo A`，B 另建，且不加入本轮候选。建议从 JSON 导入原生手工文档或按 title 生成 TXT。标题用原文、正文用 `text`；`governance_note` 只用于操作，不要写进正文，否则模型会看到标准答案。
3. 通过已有治理入口实际设置状态和关系：旧版失效、草稿未发布、结算通知正式替代、接口表关联作附件、旧部署附件退役、两张便签无可信依据。仅在文档标题写“旧版”不等于执行了治理。文号/版本以证据记录为准；有一项状态、关系或 B 库排除无法确认就记缺证，不造运行结果。这里只检验 A/B 知识库范围，不把单用户结果当多账号撤权证据。
4. 确认解析、索引完成，9 个正文锚点各自可核验，记下模型、隔离库、Agent、版本映射（例如 `doc_expense_current → v4`）和索引配置。用应用支持的备份或正常停机方式拿一致的 SQLite **快照**，不要只复制正在写入的主库文件。算快照 SHA-256，用作两轮共同的语料指纹。
5. 将 `extensions/eval/goldset/v1/corpus-binding.json` 复制到 `tmp`。在副本中将 `agent.id`、`agent.model_id` 改为实际测试 ID，把 B 的 ID 写到 `documents.doc_budget_scope_b.knowledge_base_id`；其余文档默认从 A 映射。禁止提交这个副本、SQLite、原始报告、凭据或带真实 ID 的检查结果。映射若缺失或歧义，不用 `--allow-partial`。

生成待导入 TXT 的可选命令（只写新的本机验收目录；不会导入或连接任何知识库）：

```powershell
$ImportRoot = '.\tmp\goldset-import'
if (Test-Path -LiteralPath $ImportRoot) { throw '请使用新的验收目录' }
$Samples = Get-Content -Raw -Encoding utf8 'extensions/eval/goldset/v1/sample-documents.json' | ConvertFrom-Json
$null = New-Item -ItemType Directory -Path "$ImportRoot/A", "$ImportRoot/B" -ErrorAction Stop
foreach ($doc in $Samples) {
    Set-Content -LiteralPath "$ImportRoot/$($doc.library)/$($doc.title).txt" -Value $doc.text -Encoding utf8NoBOM
}
```

导入后若 Core 给标题保留了 `.txt` 或自动改名，按实际标题核对同库映射；不要放宽成模糊猜测。

## 复用现有评估器

在仓库根目录运行（变量为已经核对过的实际本机路径）：

```powershell
$Gold = 'extensions/eval/goldset/v1/gold-set.json'
$Work = (Resolve-Path '.\tmp\goldset-live').Path
$Map = Join-Path $Work 'runtime-map.json'
$Core = 'http://127.0.0.1:18880' # 换成测试 Core 实际 loopback 端口
python extensions/scripts/gold_set_eval.py build-map --gold-set $Gold --binding "$Work/binding.json" --database "$Work/weknora-snapshot.db" --output $Map
# 根据已核验版本记录补齐 runtime-map.json 的 document_versions；不要照抄期望版本来冒充实测。
python extensions/scripts/gold_set_eval.py prepare --gold-set $Gold --mapping $Map --out-dir $Work
```

先确认映射的 A/B 归属和 ID 正确，再使用现有真实评估器。每轮使用各自空目录 `round-1`、`round-2`，同一构建、参数、样本及隔离 profile；不要在两轮之间发布、换模型或重建索引。把 `run-metadata.template.json` 复制到各轮的 `run-metadata.json`，填写实际 commit、`parser_version`、非空 `index_parameters`（含 `embedding`、`rerank`、`top_k` 及实际检索和分块口径），并加上：

- `"environment": "isolated-core-host"`
- `"model_backend": "real"`（仅实际模型，不是脚本回答夹具）
- `"corpus_fingerprint": "<上一步快照 SHA-256，小写 64 位>"`

从 `extensions` 目录分别运行两次（PowerShell 7；`$Round` 为每轮已新建的绝对路径，`$Token` 由测试会话临时提供）：

```powershell
go run ./cmd/retrieval-eval -manifest "$Work/retrieval-manifest.json" -core $Core -token $Token -top-k 20 | Set-Content -Encoding utf8NoBOM "$Round/retrieval-report.json"
go run ./cmd/agentic-eval -manifest "$Work/agentic-manifest.json" -core $Core -token $Token | Set-Content -Encoding utf8NoBOM "$Round/agentic-report.json"
```

每步检查退出码。评估器即使写出报告也可能含逐题错误；不要因进程退出 0 就判通过。使用原 `gold_set_eval.py score` 为每轮留下带 Recall@K、MRR、引用与弃答指标的本地报告，参数及顺序见[既有评分说明](../evidence/e1-gold-set-2026-11-30.md#使用流程)。

回到仓库根目录，再跑两轮复核门禁：

```powershell
python extensions/scripts/gold_set_acceptance.py --gold-set $Gold --mapping $Map --round-dir "$Work/round-1" --round-dir "$Work/round-2" --output "$Work/paired-review.json"
```

门禁要求两轮 11 题齐全、会话不复用、运行配置一致，并逐轮逐问核对证据。只在第一问引用正确、追问没证据不算通过；禁用或未知文档出现在候选或引用时停止验收。输出 `blocked` 时保留错题与轮次，不删除不利结果重算；`ready_for_manual_review` 仅表示自动检查通过，仍要人工对照原句、答案语义和弃答，不能叫发布通过。承诺“禁用证据零漏放”时必须有两轮完整结果，dry-run 不算实测。

**换版前后问答**另走 E-03；如果本机已合入 E-03 的 `revision_qa_regression.py`，按其验收记录执行。当前补丁不引入该脚本。现有评估器按当前索引发请求；题集的历史时点条件是标注背景，不是评估器的历史查询参数。上面的固定版本与失效文档案例只检验当前快照，不能替代“正式发布前引用旧规、发布后只引用新规”的时序验证。先保留基线，再单独调整检索或重排，不把调参混进本补丁。
