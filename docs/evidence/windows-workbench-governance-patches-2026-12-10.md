# Windows 工作台治理设置与关联补丁验收（2026-12-10）

基线：仓库 D:\LanRAG-Next，分支 sync/v0.9.1，HEAD 366832c468ba3321b7d761c88089c2789c8032c2，应用前工作区与暂存区干净（git diff --stat 空）。上一轮窄窗清理修复仍在当前分支：frontend/src/views/lifecycle/LifecycleView.vue:2361 的 responsive cleanup 覆盖及 :2365 @container (max-width:720px)、:2367 grid-template-columns:40px minmax(0,1fr) 200px；回归测试为 frontend/src/views/lifecycle/cleanupCompact.test.ts:18 responsive cleanup grid overrides follow the base grid declarations。本轮未切回旧提交、未重置、未覆盖既有改动。

## 四份补丁

按 Windows 下载目录顺序应用，均先做 git -c core.whitespace=cr-at-eol apply --check；普通 diff 使用 git apply，不使用 git am、--reject 或整文件替换。

| 顺序 | 补丁文件（C:\Users\ybochuan\Downloads） | 字节 | SHA-256 | 结果 |
|---|---|---|---:|---|
| 1 | lanrag-workbench-governance-settings.patch | 37,008 | 0820cbff1ac1193959bcb79ee11d61c811a6709b08f59aa2e89fd22a226abcc9 | 已应用 |
| 2 | lanrag-workbench-01-feedback-hub.patch | 27,701 | cecd386d252917e3baa70e530424f7153df107439db3bc5cbff61dce9cde312f | 已应用 |
| 3 | lanrag-workbench-02-contextual-links.patch | 20,287 | 4e6ab70625e5d343f615c2c2443801b91141e9a6ddc7a8068ae51d719daf4aeb | 已应用 |
| 4 | lanrag-workbench-03-governance-header.patch | 31,902 | c8fd121e88d0e023c7a4889b3e5014172b80b6e27f4db9c59821c2a11ac7c12a | 已应用 |

冲突与最小适配：

- 补丁 1：精确 --check 因六个 locale 工作树为 CRLF、补丁为 LF，在 en-US.ts:10135 等失败。--ignore-whitespace 曾尝试重写 locale，已立即用 git checkout -- 恢复六个 locale；随后按补丁用 ops_edit_file 只插入 governanceSettings、governanceCleanup 两个键并保持 LF。其余 LifecycleView.vue 与 component.test.ts 按补丁正常落盘。反向检查退出 0，8 files +134/-48。
- 补丁 2：精确 --check 退出 0，git apply 退出 0，反向检查退出 0；8 files +91/-20。
- 补丁 3：精确 --check 在 frontend/src/views/business/BusinessView.vue:155 因工作树 CRLF 失败；使用 --exclude=BusinessView 的精确检查退出 0。BusinessView.vue 按补丁手工落四处并保持 CRLF（familyEndpoints/openEndpointFamily 按钮、emit family 事件、computed/openEndpointFamily 函数、openRouteRecord 的 props.document 与 route.query.kb 守卫），其余文件 git apply --exclude=BusinessView 退出 0；该文件规范化 diff 为 19 行 +17/-2，无多余改动。
- 补丁 4：精确 --check、git apply、反向检查均退出 0。

最终规范化差异（git -c core.autocrlf=true diff --stat）：15 files changed, 471 insertions(+), 74 deletions(-)。git diff --check 退出 0。

## 验证命令与退出码

| 项目 | 命令 | 结果 |
|---|---|---|
| 定向测试 | npm test -- <lifecycle/business/families/feedback/router 15 files> | exit 0；tests 169 / pass 169 / fail 0；日志 tmp/acceptance-20261210/targeted-tests.log |
| 六语审计 | npm run check-i18n | exit 0；tests 16 / pass 16；日志 tmp/acceptance-20261210/check-i18n.log |
| 前端全量（首次） | npm test | exit 1；3 个 POSIX shell 测试因默认 PATH 的 git 指向 dsh-ops niugit，缺 Git for Windows usr/bin shells（frontend/src/test-utils/posixShell.ts:15） |
| 前端全量（修正 PATH） | tmp/acceptance-20261210/run-full-tests.cmd（PATH 含 C:\Program Files\Git\cmd、C:\Program Files\nodejs 等） | exit 0；tests 2801 / pass 2799 / fail 0 / skipped 2；日志 full-tests-cmd.log |
| 类型检查 | npm run type-check（vue-tsc --build） | exit 0；日志 type-check.log |
| Lite Web 构建 | npm run build -- --outDir ../tmp/acceptance-20261210/web-dist --emptyOutDir | exit 0；✓ built in 1m 19s；产物 D:\LanRAG-Next\tmp\acceptance-20261210\web-dist；日志 build-web.log |

