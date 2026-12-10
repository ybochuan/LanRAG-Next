# Windows Lite 六项界面更新原位升级记录

2026-12-10 在 Windows 本机从 `a02a343cb2de2ed935bc8393a084b4593d44caf5` 原位升级至 `b731e0dc762af692ad7032302712fb941494155b`。产品版本为 `0.9.0 Lite`。实际安装位置为 `%LOCALAPPDATA%\Programs\LanRAG Lite`，沿用 `%LOCALAPPDATA%\LanRAG Lite` profile。

## 源码与安装包

- `sync/v0.9.1` 从 `1601fe76987ab80eeebff7b2a52fb4d50d4a30cc` 接续。11 个提交文件涵盖侧栏图标和阅读中心选中态、工作台列、阅读中心直接来源提示、阅读中心页首、桌面图标比例及新增模型实例表单，包含配套测试。`deploy/windows-lite-icon_windows_amd64.syso` 是仓库跟踪并由正式构建使用的资源。`git diff --cached --check` 和提交均退出 `0`。
- 从干净的本地提交运行 `scripts/build-windows-lite.ps1`。使用缓存的 llama.cpp `b12431` ZIP，向本机 NSIS 传入 `-INPUTCHARSET UTF8`。正式构建退出 `0`，payload 的 `resources/SOURCE_STATUS` 为空，解出安装器内的 `resources/REVISION` 与提交一致。
- 安装包位于 `tmp/ui-six-release-20261210/LanRAG-Lite-windows-amd64-setup.exe`，大小为 218,882,359 字节，SHA-256 为 `523D2996BD63170F0EF21522BCB748FDD585EAD0F0BDFA36CD8DF69F9A110625`。本轮为本机安装，Git 提交未推送，安装包未发布。

## 原位升级和本机服务实测

- 关闭旧版前确认模型监管器没有托管运行中的实例。正常退出后复制整个程序目录和 profile，Robocopy 两次均退出 `1`，表示完成文件复制。源目录与副本的 4,920 个程序文件、1,095 个 profile 文件逐项比较大小与 SHA-256。旧版安装包已复制并复验 SHA-256 `B36488E4B8A7F247662B96B64BC4E55A3F7CD64B7487E58C789B23F0035B815C`。
- 第一次升级前置核验在安装器执行前停止。SQLite 只读完整性检查后，profile 摘要与最初登记的摘要不同。重新计算后，实际 profile 与备份的逐文件哈希、文件数及大小一致。前后摘要均保留在本机 `manifest.json`，使用重新验证的摘要通过升级门禁。
- 正式安装器以 `/S` 原位升级，退出 `0`。安装后的四个 EXE、`resources/REVISION`、Web 首页与 `config.js` 的七份文件哈希与 payload 一致。安装器执行期间 profile 逐文件一致，未执行卸载或数据清理。
- 从安装目录的 `LanRAG Lite.exe` 启动，四个组件均在运行。Core `/health` 返回 `200`，Host `/bridge/healthz` 返回 `ok`，`/readyz` 返回 `200`。Core 实际提供的首页与安装文件一致。启动后数据库 `quick_check=ok`，12 个知识库、70 条文档记录和持久设置文件摘要与停机基线一致。未从模型表单发出提交或启停请求。
- 回滚点位于 `tmp/ui-six-preupgrade-20261210`，含 `install/`、`profile/`、`prior-setup.exe` 和 `manifest.json`。本轮未触发回滚。仅需回退程序时，正常关闭四个组件，保留当前程序目录副本，恢复核验过的 `install/`，再复核旧版 `REVISION`、Core 和 Host 就绪及 profile 状态。

## 已有 Edge 证据与静态资源核对

- 上轮合并候选使用只读模拟接口。定向测试 166 项通过，全量 2,846 项通过、3 项跳过，类型检查和构建退出 `0`。本轮提交没有再修改前端逻辑，因此复用该轮测试与浏览器证据。
- Edge 中验证了三项侧栏图标及选中态、工作台附件列在两个断点及滚动时对齐、阅读中心标题样式和提示条件，以及模型表单在 1440、720、640、600 px 的按钮位置、窄窗换行和缺文件禁用。文件选择通过模拟桥接完成。
- ICO 九档为 16、20、24、32、40、48、64、128、256 px。16 px 帧与此前逐字节一致，48 px 帧在 50% 不透明度阈值下的主体为 46×44 px。正式安装器、payload 的两个桌面 EXE、安装后的启动器、桌面 EXE 及卸载器均通过九档资源逐帧比对。
- 桌面和开始菜单的 `LanRAG Lite.lnk` 均指向当前安装的 `LanRAG Lite.exe`，图标取目标默认资源。应用列表对应的 `DisplayIcon` 为同一启动器的图标索引 `0`。常规任务栏固定快捷方式目录未列出匹配名称。没有修改快捷方式、固定项或全局图标缓存。

## 新版原生界面待验

升级并验证服务后，进入新版原生窗口采集时，Computer Use 检测到用户按 Esc 并停止。以下项目保留待验状态。

| 项目 | 新版原生状态 |
| --- | --- |
| 阅读中心 | 页首书本图标和标题样式、直接来源提示隐藏、状态与标签，以及有样本时的继承和历史提示待点验。 |
| 侧栏与工作台 | 三项图标及选中态、展开附件对齐、平台支持的窄窗待点验。 |
| 模型进程管理 | 宽窄窗的按钮位置、原生文件选择和取消、缺文件禁用待点验。 |
| Windows 桌面及 Explorer | 同一显示尺寸下与相邻图标的实际视觉比例待点验。 |
| Windows 开始菜单、任务栏及应用列表 | 新图标在各表面的实际显示待点验。 |
