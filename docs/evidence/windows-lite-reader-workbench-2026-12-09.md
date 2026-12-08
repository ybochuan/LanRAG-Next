# Windows Lite 阅读中心与文档工作台 UI 整改（2026-12-09）

分支 `sync/v0.9.1`；起点 HEAD `50d2013a90b168f06c0202d527868e5c9e712512`（`batch6-180-g50d2013a9`）。本轮只改 `frontend/`，未改 Core、Host、数据库或问答 UI，未恢复关系图。记录时改动尚未提交（13 个已跟踪修改 + 3 个未跟踪文件）。

## 源码

| 编号 | 文件 | 改动 |
|---|---|---|
| READ-UI-01 | `frontend/src/views/document-reader/readerLayout.ts`（新增）、`DocumentReaderView.vue` | 按正文可用宽度决定并排或单栏：`available = pageWidth - (panel ? 396 : 0)`；首次进入阈值 940，已处于窄布局时用 980 才恢复，边界不来回切。宽度由 `ResizeObserver` 观察阅读器根节点，侧栏开关触发同一判定。宽窗保留 `PanelResizeHandle` 拖拽比例。 |
| READ-UI-02 | `DocumentReaderView.vue`、六个 locale | 侧栏加 `.reader-panel-owner` 标题，显示 `A · 文件名`，`aria-label` 用 `reader.panelOwner`，关闭按钮用 `reader.closePanel`；A/B 单选加 `title` 与 `.reader-sr-only` 全名。历史、附件、关联仍只读 A 侧 `left`。 |
| READ-UI-03 | `DocumentReaderView.vue`、locale | 32 px 眼睛图标改为带文字的 `<t-button theme="primary">`「打开」（`reader.open`）；「加入对照」保持次级；搜索框、知识库、文件选择器统一 32 px 控件；长文件名在选中项和标签上省略并可查看全名；窄窗按组换行。 |
| READ-UI-04 | `frontend/src/components/PanelResizeHandle.vue`、`panelResizeHandle.test.ts`（新增） | 保留项目动效变量；`prefers-reduced-motion: reduce` 下取消 grip 过渡；保留 hover、键盘焦点、左右键、40–60 比例边界与拖拽结束后的鼠标样式恢复，失焦清理拖拽状态。 |
| WB-UI-01 | `frontend/src/views/lifecycle/LifecycleView.vue` | 选库、权限标签、跳原生库按组换行（`.scope-field` / `.scope-bar`），控件高度、圆角、间距对齐原生知识库工具栏；刷新保持次级；业务动作入口不变。 |
| WB-UI-02 | `WorkbenchTagFilters.vue`、`LifecycleView.vue`、locale | 组合标签区标题与筛选对齐，允许自然换行、不设固定高度；长说明收进可聚焦的帮助按钮与 `t-popup`（`workbench.list.tagFilterHelp`）；未应用修改显示 `workbench.list.tagFilterPending` 标记；超过 50 个条件用 `t-alert` 提示；已生效条件与清空入口保留。 |
| 阅读会话 | `frontend/src/stores/documentReader.ts` | `name()` 改为先查后 upsert，未访问过的 B 文档也能写入标题（此前标签回退显示文档 id）。 |

## 自动化

| 命令（`frontend/`） | 退出码 | 结果 |
|---|---|---|
| `npx tsx --test src/views/document-reader/readerEvidence.test.ts src/views/document-reader/readerLayout.test.ts src/components/panelResizeHandle.test.ts src/views/lifecycle/component.test.ts` | 0 | 83 通过，0 失败 |
| `npm run type-check` | 0 | vue-tsc 无错误 |
| `npm run check-i18n` | 0 | 16 项通过，0 失败 |
| `EDITION=lite npm run build -- --outDir ../tmp/reader-workbench-20261209/web` | 0 | 44.28 s；`index.html` SHA-256 `e26233e943f9b8688915f26b88cd150e0cba70389a9d923b24da1b4982e8867e` |

## Windows 隔离候选

