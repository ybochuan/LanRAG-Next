# LanRAG Lite 单托盘 · 首批验收与回滚

**2026-12-12｜Windows x64｜已接入项目源码，未构建本轮正式安装包、未部署。**

分支 `sync/v0.9.1`，接入基线 `11f0a308cb6aa40e4dc4d6e15c96c59518ebffb4`。参见 [单托盘设计](../design/LanRAG-Lite-Windows-Tray-v1.0.md)。本次只核对首批代码及测试，不把安装版问答等其他任务的结果计入托盘验收。

## 现在有什么

- 仅 Windows Lite 安装模式启用，由原有 Desktop 进程维护一个系统托盘图标，不再启动助手进程。最小化行为不变。托盘可能在 Windows 的折叠区。
- 点 × 或 Alt+F4 时，首次用系统对话框明确说明「是：后台运行」「否：退出」「取消：保持原样」。是、否会记住，取消不写入。右击托盘能改回询问、后台运行或退出前确认。首版用原生系统按钮，不含独立的“记住”复选框或 Web 设置项。
- 隐藏只操作原有 Wails 窗口，不换路由、不重载、不主动打断问答、不改变模型或释放显存。点击托盘、键盘激活、再次双击正常快捷方式均请求显示原窗口。Windows 的前台抢占限制可能让窗口只恢复到任务栏。
- 托盘退出、应用菜单退出和已选择的退出行为走确认与原有 Wails 停机流程，仅首次选择“否”时不重复询问。程序不知道全部在途工作，因此不把状态未知当作空闲。退出可能中断任务，不声称自动保存或排空。
- 注册失败不隐藏，后台丢失入口时恢复窗口。处理 Explorer 的 TaskbarCreated 广播，立即重建，失败再按 1、2、4、8 秒尝试。空闲时阻塞等待系统事件，不新增轮询。
- 原有 desktop.lock 仍是唯一实例锁。只在普通无参数启动且锁确实由他人占用时请求唤醒。使用会话限定、按 SID 和 profile 区分的自动复位 Windows 事件；保护 DACL、核对所有者。事件没有参数，只允许唤醒，不传令牌，不新增端口。迁移参数不能冒充成功唤醒。
- 新 NSIS 在写入或删除程序前检查 profile 锁和本安装主程序/辅助程序占用。维护标记采用独占、关闭即删除的临时文件，位于 profile 外；Desktop 也在取锁后复核。忙时建议从托盘退出后重试，静默模式预期以非零码拒绝。旧安装器不具备此保护。
- 测试夹具显式禁用托盘，保留以前 WM_CLOSE 后等待进程结束的契约。业务数据库、Host、Core 检索、问答、模型控制逻辑、日用配置和登录自启均未改。第二阶段的模型状态、模型页跳转、后台页面刷新节流和可选自启不在本批；桌宠和 Quick 不接入。

## 实际改动与接入

| 文件 | 职责 |
| --- | --- |
| `cmd/desktop/{app.go,main.go,installed.go,installed_windows.go}` | 在取得 profile 独占锁后准备唤醒事件，Wails 启动托盘、普通关闭分流、显示原窗口；复用既有退出顺序 |
| `cmd/desktop/internal/tray/` | 关闭策略、偏好文件、同用户唤醒事件、Win32 消息循环、通知区图标、菜单及测试 |
| `cmd/desktop/installed_tray_windows_test.go` | 以临时资料目录测试第二次启动、迁移及安装维护互斥 |
| `deploy/windows-lite.nsi` | 升级／卸载前检测占用；忙时重试或取消，静默模式按脚本返回 22，实际行为待验 |
| `extensions/scripts/native_tag_windows_e2e.py` | 仅对原受控夹具进程关闭托盘，不更改日用启动参数 |

原始补丁 SHA-256 为 `BC2C3298F6716F41723F9FDA77333C198CEADDB7929C34F4D4C734A160BD8534`。独立副本导出时 NSIS 与 Python 是 CRLF，主仓这两份源文件实际为 LF；原始补丁的直接预检在这两个文件失败，未写入。逐份对照 HEAD 和独立副本，仅按 LF 重算两处补丁上下文及相应 Git blob ID，适配后补丁 SHA-256 为 `564E0E3CF8DECAB10873504D4D6F6C51EAAACD415545AB37DE526146EF576350`。没有忽略空白强贴、覆盖整文件或改全局 Git 设置。

本批 15 个源码／测试／安装脚本文件（+1169/-16），另有本记录、设计稿及台账。校验 15 个结果与独立副本逐字节一致（两处 CRLF 按 LF 比较），且与适配补丁的目标 blob 全部一致。接入前已有 33 个已跟踪与 32 个未跟踪改动，均不在本批路径；接入后逐一复核 SHA-256，不把并行问答和其他材料算入本批。

## 项目工作树验证

