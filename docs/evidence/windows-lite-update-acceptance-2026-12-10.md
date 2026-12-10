# Windows Lite 2026-12-10 补丁批次原位升级与验收

- 日期：2026-12-10
- 仓库：D:/LanRAG-Next，分支 sync/v0.9.1
- 本轮起点：756a7eb9dda3e2c0b03da0baf5a01d46eb4d7864（上一轮安装版）
- 本轮终点：a02a343cb2de2ed935bc8393a084b4593d44caf5
- 安装版对象：LanRAG-Lite-windows-amd64-setup.exe，218,492,929 bytes，SHA-256 B36488E4B8A7F247662B96B64BC4E55A3F7CD64B7487E58C789B23F0035B815C
- 证据口径：A = 安装版原生 WebView2；B = 同一候选构建前端 + Playwright Chrome（独立 profile）；C = 自动化/单测。B、C 不能代替 A。

## 1. 结论

1. 本轮 13 份待应用补丁已全部落地，另有 gold-set 实测准备单独提交；#6804、#6782 已在基线 756a7eb 中，未重打。
2. 前端定向测试 89/89、i18n 审计 16/16、类型检查、构建均通过；扩展 Go 构建、模块边界、格式检查通过；docreader Markdown 图片测试 7/7 通过。
3. 候选安装包已构建并完成原位升级：安装版 REVISION=a02a343cb2de2ed935bc8393a084b4593d44caf5，Core /health、Host /bridge/healthz 与 /readyz 均为 200。
4. profile 数据保持不变：quick_check=ok，知识库 12，knowledges total_rows=70（deleted_rows=14，active_rows=56），验收库 468bdeb9 total=43 / active=43。
5. 原生 WebView2 点验覆盖：品牌字标与窄窗、治理设置入口、阅读中心历史加载/对照退出/会话续读、关联记录与双向草稿保护、模型卡独立启停、单篇重解析；深色主题、登录页品牌与 favicon 为 B 级证据；模型并发“在途”精确语义与重解析负例为 C 级证据/未验边界。

## 2. 提交与源码状态

| 提交 | 说明 | 文件统计 |
|---|---|---|
| 6dbc6354575ff61370c3a4a83e7762f6b2e163df | fix(windows-lite): apply 2026-12-10 patch batch | 48 files, +2024 / -269 |
| 16d58f81880b438a41daf9117cad90b261538451 | test(eval): add LanRAG gold-set live acceptance preparation | 7 files, +564 / -1 |
| a02a343cb2de2ed935bc8393a084b4593d44caf5 | test(goldset): close fixture connection before temp cleanup | 1 file, +5 / -1 |

- 13 份补丁：reader-compare-exit、reader-history-load-more、reader-relation-sidebar、reader-sidebar-ab、reader-session-resume、sidebar-wordmark、login-browser-brand、product-copy、windows-lite-app-icon、workbench-relation-draft-guard、model-supervisor-action-isolation、workbench-single-reparse-v2、windows-patch-acceptance。
- 额外纳入 frontend/src/stores/documentReader.test.ts 的测试装载适配（session-resume 所需）；未包含补丁目录外无关改动。
- 行尾处理：i/lf 文件统一按 LF 提交，i/crlf 文件保持 CRLF；提交前 `git -c core.whitespace=cr-at-eol diff --cached --check` 退出 0。
- 本轮结束后工作区仅有 docs/evidence 新增文件；提交证据文档与 TASK_BACKLOG 后复跑 `git status --short --untracked-files=all`。

## 3. 门禁与测试

