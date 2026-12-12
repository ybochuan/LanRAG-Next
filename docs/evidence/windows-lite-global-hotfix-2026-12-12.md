# Windows Lite 全局问答热修验收（2026-12-12）

## 环境与方法

基线 09e9ad196，Windows 本机。日用 Host 已占 8090，未停止或替换。沿用 010846 候选资源、桌面入口、Go 编译参数，验证源清单后以 Go overlay 将测试 Core 和 Host 的回环 8090 改为 18090，正式构建不使用 overlay。未启动第二套 Chat、Embedding 或 Reranker。已有本地 8081 /health、8082 /health 均 ok，/v1/embeddings 返回 2560 维，/v1/rerank 两输入返回两条。云端是 LanRAG 配置的 deepseek-flash。临时 profile 使用 SQLite 只读备份，运行结束清理临时 DB。日用数据库和安装未覆盖。

每次新建会话，分别 POST /api/v1/knowledge-chat/{session} 和 /api/v1/agent-chat/{session}，内置 quick-answer 和 smart-reasoning，禁用联网搜索与自动标题，默认请求不传库、文件、mentioned_items。计时从提交请求到首个非空 answer 事件、complete 事件。按知识库、文档及分块 ID 与 ext_document_version_family 当前版本对应的 ext_source_snapshot_evidence.chunks 交叉核验。版本短码为版本 ID 的 SHA-256 前 10 位。只在用户明确允许的原题会话中使用日用样本，复测需重新确认资料外发范围。

## 实测结果

原题为「上门人员原则上应在多长时间内将资料交回网点柜面？」

| 场景 | 普通问答，首字/完成 ms | Agent，首字/完成 ms |
| --- | --- | --- |
| 010846 同源隔离版，原题 | 1907/1907，26 字兜底，0 引用 | 906/1609，原则上当日或次日，2 个正文引用，部分来源 |
| 修复普通问答后，原题 | 1609/3015，原则上当日或次日，6 个正文分块引用全部在 references，部分来源 | 沿用上一行，未重复发送 |
| 修复版，合成 A/B 和 A 库无版本附件混合 | 1000/2703，A、B 正文和标识均在，缺版本附件无正文、无卡 | 1359/1750，同左 |
| 修复版，显式 @ A 单个文件 | 1218/1828，仅 A 正文和标识，返回已绑定的附件下载元数据 | 1016/1422，仅 A 正文和标识，无卡 |

原题来源为同库两份有当前快照的制度。fd8bccaca9、aadb0fb262 的原则段落均有当日、次日，后续条款分别出现 5、10 个工作日，两文件另有最迟 5 个工作日条文。普通回答出现两种天数，Agent 出现 5 个工作日。原文存在这些时限，不能把其中任一概括为统一例外。仅核实原则结论、引用与时间用语，未逐句裁决每个例外。原题未输出附件或下载。两库覆盖由独立双库题证明。显式单文件经快照核验，单文件链路未附显式 source_version_id。下载元数据与正文来源分开统计。

复现混合库使用已有合成夹具 011244，A、B 文本均含 MKBFIXTURE，分别含 POLICY_RULE_872911、OTHER_LIBRARY_NOTE_51021。A 的已绑定 PDF 含 FCANX34085，无登记版本。问题为 “MKBFIXTURE onsite company service. List the policy and other library note identifiers exactly, including numbers. Cite each source.” 单文件传 knowledge_ids=[A] 和 mentioned_items=[{type:file,id:A,kb_id:库A,name:synthetic-multikb.txt}]，只问 policy identifier。两入口全局均标记 partial_sources，正文没有子件唯一标识。两个固定版短码 d91ba61c4a、baac41ae0c。此前受控 Chat 的 17/17、4/4 另见原夹具记录，未计作本次真实生成结果。

## 定位与自动化

关闭诊断副本的云端调用后，原题两次在 answerEvidence.filter 内于检查器调用之前丢失全部来源。原生子分块保留父编号，被 plainModelSource 排除。新增 TestMultiKBNativeChildRequiresItsOwnVerifiedBody 修复前退出 1，修复后通过。当前只在副本上剥离父定位，仍拒绝重写、合并正文，逐块验证内容和修订后写入服务端核准的版本。

- extensions 下 go test -mod=readonly ./lineage ./provenance -count=1 退出 0。
- Windows 根目录首次整包测试 extensionbridge 通过，chat_pipeline 固定 8090 与日用服务冲突，agent/tools 有 MCP schema、符号链接、Shell 和 Python 工具六项失败，整组退出 1。未修改这些无关测试。
- 对测试及被测文件中回环 8090 统一做 18190 overlay 后，go test -mod=readonly -tags sqlite_fts5 -overlay=<tests.json> ./internal/extensionbridge ./internal/application/service/chat_pipeline ./internal/agent/tools ./internal/application/service -run 'MultiKB|Ancillary|CheckedKnowledge|CheckedDownload|BoundAttachment|EvidenceSlice|StreamingSourceProof|RelatedAnswer' -count=1 四包退出 0。空闲 8090 可省 overlay。
- 隔离修复版 Core SHA-256 d84e4b60d6d907fa554b0bc61e2ece5a0b2d4712f042fd1856c1c303e94c3ef2，Host 496ad69f8460cfa6201ff76534b8e216e560b7bf4f13a4309ca47414a42bac3a。未据此宣称正式安装验收、历史版查询或 WebView2 点击已通过。

## 发布与回滚

从干净热修提交重新构建 Lite Web 与便携目录，按 deploy/windows-lite.nsi 打包，7z t 校验并解包核对哈希。待用户确认前不覆盖日用安装、不推送。若之后获准安装，先正常退出桌面、确认进程已退出，备份上一版 09e9ad196 的程序目录及用户 profile，保留校验清单。若冒烟失败，退出新程序，恢复此前核对过的程序目录，保留当前 profile 和后续新增文件，不自动回写旧数据库。若涉及数据不兼容，先另存现场并在副本验证，再单独确认恢复方案。