以下均为 Windows 本机执行；Go 使用 `-mod=readonly`，禁用外部模块下载。命名事件与独占锁测试只使用临时对象和临时目录，未启动主程序、安装器或模型。

| 范围 | 结果 |
| --- | --- |
| 适配后 `git apply --check`、`--check --index`、仅工作树应用、`--reverse --check` | 各退出 0；`--index` 仅用于预检，没有暂存 |
| `gofmt -l`（本批 13 个 Go 文件）及 Python 夹具 `ast.parse` | 退出 0；Go 无格式差异 |
| `go test -p=2 -mod=readonly -count=1 -v ./cmd/desktop/internal/tray` | 退出 0，12/12，含关闭、故障回退、偏好、唤醒、消息循环与通知区结构体布局 |
| 安装入口四文件测试（命令见下） | 退出 0，2/2，含普通启动和迁移锁排他、维护标记 |
| `go vet -p=2 -mod=readonly ./cmd/desktop/internal/tray`、`go test -race -p=2 -mod=readonly -count=1 ./cmd/desktop/internal/tray` | 均退出 0 |
| 在 `extensions/` 运行 `python -B scripts/check_module_boundary.py` | 受限环境首次 `go list` 超过 60 秒，普通用户离线复跑退出 0，335 项依赖；store 25/25、原生 API 客户端 14 |
| `git diff --check`、`python -B extensions/scripts/status_doc.py --check` | 均退出 0；未改写生成的状态页 |

安装入口测试按 Windows Lite 构建方式准备 CGO、MinGW 和匹配当前 go-sqlite3 的 sqlite3.h，再运行：

```powershell
go test -p=2 -mod=readonly -tags 'desktop,sqlite_fts5,production' -count=1 -v cmd/desktop/installed.go cmd/desktop/installed_windows.go cmd/desktop/storage_windows.go cmd/desktop/installed_tray_windows_test.go
```

**单列此前独立副本验证：** 相同首批源码在 Windows Go 1.27.0 上完成托盘包编译、消息循环单项重复 10 次、带原图标资源及生产标签的 Desktop 编译链接；NSIS 仅以占位资源通过脚本编译。没有启动这些产物。受限环境复开仅授予当前用户的事件、NSIS 编译器 DLL 重定位曾失败，普通用户下复跑通过，未降低事件访问限制。

**本轮范围外：** 没有在含其他任务的工作树重新构建完整 Desktop、前端或正式 NSIS，没有跑全仓测试、日用升级或原生界面点验。下一次正式打包使用 `scripts/build-windows-lite.ps1` 和明确的源码版本，带入安装资源与图标；不能将独立编译的 Desktop 或占位包用作正式程序。

## 未验的原生操作

1. 通过 `LanRAG Lite.exe` 打开，确认只有一个托盘图标；最小化仍保留任务栏。第一次点 × 取消后仍显示，选择后台后窗口和任务栏按钮隐藏。
2. 保留输入草稿、阅读位置或对照页；有正在生成的测试回答时隐藏。用托盘、快捷方式及键盘恢复，核对仍是同一原窗口、同一进程，回答不中途重启，模型状态不改变。分别试低/高 DPI 与已有弹窗。
3. 在可控环境验证 Explorer 恢复后不重复图标，无法注册时不会藏起窗口。连点快捷方式、冷启动重入和退出期间重入不产生第二套 Core/Host；不同会话不得唤醒。不要为此重启用户日用 Explorer。
4. 改关闭偏好、重新启动核对持久化。右击退出先取消再确认；核对原有 supervisor、Host 和 Core 退出，profile 锁释放，托盘不复活。不按端口或进程名清理其他程序。
5. 在专用测试安装验证前台/后台运行时升级和卸载均拒绝，静默结果非零、文件未写；真正退出后再升级。检查系统注销及取消注销。未做这些步骤前，不能把编译通过写成安装版验收通过。

## 回滚

- 源码回退仅针对单托盘：若这些文件仍未暂存、未追加编辑且保留了上述 SHA-256 匹配的 LF 适配补丁，先对它执行 `git -c core.autocrlf=false apply --reverse --check <LF补丁>`，人工确认只撤 15 个文件后再去掉 `--check`；设计、验收及台账独立核对。若有其他编辑就停下，不重置工作树。后续若已独立提交，优先按该笔提交回退，不撤并行任务。
- 使用中需要临时回到旧行为：先从托盘明确退出，确认原进程和锁已结束。只对下一次启动的进程临时设置 `LANRAG_DISABLE_TRAY=1`，经原启动器启动；不写系统环境、注册表或 .env。
- 真正切回旧版本前，保存旧包、安装目录与停机后的一致 profile 备份。退出后按原流程恢复配套程序，核对 REVISION、启动器、Core、Host、Bridge、库数量与设置。本批没有数据库迁移，不用恢复覆盖后来正常写入的业务数据。
