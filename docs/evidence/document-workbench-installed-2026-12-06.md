# 文档工作台审查与 Windows Lite 验收

## 基线

- 本地 `sync/v0.9.1`、远端实查与本地远端跟踪引用均指向 `c3acd49ff66cdd8d628fa3d7a5443f4df61f64f7`。`git describe` 为 `batch6-159-gc3acd49ff`。开始时工作区干净。Frozen Architecture 和 `BASELINE.txt` 中的历史检查点保留原义。
- 安装位置为用户本地的 `Programs/LanRAG Lite`。安装包修订标记为 `145a93dab35ed216706d0f6cfee85ea91d38e4b7`，Core、Host、Web 均有后续替换。初始在运行的组件身份按文件哈希记录。

| 已安装组件 | 初始 SHA-256 |
| --- | --- |
| 启动器 `LanRAG Lite.exe` | `8394d79b88b65ebe822b00496806665d523eb2ca72b6358be99523e179807721` |
| `LanRAG Desktop.exe`（包含 Core） | `e80b178229640bb5a88b559f7da77de9818e9d4e4e222ccd27ed424e846f25a9` |
| `extension-host.exe` | `a51961a0a7614b470d8b7fa021b37f1dcbcec48fd85f2b659744e09e347362fd` |
| `resources/web/index.html` | `c88fc7e7e57b44687ec4d7cff90e2f6aa7851eff59d14857876b0132f94f1c0f` |

## 功能对照

| 功能 | 所在页面 | 实际写入口或读取 | 结论 |
| --- | --- | --- | --- |
| 导入、手工编辑、重解析、原件删除 | 原生知识库 | Core `/api/v1/knowledge` 下的导入、更新、重解析和删除入口 | 保留原生入口和列表／卡片共用的动作处理 |
| 人工标签和原生批量管理 | 原生知识库 | Core 标签和知识批量标签入口，原生列表 `tag_ids` 平铺 OR | 保留原生管理。组合筛选仅用于工作台 |
| 标题、状态和组合标签查询 | 工作台台账 | `GET /api/v1/knowledge-bases/:id/lifecycle` 转发 `overview`。v2 组内 OR、组间 AND | 两页保留各自语义。跳转只传库 ID |
| 生命周期、规则、修订与业务版本 | 工作台及详情 | Core 管理转发，Host 写规则、注解、版本与审计等扩展事实 | 保留治理写入口。原件阅读交给阅读中心 |
| 附件归属、命名、标签复核 | 工作台详情及任务中心 | Host 附件管理入口。台账懒加载子件。任务中心复用待办接口 | 保留任务入口和详情操作。证据比对沿用附件哈希 |
| 保留期、延期和清理 | 工作台清理页及任务中心 | Host `business_cleanup_list`、`cleanup_hold`、`cleanup_confirm` | 清理页保留批量写入和确认。任务中心保留按记录跳转 |
| 阅读原件、历史版本及附件比对 | 阅读中心 | Core 原件读取和身份核对，Host 提供版本证据、受管附件绑定等 | 保留原件阅读和回访入口。历史读须匹配证据中的版本 |
| 旧深链 | 工作台、原生详情、阅读中心 | 路由兼容 `lifecycle`、`tab=reviews`、`knowledge_id` 及带版本的阅读参数 | 保留，逐项验证代表路径 |

## 调用与标识传递

```mermaid
flowchart TD
    K["原生知识库 · 路由 kbId"]
    W["工作台 · 查询 kb / document"]
    R["阅读中心 · 查询 kb / doc / version"]
    N["原生列表 · tag_ids OR"]
    F["工作台状态 · 标签分组、排序、分页"]
    S["返回快照 · 分组、抽屉、滚动"]
    C["Core · JWT 与库权限"]
    H["Host · 治理、版本和附件身份"]
    D["Shared SQLite · 原生表与 ext_ 表"]
    K --> N --> C
    K <--> W
    W --> F --> C
    W --> R
    R --> C
    R --> S --> W
    C --> H --> D
    C --> D
```

工作台的列表请求携带库 ID，详情请求另带文档 ID。当前原件阅读携带所属库和文档 ID，固定历史版本额外携带版本 ID。受管附件比对通过父件版本、附件 ID、文件哈希和绑定证据建立身份；当前原件链接继续使用现有的当前版本语义。Core 按入口执行库和操作权限，Host 接收 Core 核定的租户、库及读范围。Core 的管理转发在 Host 不可用时返回 503，原生列表的主要数据经 Core 本身提供。

## 第一批优先级