| 命令 / 检查 | 工作目录 | 结果 |
|---|---|---|
| `npm run type-check` | frontend | 退出 0 |
| `npm run check-i18n` | frontend | 16/16 通过，退出 0 |
| `npx tsx --test src/views/document-reader/*.test.ts src/views/model-supervisor/*.test.ts src/i18n/productBrand.test.ts` | frontend | 89 tests / 89 pass / 0 fail / 0 skip |
| `npm test` | frontend | 2844 tests，2838 pass、3 fail、3 skip；3 个失败均为环境基线“POSIX shell tests require the Git for Windows usr/bin shells”，文件：src/test-utils/posixShell.test.ts、src/views/chat/components/SandboxTerminal.test.mjs、src/views/integrations/cliIntegration.test.ts |
| `npm run build` | frontend | 退出 0；有 chunk 警告（vendor-mermaid/vendor-highlight 循环、若干 >500 kB），非错误 |
| `go test -mod=readonly ./internal/searchutil/... -count=1` | 仓库根 | 通过（ok，约 0.9s） |
| `go test -mod=readonly ./cmd/agentic-eval -count=1` | extensions | 通过（ok，0.055s）；该命令在仓库根不适用，cmd 位于 extensions/cmd/agentic-eval |
| `gofmt -l .` | extensions | 无输出 |
| `go build -mod=readonly ./...` | extensions | 退出 0 |
| `python scripts/check_module_boundary.py` | extensions | 通过：335 imports，no WeKnora dependency or active workspace |
| `python -m unittest discover -s scripts -p '*_test.py' -v` | extensions | 102 tests，OK（skipped=4）；gold_set_eval_test 的 Windows 临时目录占用已用 a02a343cb 修复 |
| `python -m unittest extensions.scripts.gold_set_acceptance_test -v` | 仓库根 | 7/7 通过 |
| `python -m pytest docreader/tests/test_markdown_inline_images.py -q` | docreader/.venv | 7 passed, 7 subtests passed；使用 Python 3.11.3 + pytest 9.2.0 |
| `git -c core.whitespace=cr-at-eol diff --check` | 仓库根 | 退出 0 |

说明：docreader 默认 Python 缺 textract/markitdown，已按 docreader/pyproject.toml 用 `uv sync --frozen --no-dev --python C:/Program Files/Python311/python.exe` 建立 docreader/.venv 后运行；未修改依赖版本。

## 4. 构建与安装

### 4.1 候选构建

- 构建脚本：scripts/build-windows-lite.ps1，使用 PS7；`-WebRelease tmp/windows-lite-web-a02a343cb`（REVISION 与 frontend 无差异）与 `-LlamaRuntimeZip tmp/llama-b12431-win-vulkan-x64.zip`。
- 首次 NSIS 失败：`Bad text encoding: D:/LanRAG-Next/deploy/windows-lite.nsi:85`。改用 `makensis -INPUTCHARSET UTF8` 对同一 payload 生成安装包；未改源码、未改安装脚本。
- 候选目录：tmp/release-windows-a02a343cb-02；安装包 218,492,929 bytes，SHA-256 B36488E4B8A7F247662B96B64BC4E55A3F7CD64B7487E58C789B23F0035B815C。

| 文件 | SHA-256 | bytes |
|---|---|---:|
| LanRAG Lite.exe | 500577BEEDECF24E3F6CE1A13393D4CFFA19393F51B70B7ED3C5B179A1818865 | 3,088,384 |
| LanRAG Desktop.exe | 5EEE1AD58508E62EDFEDE828CD462B6A44D3EF72760F2C0678640580E3AA0DD1 | 456,946,711 |
| extension-host.exe | DCA1DECBC5EE9A2D0548B43C45248A9B4B3BF739F1B691EBBA7CA4009AABDDDA | 28,654,080 |
| model-supervisor.exe | 741C5C8F5B56A659E7713CC98FDCFF6736FF7071C28F22B3616CF3AA9C6F3A32 | 11,773,440 |
| resources/web/index.html | 0468F2E535BAE842D77F6345CC8315978836C7E2850D488D51CCCFFC3949199F | 4,776 |
| resources/web/config.js | 458BE459B3DA291C395E54D5B46B56DA00B02546F164EEB0201DEB5FB3BD8F52 | - |
| resources/REVISION | 9FA5C8568DE1F10A769109A2A01A23C2A269F5ED62D893ECBA8D2F0AC5E59E19 | - |

### 4.2 升级前基线与备份

- 当前安装版：756a7eb9dda3e2c0b03da0baf5a01d46eb4d7864。
- 升级前正常退出 4 个进程（LanRAG Lite、LanRAG Desktop、extension-host、model-supervisor），确认进程全部结束。
- 备份：tmp/a02a343cb-upgrade/preupgrade/install 与 /profile；robocopy_exit=1（正常复制），逐文件 SHA-256/大小校验通过；旧安装包 preupgrade/prior-setup.exe 已复制并校验。
- profile 基线：quick_check=ok，library_count=12，knowledges total_rows=70，验收库 468bdeb9 total=43。

