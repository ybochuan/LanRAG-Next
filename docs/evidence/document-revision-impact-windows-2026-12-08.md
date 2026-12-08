# 文档工作台换版影响

2026-12-08 在 Windows `D:\LanRAG-Next` 实施。分支为 `sync/v0.9.1`，开始及结束时 HEAD 为 `9956d0048d2ed281603d8144d296948ad1215122`，`git describe` 为 `batch6-174-g9956d0048`。起始工作树干净。

## 源码

- 工作台的原任务页签 `tab=reviews` 新增「换版影响」分组。每条展示待检查文档、来源到目标的方向及关系类型、旧依据版本、替代版本和检查理由。「依据版本已变化」沿用独立原因 `basis_version_changed`，表示原关系还固定指向旧版，需检查新版是否改变引用依据。
- 沿用 Core 的知识库授权和 `GET /api/v1/knowledge-bases/:id/lifecycle/business/relation_list`，由 Host 处理 `state=workbench-revision-impact`。原模式的响应继续是关系数组，换版筛选返回 `{items,total}`。直接关系来自原工作台记录集合，使用已确认关系和当前有效的补充声明。只查当前库内以旧版为目标的关系。正式发布采用修订提案的 `published_at` 及完成状态，并核对同库 `supersedes` 关键边、旧版本和替代文档身份。已完成后又被替代的发布仍有历史发布凭据，直接替代边仍可作为原引用的复核依据。
- 读取按 Core 已授权库限定范围。Host 在只读 Native/扩展快照中批量校验关系来源、旧目标和替代版本所属文档，已软删、缺失或尚未正式发布的端点在计数前排除。生命周期已被替代的旧版依然可作为有权限读取的关系记录端点。按关系 ID 和直接替代版本 ID 稳定排序，数据库分页。页面用响应总数翻页，并通过现有 `relationEndpoint` 和 `record` 深链打开原关系。
- 变更限 Host 读查询、前端任务分组及原关系入口。发布流程、关系绑定、核心接口、迁移均无变更。

## 自动化

先复现三处缺口。现有 `relation_list` 收到新状态后仍返回普通数组，第一页会带出软删端点。任务页没有换版查询。关联工作区初次挂载时恢复了 `relationEndpoint`，却未读取深链中的 `record`。三项新增定向用例先失败后通过。

| 命令 | 退出码 | 结果 |
| --- | ---: | --- |
| `extensions/` · `go test -mod=readonly ./management -run '^TestWorkbenchRevisionImpactListsReadableFixedReferencesAfterPublication$' -count=1 -v` | 0 | 缺发布、发布中、缺替代边时均为空。正式发布后覆盖候选、撤销、草稿、跨库、反向及无关记录、错绑版本、不可读来源／旧目标／替代端点、总数、两页不漏不重、原记录仍锁旧版本。使用独立 SQLite 夹具。 |
| `extensions/` · `go test -mod=readonly ./management ./business ./host -count=1` | 0 | 三包通过。 |
| `extensions/` · `go test -mod=readonly ./... -count=1` | 0 | 扩展全量通过，无测试的包按 Go 输出标记。 |
| `extensions/` · `go build -mod=readonly ./...`、`go vet -mod=readonly ./business ./management ./host`、`gofmt -l .`、`python scripts/check_module_boundary.py` | 0 | 构建、静态检查、格式与边界通过。Go module 为 `D:\LanRAG-Next\extensions\go.mod`，无活动 workspace。 |
| `frontend/` · `npm.cmd test -- src/views/lifecycle/component.test.ts src/views/business/component.test.ts` | 0 | 80 通过。含服务端总数、翻页、原关系深链及固定版本读取。 |
| `frontend/` · `npm.cmd test` | 0 | 2725 通过，2 跳过，0 失败。Windows PATH 使用 Git for Windows 的 Bash。 |
| `frontend/` · `npm.cmd run check-i18n`、`npm.cmd run type-check` | 0 | 六语键集及消息语法 16 项通过，`vue-tsc --build` 通过。 |
| `frontend/` · `npm.cmd run build -- --outDir D:\LanRAG-Next\tmp\revision-impact-20261208\candidate-web` | 0 | `EDITION=lite`，7399 模块。Vite 报告 Mermaid 与高亮分块的循环依赖及体积提示。 |
| 仓库根 · `go build -mod=readonly -trimpath -tags desktop,sqlite_fts5,production -ldflags <Lite 元数据> -o <候选目录>/LanRAG Desktop.exe ./cmd/desktop` | 0 | Windows Lite Core 构建通过，CGO 开启并使用 SQLite 头文件。 |
| `extensions/` · `go build -mod=readonly -trimpath -ldflags=-H=windowsgui -o <候选目录>/extension-host.exe ./cmd/extension-host` | 0 | Windows Host 构建通过。 |

