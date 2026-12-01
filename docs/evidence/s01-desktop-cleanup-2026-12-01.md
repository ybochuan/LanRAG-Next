# S-01 工作台清理队列桌面验收（2026-12-01）

## 背景

S-01 的源码与隔离回归此前已完成，剩余门槛是桌面端实际交互：在安装版桌面上验证「待清理」队列的打开、批量延期（Hold）、到期确认清理，并核对界面结果与扩展账本、Host API 一致。本轮使用隔离 profile，不读写用户真实文档。

## 环境

- Windows 桌面 1920×1200，系统缩放 150%（DPI 144）。
- 安装版：`D:\LanRAG Lite\LanRAG Lite.exe`，`resources/REVISION` = `b6a81da6e27136b97460aff9e986cea848d4d4d1`（42 字节）。四个二进制与 Web `index.html` 的 SHA256 已记录在 `docs/evidence/r01-release-candidate-2026-12-01.md` §5.2/§5.3。
- 隔离 profile：`tmp/s01/profile`，数据库 `LocalAppData/LanRAG Lite/shared-storage/weknora.db` 26,431,488 字节，从 Q-01 的 1k profile 复制（该 profile 含 1,204 个主文档与 152 个附件）；`agentrag-desktop.json` 471 字节、`jwt.key` 43 字节。
- 启动命令：

```
powershell -NoProfile -ExecutionPolicy Bypass -File "D:/LanRAG-Next/tmp/q01/launch.ps1" -Root "D:\LanRAG-Next\tmp\s01\profile"
```

  `launch.ps1` 将 `LOCALAPPDATA`/`APPDATA` 重定向到隔离根后再 `Start-Process` 启动 launcher，等待 15 秒供 Core/Host 就绪。
- UI 输入：`tmp/s01/click2.ps1`，先调用 `SetProcessDPIAware()`，再 `ShowWindow`/`SetForegroundWindow`，以 `SetCursorPos` 加 `mouse_event` 完成点击并截图。WebView2 不向 UIA 暴露内容，本轮不依赖 UIA 或 CDP。

## 夹具

`tmp/s01/seed-cleanup.py` 向隔离库插入 5 个原生文档、5 个 cleanup task 与 5 条 annotation，写入时间 `2026-12-01T15:43:11.096781Z`：

| 文档 | 初始任务状态 | 界面初始显示 |
| --- | --- | --- |
| 2024年度费用报销管理办法 | `pending_cleanup` | 可清理 |
| 采购合同模板（旧版） | `pending_cleanup` | 可清理 |
| 项目验收资料归档 | `held` | 延期清理 |
| 供应商准入材料 | `failed` | 清理失败 |
| 内部会议纪要草稿 | `pending_cleanup`（保留期内） | 记录保留中 |

为验证真实到期确认，`tmp/s01/add-cleanup.py` 另插入临时文档 `66666666-6666-4666-8666-666666666666`（标题「新增测试文档（到期确认）」）及 task；`tmp/s01/due-extra.py` 将其 `native_deleted_at` 置为 45 天前、`cleanup_due_at` 置为 15 天前、状态置 `awaiting_confirmation`，刷新后显示「可清理」。

隔离 profile 的基线数据：`knowledges` 1,401 行（其中 45 行 `deleted_at` 非空）、`ext_schema_migrations` 42 行、`ext_cleanup_tasks` 16 行（11 cleaned / 4 held / 1 pending_cleanup，含 S-01 夹具创建的 6 行）。

## 方法

1. 启动安装版并打开「文档工作台」→「待清理」。
2. 点击一条「清理扩展记录」打开二次确认弹层，检查文案后取消。
3. 点击表头全选复选框，执行「批量延期 90 天」，核对提示、行状态、保留时间和页签角标。
4. 刷新列表，对临时到期文档执行「清理扩展记录」并确认「确定」，核对行消失与角标清零。
5. 通过 Host `business_cleanup_list` API 与 SQLite 直读（`tmp/s01/verify.py`）核对任务状态、修订号与审计记录。
6. 在 WSL 运行 `cleanup`、`management` 定向回归。

## 结果

### 1. 待清理页与确认弹层

- `cleanup-open2.png`：页签显示「待清理 3」，5 行分别显示「可清理」「可清理」「延期清理」「清理失败」「记录保留中」，行内操作有「延期清理 90 天」「清理扩展记录」和「重试清理」。
- `cleanup-confirm-pop.png`：点击第二行「清理扩展记录」打开确认弹层，文案为「清理此记录的扩展治理数据？原始文件已无法恢复。」，操作为「取消」「确定」；本轮点击「取消」返回列表。

### 2. 批量 Hold

- `cleanup-select-all.png`：点击表头复选框后选中 3 条可操作记录，底部批量栏显示「已选 3 条 / 批量延期 90 天 / 批量清理扩展记录 / 取消选择」。
- `cleanup-batch-held.png`：点击「批量延期 90 天」后 toast 为「已延期 3 条扩展记录。」；前四行均变为「延期清理」，保留至 `2027/3/1 23:49:36`；第五行继续保持「记录保留中」，页签「待清理」角标消失。
- 数据库核对：doc1、doc2、doc4 为 `held`/revision 3，doc3 为 `held`/revision 1，doc5 为 `pending_cleanup`/revision 1；`ext_cleanup_audit` 新增 3 条 `hold`，actor 为 `1:5ea2ead2-1c52-476f-b2dc-e9c12ad676ce`，`detail_json` 为 `{"days":90,"reason":"用户批量延期"}`。