### 4.3 升级结果

- 安装器静默升级退出 0；未卸载、未清理用户数据。
- installed_revision=a02a343cb2de2ed935bc8393a084b4593d44caf5。
- 安装后文件哈希与候选 manifest 全部一致：LanRAG Lite.exe、LanRAG Desktop.exe、extension-host.exe、model-supervisor.exe、resources/web/index.html、resources/web/config.js、resources/REVISION。
- 服务：core_http=200；host_ready=200；served_index_hash=0468F2E535BAE842D77F6345CC8315978836C7E2850D488D51CCCFFC3949199F，与安装文件一致。
- profile 复核：quick_check=ok，library_count=12，total_rows=70，acceptance_total=43；active_rows=56、deleted_rows=14 为既有软删记录，不是升级删减。
- 当前启动进程：LanRAG Lite.exe 16596 -> LanRAG Desktop.exe 21240 -> extension-host.exe 31200 / model-supervisor.exe 25144（路径均为 %LOCALAPPDATA%/Programs/LanRAG Lite）。另外 PID 14284 的 extension-host 属于 OpenAI.Codex 插件，不是 LanRAG。

![安装版最终界面](windows-lite-a02a343cb-installed.png)

## 5. 原生 WebView2 与同源浏览器验收

| 用例 | 级别 | 结果 | 证据 |
|---|---|---|---|
| 侧栏品牌字标（浅色、展开） | A | 通过：LanRAG + Lite 徽标完整显示 | windows-lite-a02a343cb-installed.png、windows-lite-a02a343cb-reader-center.png |
| 侧栏品牌字标（窄窗 1000x720） | A | 通过：无裁切、无换行错位 | windows-lite-a02a343cb-brand-narrow.png |
| 侧栏深色主题 | B | 通过（同源 Chrome）：深色侧栏显示 LanRAG Lite 字标与完整导航 | windows-lite-a02a343cb-sidebar-dark.png |
| 登录页品牌（中文） | B | 通过：title=LanRAG，header light SVG 300x90 可见、dark SVG hidden；form-title=登录；favicon=/lanrag-favicon.ico、apple-touch=/lanrag-touch-icon.png | windows-lite-a02a343cb-login-zh.png |
| 登录页品牌（英文） | B | 通过：form-title=Login，html lang=en，按钮 EN | windows-lite-a02a343cb-login-en.png |
| 登录页深色 | B | 通过：theme-mode=dark，light/dark 两图切换正确 | windows-lite-a02a343cb-login-dark.png |
| Windows Lite 图标 | C（提取）+ A（安装版） | 通过：候选 Lite/Desktop/安装版 32x32 图标均 2,813 bytes；蓝底白助手、黄色星点、橙色弧线 | windows-lite-a02a343cb-icon.png |
| 阅读中心：历史加载更多 | A | 通过：首屏 20 条，点击“加载更多”后 25 条，按钮消失 | windows-lite-a02a343cb-reader-history-20.png、windows-lite-a02a343cb-reader-history-25.png |
| 阅读中心：对照打开/退出 | A | 通过：A=98ee、B=REL-20261207-B-manual-old 并排；退出后 exit-button=false、reader-pane=1，A/B 两标签仍在且 B 激活 | windows-lite-a02a343cb-reader-compare-open.png、windows-lite-a02a343cb-reader-compare-exit.png |
| 阅读中心：会话续读 | A | 通过：annex-01.docx 初始“第 1 / 2 页”，下一页到“第 2 / 2 页”，关闭标签后重开仍为“第 2 / 2 页” | windows-lite-a02a343cb-uia-reader-page1.txt:155、windows-lite-a02a343cb-uia-reader-page2.txt:155、windows-lite-a02a343cb-uia-reader-resumed.txt:155；windows-lite-a02a343cb-reader-docx-open.png |
| 关联侧栏与版本定位 | A | 通过（记录级）：98ee 的 reader 显示暂无有效关联；全部关系记录为 1 条，状态已确认、第 2 版，并提示“源文档版本已变化”；记录 source_version_id=3df82adff232afdb90d884c1f54c7a36，而 98ee 当前版本为 21c000aa244b49b4d3507cfef618ecd2，未静默当作当前版本 | windows-lite-a02a343cb-relation-records.png、windows-lite-a02a343cb-relation-detail.png |
| 治理设置入口 | A | 通过：按钮 id=governance-settings-entry 打开 panel-governance；tab-rules、tab-governance-health、tab-cleanup；治理健康“已阻塞 0”、标签前置条件“已就绪”、投影队列 0/0/0/0、标签同步失败 0 | windows-lite-a02a343cb-governance-settings.png、windows-lite-a02a343cb-uia-governance.txt |
| Lite 关系图退场 | A | 通过：UIA 全树“关系图”命中 0 | windows-lite-a02a343cb-uia-governance.txt |
| 草稿保护：业务族→关联 | A | 通过：打开“创建版本族”对话框后点“查看原关系”，出现“有未保存的更改”，页面仍是文档工作台，对话框保持 | windows-lite-a02a343cb-family-create-dialog.png、windows-lite-a02a343cb-family-draft-guard.png |
| 草稿保护：关联→业务族 | A | 通过：关系详情展开“新增关联”后点“版本族 · REL-20261207-A-notice.txt”，出现“有未保存的更改”，详情保持，未切业务族 | windows-lite-a02a343cb-business-create-relation.png、windows-lite-a02a343cb-business-draft-guard.png |
| 模型卡操作隔离（可见状态） | A + C | 部分通过：原生截图显示 chat 运行中、asr 已停止；停止 chat 后四卡均“已停止”。模型卡两实例/同卡重复点击/容量确认/旧快照回滚等精确语义由 modelActions.test.ts 5 条测试覆盖（包含于定向 89/89）；原生未截到 A 卡“启动中”与 B 卡“停止完成”同一时刻 | windows-lite-a02a343cb-model-isolation-wide.png、windows-lite-a02a343cb-model-all-stopped.png、windows-lite-a02a343cb-uia-model-stopped.txt |
| 单篇重解析 v2 | A | 通过：WB-Sample-01.txt 失败详情 → 确认“重新解析” → 仅 1 次 POST /api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse（200，request_body={}）；响应 id 仍为原文档、knowledge_base_id 仍为 468bdeb9；无 POST /api/v1/knowledge 上传、无切库/批量请求；日志记录 Enqueued reparse task 与 task submitted | windows-lite-a02a343cb-reparse-detail.png、windows-lite-a02a343cb-reparse-confirm.png、windows-lite-a02a343cb-reparse-result.png；core.log 20:36:11.928 行 |
| 单篇重解析负例（超时/响应不明不自动重发、不提前成功、回读原 ID） | C | 自动化覆盖：确认后才 POST、取消/切换/卸载不 POST、403 不 POST、非 failed 不 POST、迟到响应不覆盖新文档；原生受控超时/响应不明夹具未验 | frontend/src/views/lifecycle/component.test.ts（+130/-3），定向 89/89 |
| 第二账号撤权 | 不适用 | Lite 单用户、单租户，无第二账号场景 | 验收手册说明 |

