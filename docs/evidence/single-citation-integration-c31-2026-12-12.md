# 单条引用勘误：c31 合并候选复测（2026-12-12）

**基线**：c31a1bc48c3f410a0005547b5ad704fc5185656e。读取独立 09e9ad196 工作区的 33 项已跟踪改动与 14 个新增文件；原件逐个 SHA-256 不变。保留早期验收说明，仅适用于旧基线；本次没有调用外部模型、日用库或安装版。

## 差异和反例

- 六语自动合并。Agent 和 Bridge 两处人工合并，保留 CheckNativeEvidenceSlice、逐库省略、命名附件严格模式、清单提示、附件卡和 source_version_id，补齐 ChunkIndex。原始拼合在普通省略与清单两例给排除的附件生成空版本中间凭据；现在只对 Host 完整校验后的已定版正文生成候选。
- 预览 B 后从持久化回答移除 B 标记、改动版本、删去版本或移动片段序号，原测试 HTTP 提交均意外返回 200。修正后预览与提交使用与完成时相同的匹配规则；只比较已封存的精确位置，不重建缺失记录。上述四例及旧回答、未完成、禁用、撤权、标题变化都拒绝且不增加 Host 写入。单选 B 不带 A 的正文、标题或库 ID。
- 模拟终端模型及真实工具结果渲染：仅召回、上一轮内容、下载卡、截断、正文改写或同标识冲突都不能替代实际输入。普通问答完成事件到模拟消息保存、Agent 真实工具消息组装到模拟模型及完成事件均有覆盖。已批准不等于已生效；按项目、撤回、换版及同操作重放由合成扩展测试验证。

## 复跑记录

- Windows Go：Core 八包 71 个顶层测试；扩展四包 24 个顶层测试，均通过。数字不重复计入子例或首轮。扩展模块边界脚本通过。新增 Agent 正例最初使用字面量 chunk 作片段 ID，原生标识替换将 XML 标签也替换，因而没有产生凭据；用 UUID 作正例，保留畸形输入作为反例。修正夹具后重跑 Agent 包，其余七包采用同批已通过结果。未改变原生标识替换。沙箱初跑 TestReviewedCorrectionPublicationReplacementAndMarkdown 的 renameat 报句柄无效，同一代码改在本机独立 TEMP/TMP 复跑四包通过。
- 前端：六组组件/API/语言键测试 44/44，npm run check-i18n 16/16（有重叠），vue-tsc 的 app 和 node 两项分别退出 0。仅复用已安装的本地依赖。
- 未做全仓全量、真实模型、安装版 WebView2、正式库验证，未部署或推送。

~~~powershell
$env:GOWORK='off'; $env:GOPROXY='off'
go test -mod=readonly -tags sqlite_fts5 ./internal/types ./internal/modelcontext ./internal/extensionbridge ./internal/handler ./internal/handler/session ./internal/agent ./internal/agent/tools ./internal/application/service/chat_pipeline -run 'Feedback|Citation|GlobalKnowledgeAnswer|GlobalNoCurrentEvidence|MultiKB|Ancillary|Checklist|BoundAttachment|AttachmentResponse|AttachmentDownload|AttachmentResource|AttachmentEnrichment|RelatedAnswer|CheckedKnowledge|CheckedRelated|TestSliceRequest|TestAgentStreamHandler|QuickAnswerTurn|NativeChild|TestChecked|TestBoundCards|TestAgentRelated|TestAmbiguousNative|TestQuickAnswerCompletion|ExpandedChild' -count=1 -v
Push-Location extensions
python scripts/check_module_boundary.py
go test -mod=readonly ./corrections ./business ./management ./host -run 'Citation|Feedback|Project|VersionedCorrection|ReviewedCorrectionPublicationReplacementAndMarkdown|Checklist|Omitted|Ancillary|BoundAttachment' -count=1 -v
Pop-Location
Push-Location frontend
npm.cmd run check-i18n
node node_modules/tsx/dist/cli.mjs --test src/views/chat/components/AnswerFeedback.test.ts src/views/business/citationReview.test.ts src/i18n/localeKeyAudit.test.ts src/api/relatedAttachments.test.ts src/components/RelatedAttachments.test.ts src/utils/relatedAttachments.test.ts
foreach ($project in 'app','node') { node node_modules/vue-tsc/bin/vue-tsc.js -p "tsconfig.$project.json" --tsBuildInfoFile "$env:TEMP/p1-$project.tsbuildinfo" --noEmit }
Pop-Location
~~~