构建只写 tmp/，未覆盖当前安装；本轮未更新安装。

## 候选界面验收

环境：正式产物前端（tmp/acceptance-20261210/web-dist）由静态服务 http://127.0.0.1:61234 提供并反代专用夹具 Core 127.0.0.1:64822（Core 取自正式 payload tmp/release-windows-63750b08-03/LanRAG Lite，以 LOCALAPPDATA=D:\LanRAG-Next\tmp\acc\fix\profile 启动）。登录 admin@weknora.local；知识库 468bdeb9-67f6-4211-98b6-7919ccde7bda。这是 Chrome 候选，不是安装版原生 WebView2 窗口；安装目录与日用 profile 未写，安装版未替换。

### 治理设置与旧链接

- /platform/documents?kb=468...&view=governance-health：#governance-settings-entry 文案为「治理设置」，数量 1；页头右缘 gap=0，按钮位于页头右侧。#panel-governance 存在；治理子页签为「库级规则 / 治理健康 / 遗留记录清理」，选中「治理健康」，#panel-governance-health 存在。#governance-settings-entry .t-tag 数量 0，正常排队不亮异常。
- 旧链接 ?tab=rules 打开 #panel-rules 并选中「库级规则」；?tab=cleanup 打开 #panel-cleanup 并选中「遗留记录清理」。旧 view=rules／view=cleanup 不是入口。

### 反馈与修订唯一入口

- view=feedback-materials&feedbackTab=review：一级页签为「全部文档 / 任务 / 业务族 / 关联关系 / 反馈与修订 / 关系图」，仅「反馈与修订」一个一级入口且选中；三个子页签为「反馈复核 / 修订材料 / 修订与发布」，选中「反馈复核」，#panel-feedback-review 存在。
- 旧带记录 ID 链接 view=revisions&record=7369864eb6ceaa7365cc37b20b255df1：一级仍选中「反馈与修订」，子页签「修订与发布」，#panel-revision-publishing 与详情抽屉存在且含该记录。
- 旧 view=feedback-governance&inbox=1 归一为「反馈与修订 > 反馈复核」，面板存在。

### 关联与业务族双向定位

专用夹具 profile 仅在本轮建业务族测试样本：family fixture-family-20261210，标签「验收业务族（关联双向定位）」，成员 A=98ee2014-b871-4eda-96a9-9d407c417197（REL-20261207-A-notice.txt）与 B=94f24275-81d1-4c58-a119-2652261c6036（REL-20261207-B-manual-old）。关系 relation_id=89659e1e81584bd1a2ba21f95cdad78b，related_to、active、revision 2；A 当前版本节点 21c000aa244b49b4d3507cfef618ecd2，B 当前版本节点 e7cfa658a39132d3ff2d9ab718eb457d。为使关系在 workspace 视为 current，把该关系 source_version_id 从旧 3df82adff232afdb90d884c1f54c7a36 更新为 21c000aa...（仅夹具库）。未写入日用库或主库。

- 页面 /platform/documents?kb=468...&view=families&family=fixture-family-20261210：族摘要「验收业务族（关联双向定位） / 族修订 1 / 尚未确认发布头」；成员 2 项（B 已替代、A 生效中）；当前关系 2 行：①「相关 / 族内 / REL-20261207-A-notice.txt → REL-20261207-B-manual-old / 已生效」；②「supersedes / 族外 / AgentRAG revision 03ff... → REL-20261207-B-manual-old / 已执行」。关系行按钮「查看原关系 / 加入对照 / 撤销关联」（workbench.revisionImpact.open 中文实为「查看原关系」）。
- 点「查看原关系」后 URL 为 http://127.0.0.1:61234/platform/documents?kb=468bdeb9-67f6-4211-98b6-7919ccde7bda&view=associations&relationEndpoint=98ee2014-b871-4eda-96a9-9d407c417197&record=89659e1e81584bd1a2ba21f95cdad78b；关联详情抽屉显示记录编号 896...、当前版本 2、源 REL-20261207-A-notice.txt、关联 REL-20261207-B-manual-old、评分 0.81、关联目标已不是当前有效版本、源依据版本 21c000aa...、目标依据版本 e7cfa658...，并保留两个「版本族 · 文档」按钮与「查看关联依据版本」。未跳到新版发布头。
- 在关联抽屉点「版本族 · REL-20261207-A-notice.txt」仍停留同一 view=associations/record，打开文档详情的「版本族」页签，显示业务族标签「验收业务族（关联双向定位）」、族修订 1、成员 2 项（B 已替代、A 生效中）。→ 关联与业务族可双向定位同库原记录，保留原 ID 与固定版本。
- 截图：tmp/acceptance-20261210/ui-shots/40-family-bidirectional.png、41-family-to-assoc.png。

