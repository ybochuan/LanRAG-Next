# 问答关系回归：合成验收矩阵（离线）

基线 `sync/v0.9.1@d8e707605f66faa9d67360e3538024ef8bec7ad6`。本目录只定义**应观察到什么**。不创建知识库、不发请求、不启动服务；清单通过不代表产品或模型通过。只用人造语料。证据不含令牌、真实文件或用户问题。

## 用法

从仓库的 `extensions/` 执行：

```text
python -B -X utf8 scripts/relation_gold_set.py
python -B -X utf8 scripts/relation_gold_set.py --plan
python -B -X utf8 -m unittest discover -s scripts -p relation_gold_set_test.py
python -B -X utf8 scripts/relation_gold_set.py --wire-root ..
python -B -X utf8 scripts/relation_gold_set.py --evidence <本机脱敏记录.json>
```

- 默认校验清单并打印未测数量。普通与 Agent 各 17 个问答场景、1 个引用去重组件检查和 7 个单引用状态，加 10 个只读工具检查，共 60 项。`--plan` 输出逐题的判定条件，不是可直接提交给模型的请求。
- `--wire-root` 可选，仅用于同时合入 P2 Host、Core 的代码树。静态核对四个关系类型、`relatedTarget` 的 JSON 字段和 Go 类型（Core 内嵌 `RelationSemantics`）、请求头、MCP 提示字段。旧基线应失败。不能代替真实 HTTP/JSON-RPC 验证。
- `--evidence` 离线核对已采集记录，退出 0=全部齐备且人工判定通过，1=格式/断言/人工失败，2=无失败但有未测项。没有完整证据的项目不填；只缺人工判读，记录中省略 `review`。缺失不算失败，也不计通过。不同构建、受控生成、真实模型与 WebView2 的证据分开存放，不合并充当一轮。
- 最小示例在 `scripts/relation_gold_set_test.py:fixture()`，全是单元测试假数据。其全局样例应为 1 通过、59 未测；给持久化引用追加第一条的副本、只修改 `score`，应为 `duplicate-references`。同文档同块同摘要但版本不同见 `test_different_pins_same_document_chunk_and_hash`。

## 统一点验时准备

1. 使用同租户 A、B 两个授权合成库。按 `relations-20261212.json` 的 `sources` 构造独立小场景，每个符号是一段可核对的原文。不同时启用所有关系。默认两模式不传 @，明确选库／文件两题必须通过产品选区操作，不能只在问题里写“只查”。核对实际授权、初排、模型可见片段、落库引用、答案中引用、下载入口，各自记录。显式选区之外的结果不能通过提示词、工具或下载绕回。
2. 正式补充 `notice(B) → policy(A)` 绑定父版且生效，补查题控制初排只有主件。单独设置未经确认或过期项作排除对照。附件 `sample → binding`、`form → required` 使用真实归属和已确认映射，保存原件 SHA-256，加同名候选作干扰。仅下载许可不能证明必填，必填必须有对应条款。独立模板不当作附属文件。 在 mcp-template 夹具中，主件的 attachments 与 related_attachments 均应只列同一张有权的独立模板（mapping_status=template），supplements 为空；本地下载路径是入口提示，不证明已读内容、成功下载或必填。
3. 其余四种关系均在 A 库，登记的源为 `exception/competing/steps/template`，目标为 `policy`，从主件进入是 `incoming`。创建后通过正式业务动作确认，不手改表：`ext_clause_relations` 和视图 `ext_clause_current`、两端快照块及摘要、`ext_business_audit` 必须一致。例外生效 `active`；冲突先 `awaiting_resolution` 再 `resolved`。三种裁决分别用独立样本，`prefer_source` 永远指登记源，`contextual` 的示例裁决是线上五日、线下十日。旧版问题保持所指定的同一身份（32 位小写十六进制 version_id），智能推理展示固定摘录，普通只引导切换到智能推理；通过合成夹具模拟无法核对，禁止删除用户原件。
4. 按 `single-citation-20261212.json` 原项目、题目、选择和条件构造勘误。待审、审核通过都不等于生效；仅 active + Atlas 修正 A，保留 B，其他项目、撤回、换版不得串用。未知项目应追问。用生效指导层状态判断撤回，不把 `ext_qa_feedback` 的历史批准记录当作当前状态。
5. 沿用 `../mcp/README.md` 和三题清单；另查单文件授权、跨库补充、四种关系和冲突两状态。工具结果是线索，不等同于模型读到正文、最终准确作答或真正可下载。现行题仅检查未调用归档工具；旧版问答实际可读性另看 QA 题。必须能查到该轮调用跟踪才可填空调用列表。

