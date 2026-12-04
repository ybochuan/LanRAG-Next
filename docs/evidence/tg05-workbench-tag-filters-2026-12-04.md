---
verified_at: 2026-12-04
status: Windows Lite Shared 工作台隔离验证通过
---

# TG-05 文档工作台组合标签筛选

基线为 `1283639a912f7a775d88b512cda61f38bcdc638e`，本地独立分支为 `feat/tg05-workbench-tag-filters`。主仓库的 Git 元数据只读，因此在 `tmp/tg05-isolated` 建立独立 Git 工作区，引用主仓库对象，保留原工作区。TG-04A 的 NSIS 放行记录另存于工作区，同机隔离安装证据来自本地提交 `74c2c5759`。问答回归、治理诊断和通用 Windows 验收脚本分支未合并。

## 工作台协议

- 工作台主列表在已授权的知识库内接受 `tag_filter`，值为 `{"version":2,"groups":{"ordinary":["…"],"state":["…"]}}`。普通标签按原生关联匹配，生命周期标签按当前事实与最新事件一致性匹配。治理标签 ID 必须对应可核验的规范绑定。
- 每组选中任一项可匹配，所选各组须全部匹配。Host 在同一个只读 SQLite 快照中核验标签和查询文档，候选先筛选，再计数、排序和分页。附属附件仍按匹配到的主文档展开，孤立附件仍由原有独立入口浏览。
- 用户通过「清空标签筛选」发起不带 `tag_filter` 的请求。显式空组、空对象、无效或软删 ID、跨库、错组、重复字段、与平铺参数混传均拒绝。有效标签没有命中文档时返回空页。
- Web 通过 Core 响应封套和 Host 结果分别验证版本。已请求 v2 的页面还要求结果确认已应用。知识库和模型现有平铺 OR 不改动，历史及保存配置未迁移。工作台 v2 首轮开放普通组和生命周期组。

## Windows Lite Shared 实跑

在新建的合成 profile 中测试真实 Lite Core 与 Host，共用一张 SQLite 数据库。使用现有 Windows 夹具的启动、就绪和进程清理逻辑。先运行冻结版，再停止两进程并在同一 profile 上运行本轮 Core／Host。测试语料包含 1,205 份目标库主件、另一个库中的对照文档、普通标签和已核验的生命周期事件。真实库未接入。

| 项目 | 结果 |
| --- | --- |
| 冻结版复现 | 工作台入口忽略 `tag_filter` 并返回 1,205 份的总计，响应没有 v2 确认 |
| 组内 OR、组间 AND | 「采购或内控，并且有效」返回 2 份，两份都在无筛选列表的第二页。筛选后两份都在第一页，有效状态统计为 2。附着了旧治理标签的过期或无可信状态文档没有混入 |
| v1 | 两版的原生知识库 `tag_ids` OR 都返回同样 4 份。扩展桥的旧 `tag_scopes` 定向用例通过 |
| 清空、零命中 | 清空返回 1,205 份。同库有效但未关联的标签返回总数 0 |
| 严格校验 | 跨库标签、错组、软删、显式空组、未知组、重复字段和 v1/v2 混传均返回 400。直接请求未配置知识库返回 403 |
| 构建页面 | 关闭隔离浏览器的首次使用引导后，通过真实工作台选中两个普通标签和一个生命周期标签，应用后页面展示 2 份，点击清空后恢复全库。请求和响应均由本轮 Core／Host 提供 |

分页性能在同一语料、相同 title 排序和每页 20 条的条件下测量。各请求先预热 5 次，再测 21 次本机 HTTP 端到端延迟，单位为毫秒。

| 请求 | 冻结版 P50／P95 | 本轮 P50／P95 |
| --- | --- | --- |
| 无筛选，第 1 页 | 12.49／34.70 | 18.66／36.25 |
| 无筛选，第 2 页 | 12.10／33.07 | 20.20／39.93 |
| v2，组合两组，第 1 页 | 无此协议 | 15.20／37.33 |

