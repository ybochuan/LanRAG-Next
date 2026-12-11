# Windows Lite NSIS 安装候选验收（2026-12-11）

## 候选与源码来源

工作树为 `D:/LanRAG-Next`，分支 `sync/v0.9.1`，HEAD `e61fc3bf6b70ce3766cf702ea3b54aec23dfa5c3`，暂存区为空。候选基于 **该 HEAD 加当前工作区**。临时源码快照 `tmp/wle-nsis-20261211/source` 先检出 HEAD，再按原始字节叠加 61 个已跟踪改动及 34 个未跟踪文件。79 项位于源码范围，其中包括未跟踪的 Go、Vue 和测试文件。工作树、快照及清单中 95 个文件的 SHA-256 均已逐项比对。

| 项目 | SHA-256 |
| --- | --- |
| `source-manifest.json`，逐项路径、大小和 SHA-256 | `6f24f95bc7b10d489a5168de2f49fdab663d7beaf00326be5e60d5def3591242` |
| `tracked-working.diff`，相对于 HEAD 的二进制安全差异 | `84198d6fbe69f8a954d3bb324a6a1a78d8b22764354cff67f14a00fa1846e5c4` |
| `payload-hashes.json`，安装包及全部载荷文件的 SHA-256 和大小 | `389b2799152fe654318885093191c8cede430964a61b19015b0280094167216e` |
| 本地 llama.cpp b12431 构建输入 ZIP | `b5fbf87b6e6befec0fdeed9d9a6ed4155622f5fb34d3a886c06562093b50e4b2` |

安装候选为 `tmp/wle-nsis-20261211/nsis-release/LanRAG-Lite-windows-amd64-setup.exe`，大小 **218,933,429 字节**，SHA-256 为 `bce6e6420b824edb78ed5032b7cefac156d5ba22eebae918d4d40a33afd0d6f9`。`7z t` 和解包均退出 `0`，882 个构建载荷文件与归档对应文件的字节数和 SHA-256 一致。解包的 `resources/REVISION` 为该 HEAD，`resources/SOURCE_STATUS` 保存 95 项非干净状态。源码快照、构建、封装和核对产物均位于 `tmp/wle-nsis-20261211`。

| 解包组件 | 字节 | SHA-256 |
| --- | ---: | --- |
| LanRAG Lite.exe | 3,186,176 | `30dde226a884182e22d76d40c60374f8db72e24b99456c4afe5c6939906bf663` |
| LanRAG Desktop.exe | 457,044,973 | `47713c0de034a9a5692b8f9d3bbb5fafba561dc4b32292dfedcce1901c3cc5f6` |
| extension-host.exe | 28,750,336 | `d95e160591eb33b30ee53836aa36502c16412fe3012699de1b0b195a0d36c4e8` |
| model-supervisor.exe | 11,773,440 | `795bf4616268e6c0b2b3fb0a89db4c12b900d777bd09dde3894166b6d14658ad` |
| resources/web/index.html | 4,776 | `ec23f92504a6cc54f3176d525a2ee75bd2b10ab499318326fde424bf366331e0` |
| resources/web/config.js | 635 | `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c` |
| resources/llama-runtime/llama-server.exe | 9,728 | `2f0e924d8297978578fd61e4d97b4fb7f8a78c7542e3bbca99cfb705b464e3a3` |

正式 `scripts/build-windows-lite.ps1` 串行生成 Lite Web、Launcher、Host、Supervisor 和带原生资源的 Desktop。第一轮因沙盒 DNS 无法读取固定版本许可证退出 `1`，日志为 `build.log`。获许可后，正式脚本完成依赖与编译，最后在中文 NSIS 文案处遇到系统默认代码页退出 `1`，日志为 `build-nsis.log`。使用同一 `deploy/windows-lite.nsi`、同一载荷和显式 `makensis /INPUTCHARSET UTF8` 重跑最后一步退出 `0`，日志为 `nsis-utf8.log`。脚本与产品源码保持原样。

## 从候选解包载荷启动的原生验收

从归档解包后的 `LanRAG Lite.exe` 启动。仅给候选进程指定临时 LOCALAPPDATA、APPDATA、用户目录和临时目录，确认 Bridge 端口空闲后启动并核对监听 PID 对应候选路径。Windows Sandbox 不可用，Hyper-V 枚举没有权限，未确认有可安全用于安装验收的交互测试账户。NSIS 会写入当前用户的卸载注册表与快捷方式，因此没有执行安装事务。

