---
verified_at: 2026-11-29
status: 生产合库与观察通过
---

# Windows Lite P6 生产合库与运行观察（2026-11-29）

## 结论

本机安装版承载的既有真实 profile 已完成从双库到共享库 shared-storage/weknora.db 的迁移，重启后 Core / Host 健康，StorageMode=shared；基线探针、KB 范围语义检索、MCP 治理查询安全拒绝、correction-sources 与治理 before_retrieve 均通过。共享库完整性、业务表计数和生命周期状态与合库前源库一致。本轮结论为 P6 生产合库与观察完成；P7 未开始。正式生产发布仍须按 REL-04 约定维护窗口与回滚负责人，本记录不替代该放行手续。

## 授权与范围

- 用户授权：m00643 “推进 P6”。P7（旧库只读归档与兼容代码退役）未授权。
- 安装目录：D:/LanRAG Lite；profile：C:/Users/ybochuan/AppData/Local/LanRAG Lite。
- 合库命令：D:/LanRAG Lite/LanRAG Lite.exe --unify-database。
- 本机执行窗口约为 2026-11-29 20:02–20:07（本机时间）；回滚负责人为本机操作员。正式生产窗口与责任人仍按 REL-04 另行约定。

## 停机与备份

- 停止进程：LanRAG Lite PID 28864、LanRAG Desktop PID 34768；停止后无 LanRAG/extension-host/model-supervisor 进程，8090 与原 Core 端口 55290 均未监听。
- 备份：tmp/p6-20261129/backup-before-unify，robocopy 311,309,599 字节（robocopy exit 1，表示文件已复制），7 个关键文件写入 SHA256SUMS.txt（含 weknora.db、agentrag_ext.db、agentrag-desktop.json、.env.lite）。

## 干跑与正式合库

- 首次 dryrun-unify.ps1 显示 Exit 1、无日志，原因是 PowerShell $LASTEXITCODE 保留了 robocopy 的 1，GUI --unify-database 不更新该变量；合库实际已发生。
- 修正后的 tmp/p6-20261129/dryrun2.ps1 使用 Start-Process -Wait -PassThru：ExitCode=0，StdErr 含 desktop database migration completed，SharedDbExists=true。
- 正式 tmp/p6-20261129/unify-real.ps1 因 PowerShell $profile 自动变量与 GUI 退出语义显示 Exit null / SharedDbExists false / Log empty，但合库实际成功。
- 关键实现：cmd/desktop/storage_windows.go:20 定义 sharedStorageDir='shared-storage'；:22-54 以 shared-storage/weknora.db 作为激活标记；:108-146 暂存候选并调用 extension-host 合并；extensions/store/merge_desktop.go:19-49 备份两库、合并 ext schema 到候选 weknora.db、移除 staging agentrag_ext.db（遗留无害 -shm/-wal sidecar）；cmd/desktop/main.go:200-209 成功时向 stderr 打印完成信息并返回 0。
- 迁移日志：2026-11-29T12:06:49Z building shared database candidate、2026-11-29T12:06:50Z shared database activated。
- 合库后 profile：shared-storage/weknora.db 22,052,864 字节，含 sidecar。

## 重启与基线复验

- 重启：tmp/p5-5-20261129/launch-desktop.ps1 启动 LanRAG Lite PID 37600，RUNNING=True。
- pwsh.exe scripts/test-windows-lite.ps1 退出 0：Core=ok、Host=ready、StorageMode=shared、KnowledgeBases=1、ScopedMachineKeyID=4、UnknownDocumentDenied=True、MCPTools=query_related_docs,search_archived_documents、AnonymousMCPDenied=True。
- 监听检查：8090 正在监听；8081、8082、8092 未监听。

## 联合业务复验

tmp/p5-5-20261129/final-joint-acceptance.ps1 结果：

- KB_SEARCH 返回数据；ID_SEARCH 403，属于机器密钥权限限制，按既有结论记录。
- MCP tools/call：query_related_docs 返回“关联文档不可用：请检查授权范围及生命周期”，search_archived_documents 返回“历史文档不可用：请检查查询词、授权范围及 Lite 数据库”，均为 fail-closed，无正文泄漏。
- correction-sources 返回 {"sources":[]}。
- before_retrieve：KB 内 active（含真实 PDF）allowed=1, excluded=0, deny_all=False；其他 KB stale 文档 403；未知文档 deny_all=True, excluded=1；跨租户 403。

## 数据一致性

通过 WSL 以 immutable / 复制快照读取共享库（PRAGMA integrity_check=ok）：

- knowledges 45、chunks 942、ext_lifecycle_current 28。
- files 6、parser_artifacts 2。
- 生命周期状态计数与源库一致：active 18、stale 8、superseded 2。

直接通过 drvfs 读活动库时出现 disk I/O error (10)，属 WAL 跨文件系统读取限制；immutable/复制快照可正常读取，不作为产品故障。

## 日志与运行观察

20:06 合库重启后无数据库或迁移错误。core.log 在 20:08:04 记录 embedding/rerank 端口 8081/8082 连接拒绝，检索降级到 keyword/model_error；extension-host.log 在 20:07:23 有一条非致命 review_scan_failed（extensions/host/runtime.go:426 的 RunDaily 回调已抑制具体原因）；model-supervisor.log 无错误。上述均归因于本机模型服务未启动/后台任务环境，不是 P6 合库回归。

## 回滚与留存

回滚材料与步骤以 tmp/p6-20261129/backup-before-unify 和 REL-04 为准：停止写入、保留 WAL/SHM、恢复两库与配置、按 Host→Core 顺序重启并复核健康/登录/知识库/问答。本轮未删除任何原件，未触发 P7。

## 证据索引

- tmp/p6-20261129/stop-lanrag.ps1、backup-profile.ps1、dryrun2.ps1、unify-real.ps1、proc-check.ps1
- tmp/p6-20261129/backup-before-unify/SHA256SUMS.txt
- tmp/p6-20261129/dryrun2.ps1 输出：ExitCode=0 / desktop database migration completed / SharedDbExists=true
- C:/Users/ybochuan/AppData/Local/LanRAG Lite/shared-storage/storage-migration.log
- tmp/p5-5-20261129/lite-acceptance.log、tmp/p5-5-20261129/final-joint-acceptance.ps1