1. 加入同库双向导航。只传库 ID，保留两边原有筛选语义和旧深链。显式请求了不可访问的库时提示用户选择有权限的库。
2. 补齐已应用组合筛选的阅读返回快照，在首个 Overview 请求前恢复同库排序、过滤和展开条件，沿用页数和滚动恢复。检查切库、旧请求和重复请求。
3. 区分工作台列表的权限、Host 不可用和组合条件错误，保留可重试及清空筛选路径。以已安装 Core/Host 的行为及同口径采样判断性能变化。

## 源码改动

- 原生文档库页头新增当前库的「文档工作台」，工作台页头新增「打开原生知识库」。工作台和附件沿用同一原生库地点构造函数。显式深链找不到库时保留空选择并提示，不落到首个可读库。未指定库的全局入口继续默认选择首库。
- 已应用的 v2 标签组随阅读返回快照保存，只在原库恢复。恢复排序、标签组、展开项后才发第一页请求，继续使用已有逐页恢复、抽屉恢复和滚动定位。输入草稿与已应用条件分别处理。重复应用相同标签和清除未应用草稿无需重查，目录错误可以单独重试。去掉原生详情初始化中连续重复的标签状态清理。
- 工作台页头与加载反馈沿用 TDesign，列表读取区分 403、503、无效组合条件及通用失败。保留原生导入、人工标签、批量管理、工作台任务与版本、附件关联，以及阅读中心的原件和证据校验路径。未移除旧入口。

## 性能采样方法

通过已安装的 WebView2 实点，使用同一主库、标题升序和每页 35 件。每场景执行 10 次、前 1 次热身，保留 9 次。标题查询匹配样本中的年份，标签组合使用一个人工标签和一个生命周期标签，两组交集只命中 1 份主件。采集 Core 响应日志中的 Overview 处理时间与请求数量，包含 Core 到 Host 的调用时间。前端等待、资源加载和渲染时间需要单独测量。表中的「已应用 v2」来自当前响应标志。

| 场景 | Overview／标签目录请求数（前 → 后） | P50 毫秒（前 → 后） | P95 毫秒（前 → 后） | 错误数（前 → 后） |
| --- | --- | --- | --- | --- |
| 工作台首屏 | 9／9 → 9／9 | 4.885 → 5.986 | 43.421 → 7.950 | 0 → 0 |
| 标题搜索 | 9／0 → 9／0 | 5.095 → 3.818 | 19.010 → 8.321 | 0 → 0 |
| 组合标签 | 9／0 → 9／0 | 8.890 → 5.596 | 15.095 → 7.023 | 0 → 0 |
| 阅读返回 | 9／9 → 9／9 | 6.356 → 7.719 | 21.555 → 10.153 | 0 → 0 |

改前阅读返回的 9 次 Overview 均丢失 v2 条件，改后 9 次均应用原有 v2。两版的组合筛选请求各有 9 次确认已应用 v2。固定默认排序下每次返回各发一次 Overview；非默认排序的额外首屏请求由定向回归覆盖。默认首屏与过滤返回的 P50 上升。样本只有 9 次，P95 是第 9 个值，结合 Web 版本及返回条件差异，无法据此归因接口提速。

主库只有 3 份主件及 10 份附件，没有第二页。同机前后没有重跑 10,000 文档测试。大样本历史参考见 [Q-01](q01-10k-performance-2026-12-01.md) 与 [TG-05](tg05-workbench-regression-2026-12-04.md)。

[改前截图](document-workbench-before-2026-12-06.png) · [改后截图](document-workbench-after-2026-12-06.png)。截图裁切到工作台工具区，遮挡当前库名称和人工标签值。

## 候选与回滚

- 构建来源为本报告 HEAD 与当前前端工作区。Vite Lite 构建输出到 `tmp/workbench-candidate-web-final`。Web 512 个文件，完整 SHA-256 清单在 `tmp/workbench-web-sha256.txt`，清单哈希 `a74320adb58f8d54f70214a83d0a8bf97bd9b4e73c77a2787f805beda27c6e9b`。入口 `index.html` 哈希 `23a6622f13becdf362e0a70f6877a5a0c2db71b40c650a348f60ec5414cba495`。
- 以原安装启动器重启后，Core `/health` 返回 200，Host `/readyz` 返回 200，`/bridge/healthz` 的状态为 `ok`。Core 实际提供的根页面响应 SHA-256 与候选入口一致。这一批只替换 Web。
- Web 回滚点为安装资源目录下 `web.workbench-backup-20261206-222402`，旧入口哈希见基线表。配置副本在现有 profile 下的 `workbench-config-backup-20261206-222402`。回滚时先退出桌面并确认 Host 结束，把当前 `resources/web` 改名保留，再把 Web 备份目录改回 `web`，通过 `LanRAG Lite.exe` 重启并复核探针及旧入口哈希。

