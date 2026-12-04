---
verified_at: 2026-12-04
status: 跨库关系、补充声明、文档详情、历史活动、业务族关系／历史／活动与继承附件读取权限隔离通过
---

# TG-06 跨库关系读取权限回归

源码基线为 `32e627b34d63e0a6e19dbef1beb110e4419cc0f5`。未修复对照复用上一轮 `5475f8dd` 的 Core 和 Host，两提交之间没有运行时代码差异。修复候选由基线加本轮工作区改动构建。三组运行均使用 Windows Lite、真实 Core 和 Host 以及 Shared 单库临时 profile。每组独立注册合成拥有者、共享读者、两个文档库，并植入一条跨库修订关系和一条同库关系。授权与撤销走原生 API，前后沿用同一读者令牌。

## 结果

| 检查 | 修复前 | 修复候选 |
| --- | --- | --- |
| 共享撤销后，直接读来源库／对端库 | 200／403 | 200／403 |
| 通用关系清单、文档工作台关系清单 | 200，返回对端库、文档、版本和关系 ID | 200，均无对端标记 |
| 跨库图 `relations-cross` | 200，返回对端库、文档、版本、标题和跨库边 ID | 200，无对端标记 |
| 按关系 ID 排序，每页 1 条 | 撤销后仍先返回跨库关系 | 撤销后第一页返回同库关系，第二页为空 |
| 拥有者在撤销后读跨库关系 | 可见 | 可见 |
| 请求自行提供可读库参数 | 仍可读到已撤销关系 | 空结果 |

未修复对照脚本退出 1，命中预期失败。修复候选脚本退出 0。旧 Core 搭配修复后的 Host 也退出 0，此组合在共享有效时只显示同库关系，原生对端库的直接读取仍服从原有权限。

Core 仅改获准的 `internal/handler/extension_lifecycle.go` 和 `internal/extensionbridge/management.go`，字段为 `readable_knowledge_base_ids`。范围取自每次请求的现有原生授权，Host 再与同租户配置范围求交。关系查询在分页或候选限制前筛选两端，跨库图在边数限制和节点、标题查询前筛选。业务层定向测试另覆盖拒绝读取无授权的现行关系、撤销后的历史关系和关系操作回执，以及在版本核验前排除未授权对端。

## 复跑

两份候选构建自然退出 0。下列命令从隔离分支根目录运行，复用上一轮 SQLite 头文件、字典和 Web 产物。

```powershell
$bin = 'D:/LanRAG-Next/tmp/tg06-access-20261204'
$previous = 'D:/LanRAG-Next/tmp/tg05-regression-20261204'
$payload = 'D:/LanRAG-Next/tmp/nsis-1283639a/payload'
$web = 'D:/LanRAG-Next/tmp/tg05-results/web-final'
$env:GOWORK = 'off'
$env:GOPROXY = 'off'
$env:GOSUMDB = 'off'
$env:GOTELEMETRY = 'off'
$env:CGO_ENABLED = '1'
$env:CGO_CFLAGS = "-I $payload/build-include -Wno-deprecated-declarations"
go build -mod=readonly -tags 'lite,sqlite_fts5,production' -ldflags '-X github.com/Tencent/WeKnora/internal/handler.Edition=lite' -o "$bin/core.exe" ./cmd/server
go test -mod=readonly -tags 'lite,sqlite_fts5,production' ./internal/extensionbridge ./internal/handler -run 'Test(Management|ExtensionLifecycle|ShareManagementRequiresShareOfPathResource)' -count=1 -v
Push-Location extensions
$env:CGO_ENABLED = '0'
Remove-Item Env:CGO_CFLAGS
go build -mod=readonly -o "$bin/host.exe" ./cmd/extension-host
go test -mod=readonly ./business ./taggov ./lifecycle ./management ./lineage -run 'Test(FamilyWorkspace|FamilyMemberChangeQueuesProjection|BusinessFamilyProjection|CrossKnowledgeBase|RelationProjection|RelationTypesIncludesCrossKB|AttachmentEffective|OverviewAttachment|GraphRelationsCross)' -count=1 -v
python -B scripts/check_module_boundary.py
Pop-Location
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$previous/host-5475f8dd.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/baseline-e2e"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$bin/core.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/candidate-e2e"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/legacy-core-e2e" --expect-root-only
```

| 产物 | SHA-256 |
| --- | --- |
| Core | `839e1a3515fc0e44c3b0f938a6ccca727ed4c0a3a4e74aa0dd1b85137c86db2e` |
| Host | `630d5ce460ee0793fca837be3eb2b82861ca4f77560b1a5d952cc7ff95800ec8` |

Core 定向测试、扩展 15 项定向测试、模块边界检查和台账生成校验均退出 0。扩展目录的 `go build -mod=readonly ./...` 与 `go vet -mod=readonly ./...` 均退出 0。

