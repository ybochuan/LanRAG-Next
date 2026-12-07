# 文档工作台六项补丁 Windows 验收（2026-12-07）

补丁已应用，安装版运行本轮 Host 和 Lite Web。第 2 页失败提示、同库原生跳转、单样本重解析、按原文件名查询、阅读原文及返回同一行均已实测。阅读返回后原行的垂直位置偏移 102 像素，两次一致，滚动位置未通过。

## 基线与改动范围

- 工作区 `D:\LanRAG-Next`，分支 `sync/v0.9.1`，基线 `58088ad2a8889d686e2fff0674d1aab298921319`，`git describe --tags --always` 为 `batch6-167-g58088ad2a`。应用前的 `git status --short` 和 `git diff --stat` 均无输出。
- 来源为 `C:\Users\ybochuan\Downloads\lanrag-workbench-six-fixes.patch`，SHA-256 `f3e5b68b33e31316828b491caa8f2fac9a9862f1a158f986dd6dbb431a0c55f3`。正向 `git apply --check`、`git apply` 和应用后 `git apply --reverse --check` 均退出 0。补丁 17 个文件，502 行新增、66 行删除。只有补丁、任务记录及本报告进入工作区改动，HEAD 未变化。
- Windows Host 和 Lite Web 分别使用 `scripts/build-windows-lite.ps1` 中的对应参数，以带补丁的工作区构建。候选位于 `tmp/workbench-six-fixes-20261207/`。该目录还保存部署记录、Web 校验清单和脱敏的断言记录。Vite 输出目录为新建目录，构建有循环 chunk 和产物大小提示，退出 0。

## 自动化

| 目录与命令 | 退出码 | 结果 |
| --- | --- | --- |
| `frontend/` 的 `node_modules/.bin/tsx.cmd --test src/views/lifecycle/component.test.ts src/views/lifecycle/GovernanceHealthPanel.test.ts src/api/lifecycleTagFilters.test.ts src/stores/documentReader.test.ts src/views/document-reader/model.test.ts src/views/document-reader/readerEvidence.test.ts` | 0 | 84 通过。覆盖失败状态判别、旧响应隔离、搜索／切库中止、取消无错误、阅读返回筛选和排序、第 3 页及以后首末页重核验与回退、当前文件对照文案。 |
| `frontend/` 的 `npm.cmd run type-check`、`npm.cmd run check-i18n` | 各 0 | 类型检查通过，六语审计 16 通过。 |
| `frontend/` 的 `npm.cmd test` | 0 | 2708 通过、2 跳过、0 失败。测试 PATH 优先 Git for Windows 的 Bash。 |
| `extensions/` 的 `go env GOMOD GOWORK`、`go test -mod=readonly ./management ./cmd/extension-host -count=1` | 各 0 | 独立扩展模块、`GOWORK=off`。管理及 Host 入口测试均通过。包含取消后停止逐条注解读取，以及原文件名与跨范围样本的隔离。 |
| `extensions/` 的 `go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...` | 各 0 | 扩展全量测试和静态检查通过。未提供测试的包由 Go 报为 `[no test files]`。 |
| `extensions/` 的 `python -B scripts/check_module_boundary.py`、`go list -mod=readonly -deps -f '{{.ImportPath}}' ./...`、补丁四个 Go 文件的 `gofmt -l` | 各 0 | 335 个依赖导入通过边界检查，未发现 WeKnora internal 依赖或格式差异。 |
| `extensions/` 的 `go build -mod=readonly -trimpath -ldflags=-H=windowsgui -o D:/LanRAG-Next/tmp/workbench-six-fixes-20261207/extension-host.exe ./cmd/extension-host` | 0 | Windows amd64，`GOWORK=off`，`CGO_ENABLED=0`。 |
| `frontend/` 的 `npm.cmd run build -- --outDir D:/LanRAG-Next/tmp/workbench-six-fixes-20261207/web` | 0 | `EDITION=lite`，`VITE_FRONTEND_COMMIT` 为本轮完整 HEAD。实际构建 Vue 模板与静态资源。 |

本轮执行 Windows 扩展与前端验证。上游 Core 构建和全量测试、Linux race、独立安装器及英文安装界面抽查未执行。

## Windows 部署与回滚

安装目录为 `C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite`。原启动器重新拉起后，Core `/health` 返回 200 `ok`，Host `/readyz` 返回 200 `ready/local`，Bridge `/bridge/healthz` 返回 200 `ok`。确认实际监听进程对应安装目录中的 Core 和 Host。安装 Web 697 个文件逐一核对，并核对 Core 实际返回的首页及配置响应哈希。