## Windows 重连后续验

复用已部署 Web、原 profile 和上次创建的同一个验收库。库名实际为 `WB-2026206-acceptance`。只读 SQLite 确认重连时该库为 0 件，再通过获准的 Core 原生上传接口补齐 `WB-Sample-01.txt` 至 `WB-Sample-39.txt`。39 次均返回 HTTP 200，数据库登记了 39 个唯一文件。查询、上传和故障检查均限定在验收库。

### 安装版实测

| 场景 | 证据 |
| --- | --- |
| 候选身份与就绪 | 清单 512 个文件 SHA-256 全部匹配。Core 实际提供的根页面哈希仍为 `23a6622f13becdf362e0a70f6877a5a0c2db71b40c650a348f60ec5414cba495`。Core `/health` 与 Host `/readyz` 均为 200。 |
| 第二页 | 已安装工作台以键盘和滚动触发第 2 页，Core 日志确认 `page=2` 返回 200。另对已安装 Host 的只读 `overview` 分别查询第 1、2 页，页大小 35、标题升序，两个响应均 200，总数同为 39，返回 35 和 4 件且无重复。 |
| 任务中心 | 已安装工作台点开「任务」，Core 日志确认验收库的复核提醒、附件待办、清理、反馈、修订五类列表都返回 200。验收库未构造待办业务状态，因此未计入处理动作。 |
| Host 不可用与恢复 | 短暂停顿此安装的 Host，刷新验收库后 Core 返回 503，界面显示「治理服务暂不可用」。进程在脚本退出路径恢复，点「重新载入」后同库工作台请求返回 200。 |

### 自动化覆盖

- 定向前端测试 76 项通过。覆盖前一库迟到响应、列表加载与重试、深链消费、固定版本身份与禁止读取当前附件、任务独立加载和批量清理门禁。
- 额外用当前工作台组件、Vue 响应式状态及受控请求验证 3 项，全部通过。旧标题响应在新输入防抖期间返回时不能覆盖新结果。从阅读返回依次请求第 1、2 页并恢复两处滚动值。HTTP 503 使用离线专用文案，下一次成功读取清除错误。

### 未验证

- 已安装窗口打开第 2 页样本时，Core 的文档治理详情返回 HTTP 404（`not_found`）。只读核实该文档仍在验收库，原生解析状态为 `failed`，因此未进入阅读中心，真实的跨页返回和滚动定位仍待验。
- 实机快速切库和搜索的乱序覆盖、旧入口深链、固定版本附件、批量清理写入仍待验。验收库 39 件从 `processing` 转为 `failed`，每件均记录本机 8081 端口的嵌入连接被拒绝。库内固定版本、附件关系、解析产物绑定均为 0。本轮未重复上传样本或调整模型。

### 续验命令

| 命令 | 退出状态与结果 |
| --- | --- |
| `python tmp/workbench-resume-api.py --upload` | 0。验证 Web 清单和实际响应，补齐 39 件。原生列表 200，现有 API Key 被治理管理路由拒绝为 403。 |
| `python tmp/workbench-resume-api.py --probe-host` | 0。通过 Host 管理协议只读复核测试库两页，无重复。 |
| `python tmp/workbench-resume-live.py tasks` | 0。五类任务请求 200。 |
| `python tmp/workbench-resume-live.py offline` | 0。503、离线文案、Host 恢复后重试 200。 |
| `python tmp/workbench-resume-live.py page` | 1。安装版第二页已取得 HTTP 200，当前轮未完成阅读返回。 |
| `python tmp/workbench-resume-live.py return` | 1。Core 日志确认验收库第 2 页样本治理详情 HTTP 404，样本原生解析状态为 `failed`。 |
| 在 `frontend/` 运行 `node_modules/.bin/tsx.cmd --test src/views/lifecycle/component.test.ts src/views/lifecycle/GovernanceHealthPanel.test.ts src/stores/documentReader.test.ts src/views/document-reader/model.test.ts src/views/document-reader/readerEvidence.test.ts` | 0，76 项通过。 |
| 在仓库根目录运行 `node tmp/workbench-resume-fixtures.mjs`，再运行 `frontend/node_modules/.bin/tsx.cmd --test frontend/node_modules/.cache/workbench-resume-fixtures.test.ts` | 两条命令均退出 0，3 项通过。 |

本轮沿用已部署候选，源码、安装资源和配置没有重新构建或替换。新增证据来自请求、日志、SQLite 只读查询和自动化断言。
