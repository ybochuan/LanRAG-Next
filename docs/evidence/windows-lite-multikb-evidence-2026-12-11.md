# Windows Lite 全局问答按来源库核对资料（2026-12-11）

基线：`sync/v0.9.1` 的 `af23d5bef`，候选改动保留在本地工作区。按已授权范围修改 Core 问答与证据桥接、Host 最小只读接口和提示文案；不改数据库模式、原生权限或单库归档协议。不提交、不推送、不更新日用安装。

## 实现

- 保留原生知识库范围解析、召回、排序和 M2。默认范围是当前智能体可用且已授权的库；显式库、文件与标签仍受原生限制。只对当前轮最终命中资料做分库核对，不按全库逐个调用新接口。
- Host 通过现有本地受保护桥接核对原生片段字段摘要、已登记文档版本、生命周期和勘误；拒绝异常身份或无法证实的材料。接口不生成跨库回答的单库归档凭证，不修改资料版本登记。细节见 [Host 契约证据](multikb-evidence-host-contract-2026-12-11.md)。
- 普通问答在模型、流式引用、附件卡和存储记录形成之前使用同一核对结果；Agent 当前多库问答使用经过原生权限控制的知识检索及核对后的工具消息，不重放旧轮内容、也不把其他未逐库核对的工具数据带入这条直接回答路径。原生单库流程保留。
- 一库不可核对时其正文、引用不进入模型或结果；有可用资料时显示「有些资料暂时无法确认版本或勘误，本次仅依据已确认的资料回答。」全部无法核实时只返回说明，不调用回答模型，不重复显示横条。
- 原生命中且通过核对的附件可以作为引用。下载卡比引用严格：限同库父件与附件均为本次通过的直接命中、下载描述和原文件名相符；不能仅靠同名或关系推断兄弟附件。

## 分层证据

| 层级 | 结果 |
| --- | --- |
| Host 真 HTTP、临时 Shared SQLite、合成 Core 原生快照 | 测过普通版本、已审核勘误、项目不足、字段与整文版本变化、离线、跨库、错误桥钥、拒绝未登记文件；接口不写来源记录。 |
| 扩展相关包，Windows 串行 | `go test -mod=readonly -p 1 ./lineage ./provenance ./guidance ./corrections ./host -count=1` 退出 0；较早并发跑出现 Windows 临时文件占用与已有环境型失败，不用旧失败掩盖本次串行结果。 |
| 普通问答 | 真实会话事件链及模型输入，使用本地 HTTP 双库与模型夹具；双库同名、部分失败、全拒绝、无命中和需要项目等，检查引用、附件与替换快照，定向退出 0。 |
| Agent | 定向测试使用真实原生搜索工具、合成服务/Host、录制模型输入和 SSE。覆盖默认无 @、显式文件收窄、不借用跨库和旧轮内容、工具执行许可拒绝、两库合并、部分/全部失败与归档路径。定向退出 0；全量 tools 的环境对照另记。 |
| Web 文案 | 定向文案与六语审计合计 18 项通过；`npm run type-check` 在允许写构建缓存的复跑中退出 0。 |
| 合并 Core 串行 | 最终五个核心包串行定向退出 0，包括普通问答的默认两库、显式单文件及标签无匹配收窄；受控占用 8090 时，随机端口会话五例仍通过，未停日用服务。 |

## 尚未验证与已知边界

- 双库是测试规模，不是检索上限；未量化真实多库的额外耗时。新增核对有每库及每轮预算，请勿将测试耗时当生产延迟。
- 解析完成而尚未登记版本的文件不会被标为已确认。只读核对不补登记，也不能把原件读得到等同于已经有正确的可追溯版本。如果因此漏掉可用文件，记录为后续改进，而不是关闭核对。
- 未试日用安装、真实 Chat 模型、真实库或原生下载点击。已构建配套便携候选，并用真实 Embedding/Reranker 与合成资料测试；未制作或替换安装包。

## 合并复跑命令

`go test -mod=readonly -p 1 ./internal/extensionbridge ./internal/agent ./internal/agent/tools ./internal/application/service/chat_pipeline ./internal/application/service -run 'Test(MultiKB|GlobalEvidence|GlobalNoCurrentEvidence|GlobalKnowledgeAnswer|Checked|KnowledgeEvidenceRoutes|CurrentSearchReceipt|SingleKBHasNoMultiAnswerState|StreamingSourceProofWaitsForTerminal|KnowledgeQAByEventPropagatesBusinessSession)' -count=1`

五包均通过，退出 0。早期合并复跑因固定 8090 冲突、原生测试库未启用索引退出 1；最终修正为随机端口隔离和原生默认索引策略，仅测试侧调整。Agent 全包另通过；tools 全包仍有 6 项失败，均用 HEAD 原版 overlay 在同一环境复现，不记作全量通过。

## Windows 便携候选原生进程复验（2026-12-11）

- 首轮便携组合构建退出 0。真实 Core／Host + Qwen3-Embedding-4B-Q6_K（2560 维）与 qwen3-reranker-0.6b-q8_0 运行在 Windows。本地 Chat 端仍为合成夹具，非模型答案质量验收。
- 首跑普通问答两项通过；Agent 真实原生重排返回 4 条正文和 2 条摘要，旧分组代码把不能独立核对的摘要连带整库正文过滤。回归先复现，修成仅略过摘要、独立核对正文，不修改原生召回、重排或权限。Agent/工具包新定向退出 0。
- 复验候选 `tmp/wle-multikb-recheck-20261211/LanRAG Lite`，从 af23d5bef 加工作区构建。Host/Web 核对同一源码与哈希后复用，仅重编 Core；构建退出 0。Core SHA-256 `be0b7d5c5e97d9fefd4df57ec97bd2c8cbe637e1f112712c8d7740267d50f86b`、Host `dd1084ef9852dc3d065ddab6aa98eb53bc27b62e46e49c079dbf6358fd3927de`、Web 入口 `7a4f6b8cd54bcdbbca60cb13b7031b54c2bc8e8dc01612d4fa479601ad8af669`，完整文件哈希和变更源码清单留在候选目录。
- 独立合成 profile：经原生上传解析两份同名文件，默认不指明知识库。阶段 1 仅 A 登记：普通问答只向 Chat 夹具发送 A，只发 A 的引用，SSE `partial_sources`（527.8 ms）；登记 B 后普通问答及 Agent 都向同一轮 Chat 夹具发送 A、B，SSE 都引用 A、B 并结束（205.1 ms、304.0 ms）。三轮各调用一次真实 Embedding 与 Reranker；两份上传等也触发额外的 Embedding 请求。时长是三条合成样本，不是规模性能。复验退出 0，`runtime-probe.log` 和 `live-multikb/results.jsonl` 留证。
- 逐项证据来自原生桌面进程的本机 HTTP/SSE，不声称用原生 WebView2 操作、用真实 Chat 生成、已验日用安装或真库；没有替换日用版。此次临时启动的模型在探针结束后关闭。