## Windows 隔离实测

从当前安装 profile 以 SQLite `mode=ro` 读取快照。在独立 `LOCALAPPDATA` 运行本轮 Core、Host 和候选 Web，仅对隔离副本设置临时登录口令。使用原有 `WB-2026206-acceptance`（`468bdeb9-67f6-4211-98b6-7919ccde7bda`）中的关系与发布事实，未重传或再次发布。源库文件和 WAL 的 SHA-256 前后一致。隔离候选的 Core `/health` 与 Host `/readyz` 均为 HTTP 200，Core 首页响应 SHA-256 与候选 Web 一致。

| 请求或操作 | 结果 |
| --- | --- |
| 未登录请求同一换版清单 | HTTP 401 |
| 登录后查询 `relation_list?state=workbench-revision-impact&page_size=1&page=1` | HTTP 200，`total=1`，唯一一行是 `REL-20261207-A-notice.txt` → `REL-20261207-B-manual-old`。旧依据 `e7cfa658a39132d3ff2d9ab718eb457d`，直接替代版本 `e35bf542dd2f469fa75376caec56f7eb`。 |
| 同条件查询第 2 页 | HTTP 200，`total=1`，`items=[]`。 |
| 现有 `related?state=workbench-relations` 带 A 的 `document_id` 和关系 ID | HTTP 200，关系 `89659e1e81584bd1a2ba21f95cdad78b` 仍为 revision 2，`target_version_id=e7cfa658a39132d3ff2d9ab718eb457d`，`review_reason=target_inactive`。结束后在隔离副本和源库只读复核，关系仍为 active、revision 2 和原固定版本。 |
| 隔离 Chrome 加载候选 Core 提供的 Web | zh-CN 显示「依据版本已变化」，en-US 显示 “Referenced version changed”。两语均核对旧版、替代版和引用方向。点击「查看原关系」后断言 URL 带原关系 ID，详情呈现同一 ID 及旧版 ID。 |

原始请求断言及 DOM 证据保存在忽略目录 `tmp/revision-impact-20261208/probe-results.json`。通过请求和 DOM 核验，无逐步截图。

## 候选与本机基线

候选位于 `D:\LanRAG-Next\tmp\revision-impact-20261208\portable`。当前安装目录为 `%LOCALAPPDATA%\Programs\LanRAG Lite`，是本轮对照基线。

| 产物 | 候选 SHA-256 | 当前安装 SHA-256 |
| --- | --- | --- |
| `LanRAG Desktop.exe` | `dce42a626d0725d5bfc458c64ff50a9c39ee535f32f7720be614218bbe4903b0` | `e80b178229640bb5a88b559f7da77de9818e9d4e4e222ccd27ed424e846f25a9` |
| `extension-host.exe` | `494e6079560bf4e6f4a50a0332e9d3fac24db9078ff960ea7b2c464096999cb6` | `26043f726c981f17d5469ad4ab7abed18a8b1851b1804c6c0757457ba458ab38` |
| `resources/web/index.html` | `2f1c738b1e15acfe7861650c9f4dc6f2ff0b2926538d42bc2ce058276b8cf512` | `923ad0d30ee83eb0c9942de9b1a6d875bd7269dceefb328cfd0bffef35404482` |

安装版 `resources/web/config.js` 保持 `85053dd60cb9baffa44129df795600fee336d7564e48dd2482c6ef8f0501d28c`。候选运行在隔离目录，未覆盖安装文件或运行配置。

## 未验证事项

- 实际验收库只有一条已完成样本。发布前、草稿、撤销、不可读端点及有多条合格记录的分页用 SQLite 夹具验证，现场没有为增加样本而写入原库。
- 隔离原生 WebView2 已启动但未建立调试连接。页面行为在加载同一候选产物的隔离 Chrome 核验，当前安装版 WebView2 与安装升级未点验。
- 未做条款级影响核验或历史正文恢复。未运行上游根模块 Go 全量测试或打包安装器。