## 6. 观察到的异常与限制

1. 单篇重解析成功后点击“重新载入”，详情曾短暂显示 t-alert--error“文档不存在或已不在当前知识库中”。已复现并定位：原生文档始终存在且 parse_status 为 processing，但治理记录查询返回 404，前端把“治理记录缺失”映射成了“文档不存在”。修复见 [windows-lite-reparse-refresh-2026-12-10.md](windows-lite-reparse-refresh-2026-12-10.md)；POST 次数、原 ID 保留、无新建/无切库仍为原验收依据。
2. 原生 WebView2 无 CDP 入口：原生交互通过 UIA RawView 语义树 + InvokePattern/ExpandCollapsePattern + 截图执行；同源 Chrome 的 B 级结果仅用于登录页/深色主题等 WebView2 难以程序化验证的视觉项。
3. 模型并发隔离的原生证据是“各卡状态独立、可分别启停”；精确的“在途交叉启停”由 C 级组件测试覆盖，不能写作原生通过。
4. 深色主题只验证了平台/登录页的同源构建（B），未修改 Windows 系统主题复验原生 WebView2 深色。
5. 前端全量 npm test 在 Git for Windows 的 usr/bin 前置 PATH 后：2845 项中 2842 通过、0 失败、3 跳过；原 3 个 POSIX shell 用例定向补跑 12/12 通过。定向测试、type-check、六语审计与 build 均通过。