这是最终一次本机小样本对照。两页无筛选请求的 P95 都有上升，两次实跑的分页延迟有波动。生产语料规模与并发性能仍待测。

| 命令 | 结果 |
| --- | --- |
| 扩展目录 `go test -mod=readonly ./management ./taggov -run 'TestWorkbench\|TestRetrievalTagScope' -count=1` | 0。覆盖组合筛选、工作台分页和原检索标签范围 |
| 扩展目录 `go build -mod=readonly -o D:/LanRAG-Next/tmp/tg05-results/extension-host.exe ./cmd/extension-host` | 0 |
| 根目录 `go build -mod=readonly -tags 'lite,sqlite_fts5,production' -ldflags '-X github.com/Tencent/WeKnora/internal/handler.Edition=lite' -o D:/LanRAG-Next/tmp/tg05-results/core.exe ./cmd/server` | 2026-12-04 在同一工作区用原参数复跑，自然退出 0。`go version -m` 退出 0，复核 Lite 构建标签、链接参数和 CGO 设置 |
| 前端目录 `npm test -- src/api/lifecycleTagFilters.test.ts src/views/lifecycle/component.test.ts src/i18n/localeKeyAudit.test.ts` | 0，58 项通过 |
| 前端目录 `npm run type-check`、`npm run build -- --outDir D:/LanRAG-Next/tmp/tg05-results/web-final` | 均为 0。构建有循环分块及大文件提示 |
| Windows 探针 `python -B D:/LanRAG-Next/tmp/tg05-results/probe.py --browser` | 0。真实 Core／Host、同语料性能对照和构建页面的应用与清空通过 |

Core 使用冻结候选的 SQLite 头文件，`CGO_ENABLED=1`，`CGO_CFLAGS=-I D:/LanRAG-Next/tmp/nsis-1283639a/payload/build-include -Wno-deprecated-declarations`。首轮在产物写出后中断等待，未记录自然退出码。复跑产物的 SHA-256 与首轮实跑产物一致，均为 `8a059a3121134c598967648a726ecd79ec81e693ccd50db71a6dc7fe35404ccf`。测试使用本机依赖，临时 Node 堆设置、原始日志、探针和 profile 留在本机忽略目录。本轮未执行全量回归、TG-05 安装版或干净 Windows NSIS。

## 扩展到其他入口前的授权评审

| 入口 | 建议的最小 Core 接入点 | 兼容与越权验证 |
| --- | --- | --- |
| 原生知识库列表 | `internal/handler/knowledge.go` 接收可选 `tag_filter`，`internal/types/knowledge.go` 为 `KnowledgeListFilter` 加可选的 `MatchedDocumentIDs`，`internal/application/repository/knowledge.go` 把已授权的候选交集用于计数和分页。通过现有本机桥接复用 Host 的标签分类与状态核验 | 候选字段区分缺省与已解析为空。在相同文档粒度和授权范围核对标题、文件夹筛选、分页及总数。拒绝跨库、软删和错组，验证旧 `tag_ids` 的 OR 与空选择 |
| RAG／Agent | `internal/handler/session/qa.go` 与 `internal/types/search.go` 接收可选的按库 v2 选择，字段沿用 `tag_filter.version` 和 `tag_filter.groups`。`internal/application/service/session_knowledge_qa.go`、`internal/extensionbridge/tag_scope.go` 透传给 Host。Agent 非会话消费者须先核对入口是否共享同一解析路径 | 缺省保留原 `tag_ids/tag_scopes` 平铺 OR 和历史回放。先执行原生授权，结果只做减法，再通过 M2。对照直接检索与 Agent 候选，验证共享库的有效租户、越库拒绝和空交集不回退 |

以上入口待用户批准后单独复核字段与调用链。本轮授权限定现有工作台的两个 Core 文件和可选 `tag_filter`。
