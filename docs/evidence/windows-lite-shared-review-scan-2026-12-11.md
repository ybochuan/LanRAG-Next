# Windows Lite Shared：复核扫描的授权错误

基线 `57eb7925d`。使用真实 Host 扩展的 Shared SQLite writer、临时 Core WAL 文件和合成数据，在 Linux 复现。不是在用户机器或真实库复现，不能仅凭旧日志断言历史每次告警同因。

## 复现与修复

写入 13 条测试文档标注，复核日期均为 NULL，执行 `Service.Sweep`。修复前，13 次检查均报 `authorization denied: access to sqlite_master.type is prohibited (23)`。NULL 是正常值；每次检查失败是因为在 Shared 写事务中探测可用性表、补充声明表时读取了受限的 SQLite 系统目录。相同的期限核对也用于复核事件发送。

启动已迁移的运行库直接查这两张扩展表，不再从写事务探测 `sqlite_master`；只读旧库的 inbox 仍保留能力探测。Shared 的 writer authorizer 完全不变。日志保留计数键 `review_scan_failed`，只追加固定阶段 `scope`、`candidate_read` 或 `document_check`（未分类为 `unknown`），不输出错误原文、SQL、标注、路径、ID 或凭据。不改频率、重试、生命周期、复核过期判定或通知规则。

## 合成回归

- 13 条 NULL 复核日期扫描成功、无通知意图。同库加一个已过复核日期后，两次扫描仅建立一条通知意图；重复投递只触发一次回调。
- 写连接仍不能读取 `sqlite_master`，未放宽读写范围。错误分类只产生固定文本；已有 metrics 键不变。
- Windows 待验：先换候选 Host 后启动，复核原生启动日志，在验收库用空日期与已逾期样本核对不误发、不重复；若仍报错，按新增固定阶段继续定位，不把其他错误当作已修。

从 `extensions/` 复跑：

```powershell
go test -mod=readonly ./review ./host -run 'TestSharedReview|TestReviewScanFailurePhases|TestReviewFailurePhases' -count=1 -v
```