扩展全量 `go test -mod=readonly ./... -count=1` 退出 1。失败集中在两项反馈修订测试，均在 Windows 文件替换处返回 `The handle is invalid`。

| 包 | 失败用例 |
| --- | --- |
| `./business` | `TestReviewedCorrectionPublicationReplacementAndMarkdown` |
| `./corrections` | `TestCorrectionUpgradeBridgeManagementAndRetention` |

用 `git archive --format=tar HEAD extensions` 提取基线。在基线与候选的 `extensions/` 下依次运行 `go test -mod=readonly ./business -run '^TestReviewedCorrectionPublicationReplacementAndMarkdown$' -count=1` 和 `go test -mod=readonly ./corrections -run '^TestCorrectionUpgradeBridgeManagementAndRetention$' -count=1`。测试沿用相同 Windows、Go 及 CGO 配置。两项用例在基线和候选均退出 1，均在相同行报告无效句柄，属于既有 Windows 测试问题。

原始 `report.json` 与 Core／Host 日志位于 `$bin` 的各组临时目录。第二轮已覆盖独立补充声明、文档详情和文档活动，见下文「第二轮」。仍未验证项见该节末尾。

## 第二轮：补充声明、文档详情、继承附件与历史活动

第一轮已收口关系清单、工作台关系清单和跨库图。本轮把同一套逐请求可读范围延伸到独立补充声明、文档详情、附件列表和文档活动，并补上补充声明写入的保护。Core 仍只改获准的 `internal/handler/extension_lifecycle.go` 和 `internal/extensionbridge/management.go`：可读范围解析扩展到 `supplements`、`put_supplements`、`document`、`put_annotations`、`business_attachment_list`、`business_attachment_preview`，并整体移到授权、校验和文档归属检查之后，被拒绝的请求不再列举租户知识库。Host 只在管理视图层过滤，`dependencies.LoadTx` 及生命周期、来源、检索、复核判定仍使用完整依赖闭包。响应不新增「已过滤」标记或计数。

### 结果（撤销对端共享后，同一读者令牌）

| 入口 | 修复前 | 修复候选 | 旧 Core 搭配新 Host |
| --- | --- | --- | --- |
| 独立补充声明 `supplements` | 200，返回对端库、文档、版本 ID | 200，无对端标记，保留本库父项与 `configured` | 200，仅本库 |
| 文档详情 `documents/:id` | 200，依赖评估返回对端库、文档、版本 ID | 200，无对端标记 | 200，仅本库 |
| 文档活动 `business/related` state=`workbench-activity` | 200，返回跨库关系 ID | 200，仅同库关系审计 | 200，仅本库 |
| 关系清单、工作台关系清单、跨库图 | 同第一轮 | 同第一轮 | 同第一轮 |
| 拥有者读同一批入口 | 可见 | 可见 | 仅本库 |
| 附件列表 `business/attachment_list`（本轮夹具无原生附件元数据） | 400 | 400 | 400 |

未修复对照退出 1，修复候选退出 0，旧 Core 搭配新 Host 退出 0。三组使用同一合成夹具；本轮另植入两条关系审计行，使文档活动视图真正返回记录。共享有效时，修复候选的六个入口均返回对端标记，说明过滤只作用于撤销之后。

### 写入保护与发布顺序

- 补充声明编辑器会回传当前可见的父项列表，因此读取过滤后若仍允许写入，会静默删除调用者不可读的跨库父项。`put_supplements` 现在在当前声明含有不可读父项时返回 409 `revision_conflict`，不写库；父项全部可读时行为不变。这是本轮新增的写入规则。
- 新 Core 搭配旧 Host 时，六个管理入口全部返回 400 且无数据，脚本退出 1；原生直接读与令牌稳定性不受影响。旧 Host 以 `DisallowUnknownFields` 拒绝未知字段 `readable_knowledge_base_ids`，因此发布顺序必须先 Host 后 Core。

### 复跑

```powershell
# 构建与第一轮相同；扩展侧另加两项定向测试
go test -mod=readonly ./management -run 'Test(SupplementAndDocumentViewsHideUnreadableParents|SupplementWriteRefusesUnreadableParents)' -count=1 -v
go test -mod=readonly ./attachmentworkbench ./management -count=1
# 端到端四组，参数与第一轮相同，仅替换 --core、--host 与 --output
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$previous/host-5475f8dd.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run5-baseline"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$bin/core.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run5-candidate"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run5-legacy-core" --expect-root-only
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$bin/core.exe" --host "$previous/host-5475f8dd.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run6-newcore-oldhost"
```