| 组件 | 原 SHA-256 | 运行 SHA-256 |
| --- | --- | --- |
| `extension-host.exe` | `a51961a0a7614b470d8b7fa021b37f1dcbcec48fd85f2b659744e09e347362fd` | `26043f726c981f17d5469ad4ab7abed18a8b1851b1804c6c0757457ba458ab38` |
| `resources/web/index.html` | `23a6622f13becdf362e0a70f6877a5a0c2db71b40c650a348f60ec5414cba495` | `d090268e8f5bb3c3a255fae0ce11b0a9d3847a98a70744fd2bd2434abe027a8b` |
| `resources/web/config.js` | `5e9ad03a5e29c1bef90bc7d6ea9fb0e71e69257cfd899fdaae8e7006fe8fab8d` | `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c` |
| `LanRAG Desktop.exe`（含 Core） | `e80b178229640bb5a88b559f7da77de9818e9d4e4e222ccd27ed424e846f25a9` | 同左 |
| `LanRAG Lite.exe`（启动器） | `8394d79b88b65ebe822b00496806665d523eb2ca72b6358be99523e179807721` | 同左 |

- 现有配置缺少 Lite 标志。将其字节完整保留为新文件前缀，只在部署副本末尾追加打包脚本的 `LANRAG_LITE_PRODUCT: true`。用 JavaScript 执行确认布尔值为 `true`，并对照实际 HTTP 配置响应。安装版模型进程管理通过内置入口启动 8081。
- 安装资源全文件 SHA-256 清单为 `tmp/workbench-six-fixes-20261207/installed-web-SHA256SUMS.txt`，清单 SHA-256 为 `222939fab6fd374b8a1325f626d8e1b28ce666084f549e1fd3b19d9916c1cb6e`。
- 回滚目录为 `C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite\workbench-six-fixes-rollback-20261207-184118`。其中 `extension-host.exe`、`web\` 和独立 `config.js` 均已验原哈希。回滚时先正常退出并确认进程停止，将当前 `resources\web` 改名留存，用备份中的 `web\` 与 `extension-host.exe` 恢复安装目录，确认旧 `web\config.js` 与独立副本一致，再用原启动器重开并核对探针和旧哈希。本轮启动正常，未触发回滚。

## Windows 实机结果

活动 profile 为 `%LOCALAPPDATA%\LanRAG Lite`，活动库文件为该目录下的 `weknora.db`。按名称和 ID 确认复用 `WB-2026206-acceptance`（`468bdeb9-67f6-4211-98b6-7919ccde7bda`），共有 39 件。开始时均为 `failed`。实测对象 `WB-Sample-37.txt` 对应 `cdfddc02-bbb8-42ed-99f5-1c3c15b21698`。

| 项目 | Windows 实机证据 | 状态 |
| --- | --- | --- |
| 第 2 页解析失败与原生跳转 | 工作台第 2 页 200，单文档治理详情 404。窗口显示原生库解析失败提示，按提示入口进入同一库并打开该文档。Core 同库读取返回 200。 | 通过 |
| 单样本重解析 | 既有 embedding 8081 的 `/health` 和 `/v1/models` 均 200。原生单文档重解析 POST 只出现一次，返回 200，原 ID 转 `completed`。其余 38 件仍为 `failed`，库内总数仍为 39。8081 在最终检查时仍就绪。 | 通过 |
| 第 2 页阅读往返 | 安装 Host 以标题升序返回 35／4 件，目标在第 2 页第 2 行。安装阅读中心显示原文，原件预览 200。返回后重开同一文档 ID 的抽屉，关闭后原行可见。筛选 `WB-Sample-` 和 `title asc` 保持，Overview 正好 **2 次**，第 1 页与第 2 页各一次，均 200。 | 身份、原行、筛选、排序和请求数通过 |
| 垂直滚动位置 | 同一 1920×1201 安装窗口，以行文本的 OCR 中心点测量。两次均从 `(603, 901)` 返回到 `(603, 1003)`。实机断言的 24 像素容差失败。 | **未通过，偏移 102 像素** |
| 快速搜索与切库 | 快速将搜索由 36 改到 37，最终只看到 37。Core 对 37 返回 200，本次快速输入日志没有发出一个可识别的旧 36 Overview。切至另一现有库的只读 Overview 返回 200，切回测试库后按 37 查询正常，最终界面仍显示对应样本，检查时未见错误提示。 | 最终结果通过。旧响应实际在途取消、乱序覆盖和取消瞬间无弹错只取得自动化证据 |
| Host 停止逐条查询 | 扫描相关时段 Core 和 Host 日志，未见可归因的请求取消或逐条查询停止记录。两个注解取消与降级定向测试通过。 | 自动化通过，Windows 实机待验 |
| 原文件名查询 | 安装 Host 用完整 `WB-Sample-37.txt` 查询，HTTP 200，只命中同一 ID。不存在的文件名查询返回 0 件。39 件样本的标题均等于原文件名，标题不同场景由 Host 定向测试覆盖。 | 现有样本通过；真实标题不同样本待验 |
| 历史替代入口 | 测试库替代记录为 0。定向前端测试断言文案为「对照两份当前文件」，并核对传入的是两份当前文档 ID。 | 自动化通过，Windows 实机待验 |
| 第 3 页及更深页 | 39 件、页大小 35，只有两页。定向测试覆盖首末页重查和顺序回退。 | 自动化通过，Windows 实机待验 |

实机以 Windows 安装窗口键盘操作、界面文字识别、只读 SQLite、HTTP 响应及应用日志互相印证。业务写入只有上述单样本重解析。没有为缺失场景补样本。


## 阅读返回滚动偏移修复（2026-12-07 续验）

继续使用同一个已解析的 `WB-Sample-37.txt`、第 2 页、标题筛选 `WB-Sample-` 和 `title asc`。记录 Windows WebView2 中目标行到同一个 `.document-list-scroll` 顶部的距离。在离开工作台、恢复 `scrollTop` 以及关闭返回的抽屉后分别采样。源样本、解析结果和数据范围均复用上一轮。

| 版本与采样时刻 | 标签筛选条占位（CSS px） | 列表容器高度（CSS px） | `scrollTop`（CSS px） | 目标行距容器顶部（CSS px） |
| --- | ---: | ---: | ---: | ---: |
| 旧版离开前 | 68 | 412 | 1364.67 | 262 |
| 旧版执行恢复后 | 尚未挂载 | 480 | 1296.67 | 330 |
| 旧版关闭抽屉后 | 68 | 412 | 1296.67 | 330 |
| 修复版离开前、执行恢复时和关闭抽屉后 | 68 | 412 | 1364.67 | 262 |

旧版开始恢复时已加载两页 39 行，内容滚动高度一直是 1777 CSS px。异步标签筛选条在恢复赋值之后才进入布局，导致赋值时列表容器偏高 68 CSS px。浏览器将请求的 `scrollTop = 1364.67` 限制到当时的最大值 1296.67。筛选条随后挂载，列表缩回 412 CSS px，`scrollTop` 仍保持被限制后的值。68 CSS px 乘以设备缩放系数 1.5，正好是之前记录的 102 个物理像素。

修复只将 `LifecycleView.vue` 的 `WorkbenchTagFilters` 改为同步导入。渲染列表时筛选条已占位，原有恢复逻辑可直接写入保存的滚动值。排序、筛选、分页和阅读返回状态沿用原逻辑。

- 临时 DOM 断言在旧版退出 1，报告偏移 68 CSS px。在修复版连续跑三次，三个周期均测得 `262 → 262` CSS px、偏移 0，断言退出 0。三个周期均打开相同文档 ID，回到同一行，每次返回都只有 **2 次 Overview**，第 1、2 页各一次，均 HTTP 200，标题筛选及排序相同。
- 恢复原 `config.js` 并用原启动器重开后，再跑一轮相同场景，读原文、原行位置及两次 Overview 均通过。HTTP 实际配置的 SHA-256 为 `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c`，与本轮开始前一致。
- `frontend/` 的工作台和阅读中心定向测试 75 项通过，`npm.cmd run type-check`、`npm.cmd test`（2708 通过、2 跳过）和 `EDITION=lite` 的 `npm.cmd run build -- --outDir D:/LanRAG-Next/tmp/workbench-scroll-20261207/web` 均退出 0。复测脚本和轨迹保存在本机 `tmp/workbench-scroll-20261207/` 的 `repeat_return.py`、`check_trace.py`、`before.json`、`after.json` 和 `live-assertions.jsonl`。
- 安装只更换 Web。实际 HTTP 首页新 SHA-256 为 `80390b6815f42d11c05755aaa46b0ede8986e8aa7172ebebec1478420b0b7040`。原 Web 回滚点为 `C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite\resources\web.workbench-scroll-backup-20261207-191327`，原首页哈希为 `d090268e8f5bb3c3a255fae0ce11b0a9d3847a98a70744fd2bd2434abe027a8b`。Core、Host 保持上表运行哈希。Core、Host 就绪探针均返回 200。
- 请求取消、历史替代和其他待验场景沿用上节证据状态。