## 离线证据字段

`libraries` 映射 A/B 至两个不同的库 ID，`pins` 将上面的符号映射到独立采集的固定锚点。锚点是 `knowledge_base_id, knowledge_id, version_id, id, content_hash`；也接受 `document_id,chunk_id` 代替文档与块字段。摘要采用原始快照值，不从显示截断文本计算。工具附件在 `files` 中登记 `travel_form,travel_notice`，普通附件登记 `sample,form`；`hashes` 登记普通附件原件摘要。换版另设 `feedback_new`。不要在锚点缺失时用当前版本回填。

`records` 是数组，每个元素对应唯一 `id,mode`（见 `--plan`）。`grants` 形如 `[{"kb":"a","whole":true},{"kb":"b","whole":true}]`；单文件为 `[{"kb":"a","docs":["policy"]}]`。人工逐题对照 `review` 所列期望及真实运行记录，明确通过才写 `"review":"pass"`，失败写 `"review":"fail"`。脚本检查证据一致性，不自行判定自然语言含义。

| 适用范围 | 记录字段 |
|---|---|
| 普通、Agent | `read`（核对后实际进入模型）、`references`（落库原始列表，勿预先去重）、`cited`（确实引用的正文），均为锚点数组。另填 `downloads` 附件卡片数组；不含另列的补充通知。 |
| 明确选区／补查题 | `initial` 初排锚点数组。补查题及新关系题另填 `relation`，即对应的 Host targets 元素；新关系使用 `X-LanRAG-Relation-Semantics: 1`。 |
| 下载题 | 原生 `RelatedAttachment` 卡片，加实际下载的 `http_status,sha256`。匿名请求、停用与换版另作人工负例。 |
| 指定旧版 | `requested` 是先前封存的旧版锚点。普通另填 is_fallback、answer；智能推理填 correction_check、answer 和原始归档 hits（成功含库、文档、版本、块、历史状态和摘录，失败为空数组）。归档摘录不是普通模型输入、现行引用或勘误锚点，故两模式 read/references/cited/downloads 均为空。 |
| 去重组件 | read 填进入去重前的两版锚点及一条重复，references 只填存档的两个不同 pin；不要求生成答案。 |
| 勘误 | `state,project,clarification,corrected,answer` 依次为指导状态、项目或 null、是否追问、被指导覆盖的锚点数组、合成回答。 |
| MCP | `calls` 中记录一次独立探测的 `name` 与解包后 `result`；归档工具记录 `hits`，现行负例可为空。不是 Agent 的所有非 MCP 调用。 |

## 对应代码

- `extensions/cmd/agentic-eval/main.go:274,318` 在该基线固定传一个库；其 `Reference` 不带版本。不能据此证明默认全局。复用 `scripts/gold_set_eval.py` 的文档和分块字段解析，但不沿用只按文档和分块合并的引用收集器，不混入原 E1 分数。
- 原生检索结果 `internal/types/search.go:168`、封存锚点 `internal/types/feedback_citation.go:14`。属于同租户的一次运行内，按库、文档、版本、块、摘要判同一引用，忽略排名分数。
- 关系字典 `frontend/src/views/business/model.ts:51`，状态 `extensions/business/clause.go` 与 `extensions/store/migrations/021_clause_relations.sql`。传输两端 `extensions/provenance/related_answer.go`、`internal/extensionbridge/related_answer.go`，工具 `extensions/mcp/{server,archive}.go`，卡片 `extensions/contract/attachments.go`。