| 产物 | SHA-256 |
| --- | --- |
| Core（本轮） | `110a609ec0bcf3d0d0bccd2a711ad0b56cbe22270451d4bad4f9ccc52c7760f0` |
| Host（本轮） | `9738f81133a2b1a942ccc38d6b5d4ee407872906e1e27e4f85da8a98a21edc91` |

### 本轮验证命令与退出状态

| 命令 | 退出状态 |
| --- | --- |
| `gofmt -l .`（extensions） | 无输出 |
| `go build -mod=readonly ./...`（extensions） | 0 |
| `go vet -mod=readonly ./...`（extensions） | 0 |
| `go test -mod=readonly ./management` 两项可读范围定向测试 | 0 |
| `go test -mod=readonly ./attachmentworkbench ./management -count=1` | 0 |
| `python -B scripts/check_module_boundary.py` | 0 |
| Core 定向测试 `Test(Management|ExtensionLifecycle|ShareManagementRequiresShareOfPathResource)` | 0 |
| 端到端 基线／候选／旧 Core／新 Core 旧 Host | 1／0／0／1 |

### 仍未验证

- 继承附件：本轮夹具没有原生附件元数据，该入口在四组运行中均返回 400 `invalid_configuration`；第四轮补齐夹具后已端到端覆盖，见下文「第四轮」。本轮改动是把附件列表的关系读取改为按可读范围查询。
- 业务族工作区的关系、历史、活动视图已在第三轮端到端覆盖，见下文「第三轮」。
- 业务族完整写入与投影、多知识库规模下的查询性能、安装版和真实数据仍未执行。

## 第三轮：业务族关系、历史与活动

第二轮的夹具没有业务族记录。本轮为来源库植入一个业务族（成员为来源文档、同库邻居和一名已移除成员）、两条非现行关系（跨库与同库各一条）和一条由对端库拥有并指向来源库的关系，并补齐关系与业务族审计行，使业务族工作区的五个视图都返回记录。Core 的可读范围解析对 `business_family_workspace` 只覆盖 `relations`、`history`、`activity`；`members` 与 `removed` 按构造只含本库成员。

### 结果（撤销对端共享后，同一读者令牌）

| 视图 | 修复前 | 修复候选 | 旧 Core 搭配新 Host |
| --- | --- | --- | --- |
| 业务族关系 `state=relations` | 200，仍返回对端库拥有的关系和跨库关系 | 200，仅同库关系与同库补充声明行 | 200，仅本库 |
| 业务族历史 `state=history` | 200，仍返回跨库历史关系 | 200，仅同库历史关系 | 200，仅本库 |
| 业务族活动 `state=activity` | 200，仍返回跨库关系审计行 | 200，仅业务族与同库关系审计行 | 200，仅本库 |
| 业务族成员 `state=members` | 200，两名成员 | 200，两名成员不变 | 200，两名成员 |
| 业务族已移除 `state=removed` | 200，一名成员 | 200，一名成员不变 | 200，一名成员 |

未修复对照退出 1，修复候选退出 0，旧 Core 搭配新 Host 退出 0。修复候选九项检查全部通过。未修复对照的 `revoked_peer_hidden`、`filter_before_pagination`、`client_cannot_widen_authority` 和 `family_relations_scoped` 为假，即撤销后业务族三个视图仍暴露对端关系与对端关系审计行。关系清单分页在本轮扩为五条关系：撤销前按关系 ID 依次为跨库、对端拥有、跨库历史、同库历史、同库，撤销后第一页为同库历史、第二页为同库关系、其后为空。

夹具说明：业务族关系视图还会返回一条同库补充声明行 `supplement:<声明 ID>:<父文档 ID>`，撤销前后都在。跨库补充声明父项需要 `ext_supplement_cross_edge_facts` 记录，本夹具未植入，因此该行没有出现在业务族视图；跨库补充声明的撤销行为由第二轮的独立补充声明入口覆盖。

### 复跑

```powershell
# 构建与前两轮相同，二进制未重新构建
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$previous/host-5475f8dd.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run8-baseline"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$bin/core.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run8-candidate"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run8-legacy-core" --expect-root-only
```

| 产物 | SHA-256 |
| --- | --- |
| Core（与第二轮相同） | `110a609ec0bcf3d0d0bccd2a711ad0b56cbe22270451d4bad4f9ccc52c7760f0` |
| Host（与第二轮相同） | `9738f81133a2b1a942ccc38d6b5d4ee407872906e1e27e4f85da8a98a21edc91` |

| 命令 | 退出状态 |
| --- | --- |
| `python -B -m py_compile extensions/scripts/tg06_relation_access_e2e.py` | 0 |
| 端到端 基线／候选／旧 Core | 1／0／0 |

## 第四轮：继承附件

