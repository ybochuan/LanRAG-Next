# 附件待办：批量核对移除状态（2026-12-11）

基线为 `57eb7925d` 顺序应用附件补丁 01–09。附件待办在验证原生主件和附件身份后，原来对每个主件执行一次 SQLite 只读查询，计算所有导入状态；实际只使用当前版本的 `removed`。本轮每组最多读取 128 个主件的已移除指纹。仅待办换用批读，导入、单篇详情、历史和问答逻辑不改。仍按原规则核对租户、库、主件 ID、精确文件哈希、归属及附件哈希，不跨版本隐藏附件。

批读使用当前主件版本映射，复用已有租户／库／主件 SQLite 索引；解绑、移除和同库待删除仍排除。没有新增索引、表、迁移或缓存，也不改第 09 项的原生 HTTP 分页和扫描总范围。保持排序和 500 项截断规则。

## 验证

- SQLite 夹具对照旧的逐主件实现：覆盖解绑、旧版本删除、同库待删除、不同租户和不同库，以及两主件拥有相同附件指纹。
- Host 待办夹具包含 130 个主件和 130 个附件，跨越 128 条边界；首尾各排除一个解绑附件，其余恰好 128 条，文档 ID、排序和计数正确。
- SQLite `EXPLAIN QUERY PLAN` 显示按租户、库、主件使用现有链接索引，待删除记录使用其主键索引。本机测量是状态查询局部基线，不是整页或 Windows 实机 P95。

512 个主件（256 个有移除记录），同一临时 SQLite 数据库、40 次/轮，测 3 轮：逐主件 **512 次查询，17.51–20.02 ms/op**；分批 **4 次查询，1.42–1.58 ms/op**，两者均核对出同样的 256 个移除项。此处不计原生 HTTP、其他待办查询或 UI。

在 `extensions/` 复跑：

```powershell
go test -mod=readonly ./store ./attachmentworkbench -run 'TestAttachmentRemovalFingerprints|TestTasks' -count=1 -v
go test -mod=readonly ./store -run '^$' -bench '^BenchmarkAttachmentRemovalRead$' -benchtime=40x -count=3 -benchmem
```

Windows Lite / Shared 待验：同一测试库、同一 Host 基线与候选，覆盖多主件、历史版本、解绑与待删除，确认列表结果一致并单独记录 Overview 与附件待办的端到端耗时。
