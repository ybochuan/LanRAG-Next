# Windows Lite 正式安装包原位升级与三组验收（2026-12-09）

分支 `sync/v0.9.1`；源码 HEAD `63750b08902d44a789fb7eaff498bbd476587084`（本地领先跟踪分支 15 笔，均属本批修复）。本轮只做更新/验收/最小修复，未提交、未推送、未发布。

## 1. 升级前后

| 项目 | 升级前（安装版实测） | 升级后（最终包实测） |
|---|---|---|
| `resources/REVISION` | `145a93dab35ed216706d0f6cfee85ea91d38e4b7` | `63750b08902d44a789fb7eaff498bbd476587084` |
| 安装目录 | `C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite` | 同左，原位升级，未卸载 |
| 用户 profile | `C:\Users\ybochuan\AppData\Local\LanRAG Lite` | 同左，保留；未勾选清理用户数据 |
| 原知识库 | WB-2026206-acceptance（43 文档）、上门服务治理打标验证（13 文档） | 两库均保留，文档数 43 / 13 |

回滚根：`D:\LanRAG-Next\tmp\prewupgrade-20261209-225922`。其中 `install\` 为升级前安装目录全量副本（1.9 G，四个 exe 哈希与升级前实测一致），`profile\` 为升级前 profile 全量副本（约 140 M，含 `weknora.db`、WAL、配置）；库经 `PRAGMA quick_check` 校验为 `ok`（187 表，93 个 `ext_` 表）。

升级前组件 SHA-256（实测）：`LanRAG Lite.exe` `8394d79b88b65ebe822b00496806665d523eb2ca72b6358be99523e179807721`；`LanRAG Desktop.exe` `e80b178229640bb5a88b559f7da77de9818e9d4e4e222ccd27ed424e846f25a9`；`extension-host.exe` `26043f726c981f17d5469ad4ab7abed18a8b1851b1804c6c0757457ba458ab38`；`model-supervisor.exe` `cef488058e33b88a790d82ca464957448a752295a9ff64c37e6afd417be80873`；`resources/web/index.html` `923ad0d30ee83eb0c9942de9b1a6d875bd7269dceefb328cfd0bffef35404482`；`resources/web/config.js` `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c`。

## 2. 本批源码修复

首次按 HEAD 构建并原位升级后，实测清理表窄窗（720/600/560 CSS px）存在真实布局缺陷：base 的 6 列 `grid-template-columns: 40px 0px 160px 170px 100px 260px`（文档列 `1fr` 被压成 0）覆盖了文件前部的窄屏 `@container` 规则，`.cleanup-compact-reason` 被压成 10px 宽、逐字竖排，整行高 515px。

最小修复：

- `frontend/src/views/lifecycle/LifecycleView.vue`：在 `<style>` 末尾追加 `@container (max-width: 720px)` 覆盖块，表头与行统一 `40px minmax(0, 1fr) 200px`；隐藏 `.cleanup-deleted/.cleanup-retained/.cleanup-status`；`.cleanup-compact-meta` 改 flex，失败原因 `display:block; flex-basis:100%; overflow-wrap:anywhere`。
- `frontend/src/views/lifecycle/cleanupCompact.test.ts`：新增回归测试，断言末尾窄屏覆盖存在且位于 base grid 声明之后。

验证：`npm test` 4/4 通过；`npm run type-check` 通过；`npm run build` 成功（`✓ built in 1m 4s`，日志 `tmp/acc/build_web.log`）。

## 3. 最终安装包

- 构建目录：`D:\LanRAG-Next\tmp\release-windows-63750b08-03`；包：`LanRAG-Lite-windows-amd64-setup.exe`，217,916,363 字节，SHA-256 `FE830E0FD50E8B049AD7D4CECF47D204C02B5A1B91FE8110E8D6555534E762E0`。
- `resources/REVISION` = `63750b08902d44a789fb7eaff498bbd476587084`；该包实际为「基线 `63750b089` + 当时未提交的修复」。`resources/SOURCE_STATUS` 明确记录 `M frontend/src/views/lifecycle/LifecycleView.vue`、`M frontend/src/views/lifecycle/cleanupCompact.test.ts`（及一张未跟踪证据截图）；产物 `resources/web/assets/LifecycleView-D9Urs6Vj.css` 中实际包含 `@container (max-width:720px)` 覆盖块及 `grid-template-columns:40px minmax(0,1fr) 200px` 规则。**因此不能仅凭提交 SHA `63750b08` 重建出同一包，重建必须同时带上当时工作区未提交的修复。**
- 说明：仓库脚本的 NSIS 末步在本机中文 ACP 环境下因 `deploy/windows-lite.nsi` 第 81 行中文字符报 `Bad text encoding` 中止；使用同一 payload 与同一 nsi、显式 `makensis -INPUTCHARSET UTF8` 生成最终安装包，未改 nsi 内容、未改产品源码快照。

安装后组件 SHA-256（实测，与 payload 完全一致）：

| 文件 | SHA-256 |
|---|---|
| `LanRAG Lite.exe` | `8E8B2B5061BF3902DB8F5154EECE8D87F3E993BA4B84E6D1F390DA7E1980E276` |
| `LanRAG Desktop.exe` | `328E6F62309D6B511178AD6E8E723C919A741D4C8F8EAEF45D51897C6A08EF38` |
| `extension-host.exe` | `61C5368CDE1D6A842993ACB519BF864B8A22234B238F07C380CE6EC60B21B71B` |
| `model-supervisor.exe` | `06CB9E89AB7C55271A5A1504B4E541C6F03FFA8FF1420C486962B2F85B167285` |
| `resources/web/index.html` | `6BD4315630D5FDA15C04C0D5B72C417F761C5ADCDF84BB807984525682688BBE` |
| `resources/web/config.js` | `458BE459B3DA291C395E54D5B46B56DA00B02546F164EEB0201DEB5FB3BD8F52` |

静默 `/S` 原位升级退出码 0。随后从开始菜单快捷方式正常启动：`LanRAG Lite.exe`(6588)、`LanRAG Desktop.exe`(31572) 动态监听 `127.0.0.1:64831`、`extension-host.exe`(39872) 监听 `127.0.0.1:8090`、`model-supervisor.exe`(37280)；`GET /bridge/healthz` 返回 `{"status":"ok"}`。Core 日志出现 `GET /api/v1/knowledge-bases 200`。profile 库只读查询 `quick_check=ok`，`.env.lite` 存在，原两库与文档数保留。主窗口截图：[acc-02-upgraded.png](acc-02-upgraded.png)。

## 4. 三组验收

证据分级：**A=正式安装版实测**；**B=正式安装产物同源前端 + 专用 profile 夹具（Chrome 渲染，非原生 WebView2 窗口）**；**C=调试版自动化**。本轮无 C。

### (a) 文档工作台清理

| 场景 | 级别 | 结果 |
|---|---|---|
| 宽窗清理记录（视口 1280，行宽 1097） | B | `.cleanup-status` 可见失败标签与原因，`.cleanup-compact-reason` `display:none` / 0×0；行 `.is-target=1`；无复选框选中（`checked=0`、`is-selected=false`）；无任何写请求（`mutationRequests=[]`）。从待办跳转只定位、不自动选中、不触发执行。 |
| 窄窗修复后（720 / 600 / 560） | B | grid 为 `40px minmax(0,1fr) 200px` 类三段式；失败原因宽度/高度分别为 113×42、221×28、181×28；`.cleanup-status` 全部 `display:none`；`document.scrollWidth === clientWidth`，无横向溢出；行高 175/109/129，无逐字竖排。截图：[acc-03-cleanup-narrow-600.png](acc-03-cleanup-narrow-600.png) |

说明：安装版日用库 `WB-2026206-acceptance` 上轮无失败清理记录，故按任务允许在专用 profile 用同一正式安装产物验证等价夹具（`ext_cleanup_tasks` 一行 failed，`last_error='business family still references document …'`），未改日用库、未实际执行清理。测试页由 `frontend/dist` 静态服务加 `/api` 反代真实 Core 提供，其 `index.html` SHA-256 与最终安装版 `resources/web/index.html` 完全相同（`6BD431…`），即所测前端字节与正式包一致。

### (b) 文档阅读中心

| 场景 | 级别 | 结果 |
|---|---|---|
| 同一当前文档重复对照深链 | B | `paneCount=1`，无 `reader-panes--compare`，只保留主栏并显示正确正文。 |
| 旧文档对照当前版（旧 txt） | B | `doc=984662e8-05bf-4ceb-b193-3b21222d0ba2`（旧 txt）对 `compare=f3bec13f-73bc-4314-82a1-1e37c70fbf9e`（当前 manual）：2 栏、`compareClass=true`；A 正文 “Fixture REL-20261207 B old. The first edition uses a paper copy.”，B 正文 “# REL-20261207 B new manual / Acceptance sample B, new manual version published after A relates to the old version.”；两栏均无 alert。 |
| 固定旧版对照当前版（同族 manual） | B | `doc=94f24275-81d1-4c58-a119-2652261c6036`（旧 manual，生命周期“已替代”，版本节点 `e7cfa658a39132d3ff2d9ab718eb457d`）对 `compare=f3bec13f-73bc-4314-82a1-1e37c70fbf9e`（当前 manual，“生效中”）：2 栏、`compareClass=true`；两栏 `/api/v1/knowledge/*/preview` 均 HTTP 200；A 正文 “REL-20261207 B old manual / Acceptance sample B, old manual version. This is the original text that A relates to.”，B 正文 “REL-20261207 B new manual / Acceptance sample B, new manual version published after A relates to the old version.”；两栏均无 alert。截图：[acc-06-reader-old-vs-current.png](acc-06-reader-old-vs-current.png)。 |
| Mermaid 键盘焦点 | B | 聚焦预览按钮按 Enter 打开全屏查看器（5 个本地化按钮：zoomIn/zoomOut/reset/download/close）；按 Escape 关闭后 `document.activeElement` 回到原 `BUTTON.preview-mermaid`；再次打开后聚焦关闭按钮按 Enter，焦点仍回同一 trigger。 |
| 显式 pinned version + correction 失败关闭 | B | 深链 `doc=compare=94f24275-81d1-4c58-a119-2652261c6036&version=compareVersion=e7cfa658a39132d3ff2d9ab718eb457d&compareKind=correction`：A 显示“历史版本/无法核对版本的原始内容”，B 显示“找不到该文档的原始文件”；`hasNewManual=false`，未静默换成最新版。 |

说明：固定旧版两正文通过样本使用同族旧版文档（A 栏生命周期“已替代”，其版本节点 `e7cfa658…`）与当前版文档（B 栏“生效中”）对照，两栏预览均 200；显式在 URL 固定 version 且走 correction 记录时，旧原件未归档，左栏按设计 fail-closed、右栏无原始文件，未把“原件不可读”计为对照通过。

### (c) 本地模型进程管理

| 场景 | 级别 | 结果 |
|---|---|---|
| 长模型名/路径/地址/按钮布局（1280 / 720 / 600） | B | 两卡片；`document.scrollWidth === clientWidth`，`issues=[]`；卡片宽 464/402/289；超长模型名与路径换行，按钮不裁切、不横向溢出。截图：[acc-04-supervisor-720.png](acc-04-supervisor-720.png)、[acc-05-supervisor-600.png](acc-05-supervisor-600.png)。 |
| 切换进程时探测结果不串 | B | A probe 延迟 1.2 s 返回 `dim1024/lat11`，B 0.2 s 返回 `dim768/lat22`；结果 A 卡只含 1024 不含 768，B 卡只含 768 不含 1024（`A_has1024=true/A_has768=false/B_has768=true/B_has1024=false`）。 |
| 切换进程时日志不串 | B | A 日志首请求延迟 0.8 s 返回 `ALPHA-LOG-MARKER`，B 0.1 s 返回 `BETA-LOG-MARKER`；切到 B 后日志面板只显示 BETA，重开 A 只显示 ALPHA。 |

说明：为制造迟到响应与切换时序，使用 `page.route('**/extensions/models/**')` 受控夹具（不启动/停止正在使用的真实模型）；页面代码与最终安装版同源。未对真实模型进程做重启时序验收。

## 5. 未验与边界

- 安装版原生 WebView2 无调试入口（go-webview2 覆盖 `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS`，无法开 CDP），三组 DOM/焦点/布局为**同源正式前端 + 专用 profile 夹具（Chrome）**，非原生 WebView2 窗口内部操作；原生窗口只做了启动、组件、健康与原库/设置实测。
- 显式 version-pinned correction 归档正文本轮无样本；文档级固定旧版对照已取得两份正文（见 (b)）。
- 真实模型进程迟到响应/重启时序未做，仅受控 mock。
- 真实 Windows 100%/150% 系统缩放下的窄窗与阅读器布局未测。