### 3. 到期确认清理

- `cleanup-refreshed2.png`：刷新后临时行显示「可清理」。
- `cleanup-confirm-fresh.png`：点击该行「清理扩展记录」打开确认弹层。
- `cleanup-confirmed2.png`：点击「确定」后临时行消失，页签角标保持清零，其余 5 行状态不变；toast/列表反映清理完成。
- 数据库核对：doc6 为 `cleaned`/revision 2，`cleaned_at` = `2026-12-01T15:51:49.0741017Z`；`ext_cleanup_audit` 新增 1 条 `cleaned`，`detail_json` 为 `{"cleaned_at":"2026-12-01T15:51:49.0741017Z","operation_id":"cleanup-66666666-6666-4666-8666-666666666666-1"}`。

### 4. Host API 与账本复核

- `business_cleanup_list` 返回 `total=5`、`actionable=0`、`counts={cleaned:1, held:4, pending_cleanup:1}`；5 条 task 均为 `held`/`pending` 且 `can_confirm=false`。
- `ext_cleanup_tasks` 共 16 行（11 cleaned / 4 held / 1 pending_cleanup）；5 个 S-01 夹具文档在 `ext_lifecycle_current` 均有对应行，说明批量 Hold 与确认清理同时更新任务与生命周期投影。
- `knowledges` 仍为 1,401 行，原生文档与向量索引未被清理动作删除；清理只作用于扩展投影。

### 5. 定向回归

```
cd /mnt/d/LanRAG-Next/extensions && PATH=/usr/local/go/bin:$PATH GOWORK=off \
  go test -mod=readonly ./cleanup ./management -count=1 -v
```

退出 0：

| 包 | 耗时 | 结果 |
| --- | --- | --- |
| `cleanup` | 0.687s | ok；`TestConfirmCannotOverrideConcurrentHold`、`TestSweepCreatesTaskAndDetectsDeletion`、`TestHoldAndConfirmCleanExtensionProjections`、`TestEffectiveQueueStatusFiltersCountsAndPaginates`、`TestShortHoldCannotAdvanceCleanupAndFailureCanRetry`、`TestConfirmNowHonorsRetentionDeadline`、`TestConfirmNowRemovesDependentRowsBeforeParentProjections`、`TestCleanupPreservesPublishedRevisionAndCrossKBSupplement` 全部 PASS |
| `management` | 1.964s | ok；含 `TestCleanupManagementActions` 等全部 PASS |

## 证据文件

| 文件 | 字节 | SHA256 |
| --- | ---: | --- |
| `tmp/s01/workbench.png` | 166,547 | `d34912970cac0e6bb1954990590be61c17415a64fc9cfee622c4fc860f6fa40d` |
| `tmp/s01/cleanup-open2.png` | 147,093 | `c8dec36064d31876892493f02b05e6358ca1af371d6b443328873a8492726d47` |
| `tmp/s01/cleanup-confirm-pop.png` | 153,244 | `f344d5d1255542cb53bf04f9a7f36240ade5d47ff091455eda5212746730fa33` |
| `tmp/s01/cleanup-select-all.png` | 154,417 | `c9acdda330fc696c2bd849d5c0003794f5cefda67c079f18503aa827867202db` |
| `tmp/s01/cleanup-batch-held.png` | 139,387 | `aa776262183b3ccd0a697837f19f42e2392aef8d53901c089d2597e60d5bc096` |
| `tmp/s01/cleanup-refreshed2.png` | 146,492 | `971eb7e357d4e66b935fdf8e17ec6b94a4f51f7a920d12a11c003469f89ba9fb` |
| `tmp/s01/cleanup-confirm-fresh.png` | 154,777 | `f3d0ada7a29e4a13ff9d8014afdfff95ecfd37e450b269eb7fd230ab86e45518` |
| `tmp/s01/cleanup-confirmed2.png` | 137,849 | `83602a217757f39838e816cf748c56e4447de3a085bc9d6a0efe94d65ff88646` |

辅助脚本 `tmp/s01/{seed-cleanup.py,add-cleanup.py,due-extra.py,verify.py,click2.ps1}` 为临时夹具与操作脚本，不属于交付物。

## 限制

- WebView2 不暴露 UIA/CDP，本轮通过 DPI 感知的鼠标坐标与窗口截图验收；点击位置以窗口相对坐标校准，未做可访问性树级断言。
- 隔离 profile 来自 Q-01 的 1k 夹具，不是用户真实 profile；夹具中存在既有软删除文档与清理任务，因此计数只用于验证本轮状态变化，不代表产品指标。
- 本轮只验证桌面「待清理」队列的 Hold 与到期确认；清理不删除原生文档、原件或向量索引的既有边界不变。
- S-01 的 Separate 双文件之间仍无原子事务，此限制沿用既有记录，本轮未改变。
- 本轮使用安装版 `b6a81da6e`，未重新构建前端或改源码。
