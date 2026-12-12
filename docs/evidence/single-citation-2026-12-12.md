# 单条引用勘误验收（2026-12-12）

独立工作区基线 09e9ad196。复用 010846 便携资源，构建独立 Core/Host，回环端口 18090。未混入主工作区热修。最终验证 Core 3b7ad5c27eafb317579c6d9f60ab60c548127f5253be354a706bbb3210cd58a0，Host aeab4844744abdf866b46a6ba441ee89684213c6b4b3db3f83b0526e12766a18。仅用合成库及已有模型配置。未安装或推送。

## 真实模型与应用 API

使用 011621 双库 smoke 夹具副本，A 为 Onsite Checklist，B 为 Customer Signature Form。仅通过 LanRAG 应用调用原生向量、精排和 deepseek-flash。两入口新会话不选库、不用 @。问题为 “MKBFIXTURE onsite company service attachment forms. List Attachment 1 and Attachment 2 by name with a separate citation for each.”

- 最后一轮普通首字 / 完成 719 / 1219 ms，Agent 609 / 812 ms。保存的来源候选分别 6、4，答案最终各展示 2 个标记，服务端可选条款均为 2。两入口分别从同一回答挑 A 和 B。逐条 GET 预览，POST 时只交 selection_handle、snapshot_digest、operation_id、rating、text。四次均 pending_review，重复请求返回同一反馈 ID，通知数 2 → 4。逐单核对 citation_chunks 仅一个文档定位，submitted_context 仅 rating 和 citation_scoped。未共享整段问题、回答、他库段落。
- 通过管理 API feedback_approve 审核 A，只适用 Atlas，定稿将第一份改为 ORCHID Checklist。仅在合成数据库把这条 approved 记录的 ready_at 调至过去，随后通过 feedback_activate 和 feedback_withdraw 执行业务动作，修订 1 → 2 → 3 → 4。没有修改系统时间。独立 Go 测试用测试时钟前移 49 小时核实实际冷却逻辑及原始快照不变。

| 同题对照 | 普通问答及 Agent 的一致结果 |
| --- | --- |
| 待审，Project: Atlas | 两库均在，未出现 ORCHID 或勘误引用 |
| 生效，Project: Atlas | 两库均在，ORCHID 和固定条款勘误引用出现，B 仍为 Signature |
| 生效，Project: Beryl | 两库均在，B 仍为 Signature，未套用 A 的勘误 |
| 生效，未提供项目 | 追问项目，零引用，无勘误泄漏 |
| 已撤回，Project: Atlas | 两库均在，ORCHID 和勘误引用消失 |
| 当前版本改变 | TestSingleCitationPublicationLifecycle/new-version 证明原锚点不自动迁移。此项为自动化 |

早期复现了未明确标注项目时的追问。只接受原问题开头明确、单值且有分隔符的项目字段作为不同项目的排除依据，不凭改写问题推断。未验证任意自然语言项目表达。前端按组件验证，未在原生 WebView2 人工点击。

## 复跑

- extensions 下 go test -mod=readonly ./corrections ./business ./management ./host -run 'Citation|Feedback|Project|VersionedCorrection' -count=1 退出 0。额外 TestReviewedCorrectionPublicationReplacementAndMarkdown 在沙箱 renameat 失败，在本机独立临时目录重跑退出 0。
- 根目录 go test -mod=readonly -tags sqlite_fts5 ./internal/handler -run 'TestFeedbackAlert|Citation' -count=3 退出 0。修复前同一次反馈重试创建 2 条通知，修复后并发重试、已读重试均保留同一记录。
- frontend 下 npm run check-i18n 退出 0。tsx --test src/views/chat/components/AnswerFeedback.test.ts src/views/business/citationReview.test.ts src/i18n/localeKeyAudit.test.ts 25/25。默认 type-check 缓存目录不可写，改用 vue-tsc -p tsconfig.app.json 和 tsconfig.node.json 各自传可写的 --tsBuildInfoFile 和 --noEmit，均退出 0。
- 合成对照清单位于 extensions/eval/goldset/single-citation-20261212.json，单独记录状态机和答案标识，不并入原 E1 计分基线。