第三轮的夹具没有原生附件元数据，附件列表在所有运行中都返回 400。本轮重写夹具：版本事实改由真实原生快照产生。`seed_documents` 只植入原生 `knowledges`、一条 `ready` 的 `chunks`、生命周期事件与 current，不再预置 `ext_lineage_node`、`ext_document_version_family` 和 `ext_document_version`；脚本随后用拥有者令牌逐个调用 `business/related`，由 bridge 真实执行 Refresh，再从 `ext_document_version_family.current_version_node_id` 读取版本头，用于跨库边、关系行和补充声明。来源文档另植入一个同库附件子文档（`folder_path='附件'`，metadata 含 `is_attachment`、`parent_document_id`、`attachment_import_id`、`attachment_sha256`）和一条 `ext_attachment_links`（`evidence_kind='upload_receipt'`、`submitted=1`）。附件列表因此成为受检视图，检查项扩为十项。

### 结果（撤销对端共享后，同一读者令牌）

| 入口 | 修复前 | 修复候选 | 旧 Core 搭配新 Host |
| --- | --- | --- | --- |
| 附件列表 `business/attachment_list` | 200，返回同一附件条目，无对端标记 | 200，返回同一附件条目，无对端标记 | 200，返回同一附件条目 |
| 其余十一个入口 | 同第三轮 | 同第三轮 | 同第三轮 |

附件条目在撤销前、撤销后和拥有者视角完全一致：`relation_type=attachment_of`、`managed=true`、`state=current`、`mapping_status=unmatched`、`parse_status=completed`、`revision=0`，父文档为来源文档。响应只含 `parent_id`、`parent_version`、`parent_file_name` 与该条目，不含对端库、文档、版本、标题或关系标记。

未修复对照退出 1，修复候选退出 0，旧 Core 搭配新 Host 退出 0。修复候选十项检查全部通过，撤销后十二个视图全部 200 且无对端标记，拥有者仍可见跨库关系，请求自带的可读库参数仍返回空结果。未修复对照的 `revoked_peer_hidden`、`filter_before_pagination`、`client_cannot_widen_authority` 和 `family_relations_scoped` 为假；其附件列表本身不泄漏，因为该响应按构造只含本库数据，真正的差别在关系读取是否按可读范围查询。

夹具副作用：附件子文档在关系清单和业务族关系视图中多出一条同库关系行 `attachment:<附件 ID>`，撤销前后都在，分页期望随之更新。撤销前按关系 ID 依次为跨库、附件、对端拥有、跨库历史、同库历史、同库；撤销后第一页为附件行、第二页为同库历史、第三页为同库关系，其后为空。

定向测试 `TestRelatedFilesUsesScopedRelationRead` 直接调用 `relatedFiles`：`Scope.ReadableKBs` 非空时改走 `QueryRelatedWithin` 并透传可读库；只有旧读取器或可读集合为空时仍走 `QueryRelated`，内部通知路径行为不变。

### 复跑

```powershell
# 构建与前三轮相同，二进制未重新构建
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$previous/host-5475f8dd.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run11-baseline"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$bin/core.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run11-candidate"
python -B extensions/scripts/tg06_relation_access_e2e.py --core "$previous/core-5475f8dd.exe" --host "$bin/host.exe" --resources "$payload/LanRAG Lite/resources" --web $web --output "$bin/run11-legacy-core" --expect-root-only
```

| 产物 | SHA-256 |
| --- | --- |
| Core（与第二、三轮相同） | `110a609ec0bcf3d0d0bccd2a711ad0b56cbe22270451d4bad4f9ccc52c7760f0` |
| Host（与第二、三轮相同） | `9738f81133a2b1a942ccc38d6b5d4ee407872906e1e27e4f85da8a98a21edc91` |

| 命令 | 退出状态 |
| --- | --- |
| `gofmt -l .`（extensions） | 无输出 |
| `go build -mod=readonly ./...`（extensions） | 0 |
| `go vet -mod=readonly ./...`（extensions） | 0 |
| 扩展定向测试（含 `TestRelatedFilesUsesScopedRelationRead` 与两项可读范围测试） | 0 |
| `go test -mod=readonly ./management ./attachmentworkbench -count=1` | 0 |
| `python -B scripts/check_module_boundary.py` | 0 |
| `python -B -m py_compile extensions/scripts/tg06_relation_access_e2e.py` | 0 |
| 端到端 基线／候选／旧 Core | 1／0／0 |

### 仍未验证

- 附件预览 `business_attachment_preview` 需要写权限和真实存储字节（`md5 == file_hash` 且格式可解析），本轮未执行。
- 业务族完整写入与投影、多知识库规模下的查询性能、安装版和真实数据仍未执行。
- 扩展全量 `go test -mod=readonly ./... -count=1` 仍退出 1，两项反馈修订测试在基线与候选上均复现相同的 Windows 无效句柄错误。