### 固定旧版

上述关联依据版本使用固定版本节点 21c000aa...（A）与 e7cfa658...（B），族成员和关联抽屉均显示原版本关系，未自动切换到当前发布头。显式 version pinned correction 深链在原件不可读时按 fail-closed 显示不可读提示（上一轮正式包验收已记录，本轮未新增样本）。

### 清理待办窄窗

夹具 Core 的 cleanup 投影当前为空（no_extension_projection），因此清理列表以受控 page.route('**/cleanup_list*') 返回单条 failed 任务做视觉断言；未写夹具库，未实际执行清理。任务卡含「验收清理样本-UM-20261209 / 清理失败 / business family still references document ...」，点「前往处理」进入 tab=cleanup：

- 宽屏：.cleanup-row.is-target 存在，rowWidth=1097；.cleanup-status display=block（宽 100 / 高 66），.cleanup-compact-reason display=none、0×0；checked=0，is-selected=false，无 cleanup 写请求（仅登录 POST）。
- 720：rowWidth=393，.cleanup-status display=none，compact-reason display=block、113×42。
- 600：rowWidth=501，compact-reason display=block、221×28。
- 560：rowWidth=461，compact-reason display=block、181×28。
- 720/600/560 均无横向溢出。截图 tmp/acceptance-20261210/ui-shots/30-cleanup-wide.png、31-cleanup-{720,600,560}.png。

## 未验边界与说明

- 安装版未更新，本轮只留工作区，未提交、未推送、未部署。
- 三组界面结果来自同源正式前端产物的 Chrome 候选与专用夹具 profile，不是安装版原生 WebView2 窗口；Windows 原生 WebView2 的 DOM/焦点/布局自动化仍受控于无 CDP 的客观限制。
- 清理窄窗为受控 mock 视觉断言，未实际执行清理、未改日用库。业务族、关系 source_version_id 与清理样本只存在于专用夹具 profile。
- 旧记录 ID 链接显示「该记录已不可访问，请刷新列表」，不静默换错记录；业务族为空时无样本处不伪造数据。

## 最终 Git 状态

应用与验证后 git status -sb 为 ## sync/v0.9.1...origin/sync/v0.9.1，15 个源码修改加 TASK_BACKLOG.md 如下；本轮新增本证据文件为未跟踪：

    M frontend/src/i18n/locales/en-US.ts
    M frontend/src/i18n/locales/ja-JP.ts
    M frontend/src/i18n/locales/ko-KR.ts
    M frontend/src/i18n/locales/ru-RU.ts
    M frontend/src/i18n/locales/zh-CN.ts
    M frontend/src/i18n/locales/zh-TW.ts
    M frontend/src/views/business/BusinessView.vue
    M frontend/src/views/business/component.test.ts
    M frontend/src/views/families/component.test.ts
    M frontend/src/views/families/FamilyWorkspaceView.vue
    M frontend/src/views/feedback/CorrectionWorkspace.test.ts
    M frontend/src/views/lifecycle/component.test.ts
    M frontend/src/views/lifecycle/GovernanceHealthPanel.test.ts
    M frontend/src/views/lifecycle/GovernanceHealthPanel.vue
    M frontend/src/views/lifecycle/LifecycleView.vue
    M TASK_BACKLOG.md
    ?? docs/evidence/windows-workbench-governance-patches-2026-12-10.md

git diff --check 退出 0；规范化差异 15 files +471/-74（源码改动，未含本证据与 backlog）。最终安装版本仍为上一轮 63750b08902d44a789fb7eaff498bbd476587084，安装包未替换。
