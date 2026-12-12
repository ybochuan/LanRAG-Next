# 单条引用反馈实施计划

> 按冻结设计使用 TDD。工作目录为独立 Git worktree，基础 09e9ad196；不得改主 checkout 热修，不部署、不推送。设计文档：同目录单条引用方案。

**目标**：新生成的全局回答从一条可验证的最终真实引用提出勘误，送入其所属库；现有机构权限与激活规则不变。
**架构**：Core 成功态落原生引用定位；反馈 API 重核权限、锁定单条、转 Host 单库；前端复用评价弹窗、复核队列和已有正式修订。
**技术**：Go、Vue 3／TDesign、现有 Core 消息 JSON 与 Host 事务收据。

## 契约
- 内部 Go 类型以 `types.MessageExecutionContext.FeedbackCitationAnchors`（技术上实际类型名可按源码调整）承载服务端写入、不接受客户端回传的定位列表；包括库、文档、版本、分块、内容指纹、最终显示引用序号。会话／终态消息与用户身份另有外层绑定。
- 现有反馈 GET 保留旧字段；新增 `citation_choices`（`selection_handle`、`reference_index`、`knowledge_base_name`、`document_title`、可选 `location_label`／`version_label`／`submission_state`）。GET 带 `selection_handle` 仅回此条款预览 `selected_citation`（同一 handle、`excerpt`）和绑定快照摘要。POST 增可选 `selection_handle`，其余既有 `operation_id,rating,reason,text,snapshot_digest` 不变。旧接口没有凭据时继续评价，消息仅在合法成功条件下提供选择。
- Core 内部与 Host 交接应只带单库单引文的可信定位与用户说明，不传全局问题、答案、任一他库的信息。最小可审勘误合同由后端两边协调，浏览器不能提供库、版本、正文或审批字段。失败、撤权或换版保留现有封闭行为。

## 执行次序与验收
- [ ] Core 证据：给正常完成的普通/Agent 增加真实发送与最终引用交集，保存固定定位；新增失败、中断、未实际引用、缺标签身份不得产生凭据的红→绿测试。涉及 types、chat_pipeline/Agent 封口、必要的 message 完成写入。
- [ ] 后端提交：扩展 Core handler 读和写，仅用可信记录建立选项及快照；Host 复用待复核记录权限、原文锚点和事务去重。A/B 选择、旧反馈、他人会话、重复相同、复用操作 ID 改条款、撤权换版、无权限通知验收。不得把已批准视为生效。
- [ ] 前端：AnswerFeedback.vue 与 API 类型，评价／纠正、无可用引用、切换草稿、防重复及刷新回执；复核自动带入已核对条款、状态与权限提示。扩充组件测试、类型和六语。
- [ ] 集成：原生双库已引用 A/B 只选 B；审批前答案不变、有效勘误正确进入明确定义场景、撤回不继续生效，不共享 A 的数据。记录真实与夹具边界。