| 验收项 | 本轮结果 |
| --- | --- |
| Core、Host、Bridge | 原生 Launcher 启动，Core `/health` HTTP 200，候选 Host `/readyz` 返回 `ready/local`，`/bridge/healthz` 返回 `ok`。原生上传解析完成并进入 Shared 生命周期 `active`。 |
| WebView2 | 原生日志记录 WebView2 环境创建。UIA 从匹配候选 PID 的 `LanRAG Lite` 窗口找到 1 个 `LanRAG` 文档。这轮未用同源 Edge 结果代替原生窗口证据。 |
| Shared 到期复核 | 合成文档先确认无复核提醒，写入测试到期值。首次重启后管理 API 可见 1 条已投递记录；第二次重启后仍为 1 条，提醒 ID、generation 和投递时间一致。对应日志没有 `review_scan_failed`。系统弹窗的可见性未单独验证。 |
| 固定 ID 原件 | 两个同名合成文件通过真实桌面 Core 上传，分别按固定文档 ID 下载，字节与各自源文件一致。临时移走旧原件后旧 ID 返回 HTTP 500 和明确的取文件失败错误，新 ID 仍返回原有新件字节。测试后原件已恢复。真实版本族绑定由定向测试覆盖，原生下载历史界面和缺失原件的界面提示待验。 |
| 流式问答 | 从候选桌面 Core HTTP 走真实问答入口，本机模型夹具返回两个有间隔的答案段；Core SSE 两段间隔 399.6 ms，终态成功，耗时 528.8 ms。真实模型及 WebView2 中的流式呈现待验。 |
| MCP 三题 | 本轮无可用的本机真实测试模型，保留现行、历史、关联／附件三题待验。 |

增强后的启动及复核探针、SSE 与原件字节探针各退出 `0`，Launcher 通过候选窗口关闭并退出 `0`。两个早期探针分别因直接调用受保护的桌面自动登录接口、将 `resource://` 句柄误作磁盘路径而退出 `1`。前者 Core 正确返回 401，后者在失败前已确认 SSE；后续改用临时测试账号正常登录，并按合成字节定位临时原件。日志分别为 `payload-probe.log`、`payload-stream-first.log`、`payload-stream-probe.log`。旧、新原件 SHA-256 分别为 `aa2bbcccf3b6258b3d9636937cc5d48762fbd132e9661b323bdd9dfddadd834f` 和 `f2234341d7b2e900a78896cefdf468e47e3db91565b99b5d1334b02c17097fb7`。

定向 Go 回归均退出 `0`。扩展模块 3 项覆盖 Shared 空日期／到期、失败阶段与固定旧原件比较，桌面 5 项覆盖下载记录未读／已读、旧记录、缺件拒绝打开来源，以及 HTTP 预算保留流式响应。

## 回滚点与实际安装门禁

- 日用安装的 `resources/REVISION` 实读仍是 `b731e0dc762af692ad7032302712fb941494155b`。同版本恢复包 `tmp/ui-six-release-20261210/LanRAG-Lite-windows-amd64-setup.exe` 的 SHA-256 为 `523d2996bd63170f0ef21522bcb748fdd585ead0f0bdfa36cd8df69f9a110625`。归档检查退出 `0`，解出的 REVISION 与当前日用版一致。
- 既有 `tmp/ui-six-preupgrade-20261210` 属于更早的 `a02a343cb2de2ed935bc8393a084b4593d44caf5` 回滚点。旧安装包 SHA-256 为 `b36488e4b8a7f247662b96b64bc4e55a3f7cd64b7487e58c789b23f0035b815c`，归档检查退出 `0`。备份程序和 profile 各自整树摘要均与原清单一致，旧库连同 WAL 复制到新临时目录后的只读 `quick_check` 为 `ok`。既有备份保持原样。
- 后续若获准原位升级，先正常退出并验证 Core／Host 均已结束，为当前 `b731e0dc7` 单独建立程序与 profile 回滚点，按清单校验后安装本候选。失败时先恢复当前版本的程序并核对 REVISION。只有升级已改变数据或程序回退后确需恢复时，才用这次升级前的同版本 profile。已存在的更早 profile 只用于其对应发行版。
- 本轮未替换或停启日用安装，未修改日用注册表、快捷方式、真实 profile 或主库，无提交、推送或发布。
