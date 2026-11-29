---
verified_at: 2026-11-29
status: 已结项，生产原路径只读与兼容退役转维护
---

# Windows Lite P7 结项记录

用户授权跳过 P6 冻结观察期，随后授权完成 P7 收尾和结项。复核源码基线 `8665e0303`，确认 Windows 已完成向 `shared-storage/weknora.db` 的切换。生产原路径的旧扩展库没有未合并的 WAL 或 journal，SHA256 与 P6 切换前备份一致。 [P6 切换记录](windows-lite-p6-shared-storage-2026-11-29.md)

| 检查 | 结果 |
| --- | --- |
| 归档 | 从 P6 备份生成 `tmp/p7-20261129/archive-candidate/agentrag_ext.db`。共 3,854,336 字节，SHA256 为 `ec829dd89dad8386d2e8f7490b66ea30b40b7e9830d05e5734f822a50576f1ad`，与生产保留原件一致。Windows 文件标记只读，SQLite 只读连接拒绝建表。 |
| 完整性 | 归档完整性和外键检查通过。41 版迁移记录连续，28 条生命周期状态、66 条事件和 93 条 Outbox 记录可读。 |
| SQLite 隔离恢复 | 用只读归档还原可写扩展库，核对 P6 备份中四个 SQLite 文件的 SHA256。恢复副本可执行写事务并回滚。原生库可读出 45 篇文档，按租户、知识库和文档身份关联到 28 条生命周期记录。 |
| 桌面隔离恢复 | 本机安装版从隔离配置目录启动，Core 健康且 Host 就绪。验收探针确认 `Separate` 模式、1 个知识库、未知文档拒绝和匿名 MCP 拒绝。知识库 API 列出 6 篇可见文档。 |
| 文件和索引 | 逐文件核对 6 个存储文件和 2 个解析产物的 SHA256。抽查一份原件下载返回 HTTP 200，摘要与备份一致。全文检索和传入预计算向量的检索分别返回 5 条命中。 |
| 生产原路径 | 旧扩展库设置只读曾返回 `Access denied`。结项时复核该文件仍为可写属性，内容摘要与只读归档一致。 |

演练使用的是 P6 切换前的恢复点。生产回切及切换后真实增量拆回未在本轮执行。SQLite 和桌面验收的退出码均为 0，机器记录见 `tmp/p7-20261129/evidence.json` 和 `tmp/p7-20261129/desktop-restore-evidence.json`。归档目录保留 `SHA256SUMS.txt`，备份和归档留在本机。

## 兼容代码核验

- `extensions/store/native_view.go` 的跨库 `ATTACH` 仍用于 Separate 模式的文档列表、附件清理和检索授权。`extensions/store/merge_desktop.go` 的另一处 `ATTACH` 仍用于双库升级。当前 Windows Shared 读取走同库分支。
- 标签投影的生产者和消费者仍由 Host 接线，原生标签筛选和治理健康仍有相关依赖。旧库 Outbox 保存 7 条已完成的 `family_tag` 和 86 条 `dead` 的 `tag_projection`。历史标签 ID、投影事件和失败记录仍保留。 [标签消费者证据](tag-projection-consumer-inventory.md)

本机旧库归档和恢复交付已结项。生产原路径只读属性转运维处理，标签投影退役继续由 P2 跟踪，Separate 兼容代码的整体清理按冻结方案另行评审。