候选目录 `tmp/reader-workbench-20261209/candidate`：由 `tmp/lineage-retirement-20261208/portable-final` 复制，`resources/web` 换成本轮 Lite 构建并在 `config.js` 追加 `LANRAG_LITE_PRODUCT: true`；Core 复用 `tmp/revision-impact-20261208/LanRAG Desktop.exe`（未重建）；`extension-host.exe` 取自 `portable-final`（Go 源码本轮未变）；`REVISION` 写 Core 实际构建提交 `9956d0048d2ed281603d8144d296948ad1215122`，不标当前 HEAD。验收库为安装版样本库的只读副本，主库与安装目录未写入。

Chrome（headless）通过 CDP 驱动，断言 DOM、尺寸、键盘与请求窗口；结果文件 `tmp/reader-workbench-20261209/ui-results.json`，39 项 checks 全为 `true`。

| 视口（CSS px） | 侧栏 | 正文实宽 | 布局 | 横向溢出 |
|---|---|---|---|---|
| 1366 | 关 | 1042 | 并排 | 否 |
| 1366 | 开 | 1042 | 单栏 A/B（available 646） | 否 |
| 1280 | 关 | 956 | 单栏（980 恢复阈值内） | 否 |
| 1280 | 开 | 956 | 单栏 | 否 |
| 1120 | 关 / 开 | 796 | 单栏 | 否 |
| 911 | 关 / 开 | 587 | 单栏 | 否 |

| 检查 | 结果 |
|---|---|
| 阈值回滞（start 679） | 1100/1200/1300 保持单栏，1400 恢复并排（`released_at=1400`），两次采样不抖动 |
| 窄窗 A/B | 只显示一侧；切换后两个 pane 仍挂载；固定版本 `v-A` 与治理文本在切换、缩放后保留 |
| 侧栏归属 | `.reader-panel-owner` 与区域 `aria-label` 均指向 A；切到 B 不发 B 的 lifecycle 详情请求，历史/附件不改查 B |
| 键盘与动效 | 分隔条可聚焦，ArrowRight 改变比例；blur 清除拖拽状态；`prefers-reduced-motion` 下 grip 过渡为 0 s |
| 长标题 | 单选 `title` 与标签省略均含完整文件名 |
| 工作台 | 1366/1024 无横向溢出；控件高 32；1024 下筛选条换行到 72；帮助按钮有可访问名并可打开弹层；未应用修改出现标记，清空后消失 |
| 标签筛选 | 应用后列表为空（标签未挂文档），清空后恢复；应用/清空过程无异步列表增高 |
| 阅读返回 | 滚到底加载第 2 页，打开 `WB-Sample-37.txt` 详情进阅读器再返回，行、筛选、排序与 `scrollTop` 复原 |
| 原生对照 | `/platform/knowledge-bases/<kb>` 页头 74、控件高 40/28/32/30、无溢出 |
| 英文界面 | Pane A 标识与「Open」按钮文案正确 |

候选哈希：

| 文件 | SHA-256 |
|---|---|
| `LanRAG Desktop.exe`（复用 Core） | `dce42a626d0725d5bfc458c64ff50a9c39ee535f32f7720be614218bbe4903b0` |
| `extension-host.exe` | `fbd88d396733eacb91bac17649575fd196e957764045a6fedc6b3902bb6f63cf` |
| `resources/web/index.html` | `e26233e943f9b8688915f26b88cd150e0cba70389a9d923b24da1b4982e8867e` |
| `resources/web/config.js` | `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c` |

复现：`PYTHONIOENCODING=utf-8 python tmp/reader-workbench-20261209/probe_ui.py`；通过时输出 `PASS: ...` 并写 `ui-results.json`。

## 待验

- 安装版原生 WebView2 未替换、未点验；本轮候选只在 Chrome 中验证。
- 真实 Windows 100% / 150% 系统缩放与原生 WebView2 单列布局未测；浏览器设备倍率模拟不能替代。
- 独立 Web / Docker 部署未验证。