## 7. 回滚路径

- 当前安装版回滚包：tmp/dec10-closeout/release/LanRAG-Lite-windows-amd64-setup.exe（218,493,575 bytes，SHA-256 C203828D4C4192910AEED7F89C58D12847E084994CECAB17A96DBB44ABF07F9B），对应 756a7eb。
- 更早回滚包：tmp/dec10-closeout/preupgrade/prior-setup.exe（SHA-256 FE830E0FD50E8B049AD7D4CECF47D204C02B5A1B91FE8110E8D6555534E762E0）。
- 升级前安装目录与 profile 全量备份：tmp/a02a343cb-upgrade/preupgrade/install 与 /profile；备份校验记录 tmp/a02a343cb-upgrade/preupgrade/manifest.json。
- 回滚步骤：正常退出 4 个 LanRAG 进程，运行回滚安装包 /S，复核 resources/REVISION 与文件哈希，启动后核对 core /health、Host /bridge/healthz、/readyz 与 profile quick_check/库/文档计数。

## 8. 证据文件索引

- 安装版截图：windows-lite-a02a343cb-installed.png、windows-lite-a02a343cb-brand-narrow.png
- 品牌/登录：windows-lite-a02a343cb-sidebar-dark.png、windows-lite-a02a343cb-login-zh.png、windows-lite-a02a343cb-login-en.png、windows-lite-a02a343cb-login-dark.png
- 阅读中心：windows-lite-a02a343cb-reader-center.png、windows-lite-a02a343cb-reader-open-98ee.png、windows-lite-a02a343cb-reader-history-20.png、windows-lite-a02a343cb-reader-history-25.png、windows-lite-a02a343cb-reader-compare-open.png、windows-lite-a02a343cb-reader-compare-exit.png、windows-lite-a02a343cb-reader-docx-open.png
- 续读 UIA：windows-lite-a02a343cb-uia-reader-page1.txt、windows-lite-a02a343cb-uia-reader-page2.txt、windows-lite-a02a343cb-uia-reader-resumed.txt
- 关联/业务族：windows-lite-a02a343cb-relation-records.png、windows-lite-a02a343cb-relation-detail.png、windows-lite-a02a343cb-family-create-dialog.png、windows-lite-a02a343cb-family-draft-guard.png、windows-lite-a02a343cb-business-create-relation.png、windows-lite-a02a343cb-business-draft-guard.png
- 模型/重解析：windows-lite-a02a343cb-model-isolation-wide.png、windows-lite-a02a343cb-model-all-stopped.png、windows-lite-a02a343cb-uia-model-stopped.txt、windows-lite-a02a343cb-reparse-detail.png、windows-lite-a02a343cb-reparse-confirm.png、windows-lite-a02a343cb-reparse-result.png
- 治理/图标：windows-lite-a02a343cb-governance-settings.png、windows-lite-a02a343cb-uia-governance.txt、windows-lite-a02a343cb-icon.png
- 脱敏：21 张原生截图裁掉左侧 117 px、顶部 25 px，深色侧栏截图另裁掉底部 55 px 账号区；5 个 UIA TXT 的测试账号标签替换为 `[redacted user]` / `[redacted account]`；证据文档本机路径改为 `%LOCALAPPDATA%`。

## 9. 重解析请求证据（core.log 摘录）

```
INFO [2026-12-10 20:36:11.928] [gIcr2DoDhIT4] knowledge_process.go:3145[reparseKnowledge] | Enqueued reparse task: id=7a8d893a-d314-40c8-a7ae-a0d85aff076c queue=sync knowledge_id=6cbe9c9e-cdbd-4b61-9763-1df835081f93
INFO [2026-12-10 20:36:11.928] [gIcr2DoDhIT4] knowledge.go:2712[ReparseKnowledge] | Knowledge reparse task submitted successfully, knowledge ID: 6cbe9c9e-cdbd-4b61-9763-1df835081f93
INFO [2026-12-10 20:36:11.928] [gIcr2DoDhIT4 client_ip=192.0.2.1 latency=3.2144ms method=POST path=/api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse request_body={} response_body={... "parse_status":"pending" ...} size=883 status_code=200]
```

同窗口请求统计：仅 1 条 POST /api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse；无 POST /api/v1/knowledge 上传，无知识库切换或批量请求。
