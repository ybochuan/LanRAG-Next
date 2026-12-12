# AgentRAG Task Backlog

> 状态汇总由 [STATUS.md](STATUS.md) 生成；本文件保留任务条目与验收事实，条目状态以本文件为准。

> 项目定位：本项目以单用户 WeKnora Lite 为宿主开发扩展（本机单租户、单账号）；多人协作、第二账号撤权与跨租户共享只在多人部署时补验。


**QA-SELECTED-DOWNLOAD-2026-12-12（已随联合版安装；隔离复验 54/54）**：单选主制度且明确要下载时补当前、已绑定且可授权下载的附件卡；不扩大正文范围、不认作必填。保留第一轮 51/54 及锁/重排异常。见[实测证据](docs/evidence/windows-qa-selected-attachment-2026-12-12.md)。

**QA-REL18-2026-12-12（已随联合版安装；真实模型待验）**：18 类关系按业务语义参与问答；保留原生检索和授权边界，补充通知共用已生效声明与固定版本校验。22 文件逐字节核对，验收工具 43 项复跑通过；分项联调见下一条。见[实现与证据](docs/evidence/windows-qa-relation18-source-2026-12-12.md)与[验收矩阵](extensions/eval/goldset/relation18-qa.md)。

**QA-REL18-E2E-2026-12-12（Windows 双进程已分项点验，非真实模型）**：普通问答、Agent、直接 MCP 的 18 类逐项证据已归档；跨库及补充 42/42、正式修订与拆分 27/27、派生与转换 21/21；保留单文件附件卡差异、合并无发布写入口及 SQLite 锁记录。详见[Windows 联测证据](docs/evidence/relation18-windows-2026-12-12/README.md)。

**WLT-QA-JOINT-2026-12-12（已原位升级日用版，服务与安装资源核验通过）**：托盘统一界面、关系问答、补充资格和单选主件附件卡已同包，NSIS 解包 883/883；解包资产的托盘前端与附件选择器回归通过。已覆盖日用版，实际服务和单图标核对通过；正式全局问答及原生托盘交互待验。见[联合安装包与点验清单](docs/evidence/windows-lite-tray-qa-combined-2026-12-12.md)。

**WLT-UI-2026-12-12（已安装，原生交互待验）**：关闭和退出统一为 TDesign 弹窗；独立 Windows 托盘菜单读取项目主题令牌、六语文案和动效配置，仍保留故障回退。21 项 Windows 托盘测试、2 项安装锁测试及前端全量通过；通知区位置、失焦、混合缩放及真实唤回待验。见[验收证据](docs/evidence/windows-lite-tray-ui-2026-12-12.md)。

**WLT-2026-12-12／Windows Lite 单托盘（已随联合版安装）**：关闭后台运行、同一窗口唤回、明确退出及安装维护互斥；托盘 12 项、安装入口 2 项、竞态及模块边界检查通过。原位升级及唯一托盘图标已核对；原生交互、Explorer 恢复及卸载占用保护待验。见 [设计](docs/design/LanRAG-Lite-Windows-Tray-v1.0.md) · [验收与回滚](docs/evidence/windows-lite-tray-2026-12-12.md)。

**AgentRAG MCP 两工具回归（2026-12-10）**：关联查询保留会话授权、当前两端版本和生命周期复核；回归覆盖跨库补充通知及失效关联挤占有效关联。现行审批、明确查旧版、有效补充与附件三题已准备，真实模型待跑。见 [MCP 三题验收](extensions/eval/mcp/README.md)。

## Windows Lite 晚间补丁与验收（2026-12-11）

| 任务／状态 | 范围 | 验证与待验 |
| --- | --- | --- |
| WLE-MULTIKB／Windows 便携候选整链 17/17 通过 | 原生全局检索、按库核对、主制度绑定附件、跨库正式关联、从已审定勘误反查 | Windows Lite 实测普通问答与 Agent；真实 Embedding、Reranker、DocReader，Chat 为受控夹具。日用安装、真实 Chat、WebView2 与规模性能待验。[整链验收](docs/evidence/windows-global-qa-acceptance-2026-12-12.md) · [首轮按库核对](docs/evidence/windows-lite-multikb-evidence-2026-12-11.md) |
| WLE-HOST／真实 Windows Core 对照已测 | 前四份 Host 补丁对照仅多第 5 份的候选，隔离 Shared SQLite，万文档目录 | 空闲和并行原生导入各重复两轮。全部 200 页／10,000 条观察一致，无权限库不阻塞健康库。对账缩短约 52.6%–55.5%，并行导入对照 21/24、候选 24/24。[Windows 实测](docs/evidence/windows-real-core-host-reconciliation-2026-12-11.md) · [此前夹具与构建](docs/evidence/windows-evening-patches-2026-12-11.md#host-对账与性能) |
| WLE-PREFS／Windows 路径断言基线已复现 | 同一 Windows 环境对照四项 `prefs_test.go` | 冻结基线与工作区候选均退出 1，四项失败一致。[路径对照](docs/evidence/windows-real-core-host-reconciliation-2026-12-11.md#windows-桌面路径断言) |
| WLE-REVIEW／正式铃铛与合成 Shared 重启验证通过 | 原生铃铛、Shared 到期通知与重启去重 | 实装日用 profile 左下铃铛已确认，无到期样本。同载荷原生合成 profile 到期通知可见，重启后仍为同一条已投递通知。[本轮原生证据](docs/evidence/windows-lite-inplace-upgrade-2026-12-11.md#原生-webview2-与验收样本) |
| WLE-UPSTREAM／候选桌面 Core SSE 已测 | #6433 本地日历分组和 #6848 桌面请求头／空闲连接预算 | 既有 Edge 日期分组通过。本轮实际候选桌面 Core 配合回环模型夹具收到两段与终态，真实模型及 WebView2 流式呈现待验。#6717 跳过。[原生证据](docs/evidence/windows-nsis-candidate-2026-12-11.md#从候选解包载荷启动的原生验收) |
| WLE-ATTACH／原生合成下载历史已测 | 附件补标、问答卡、换版、解析进度、下载历史、刷新、分页、待办批读 | 固定 ID 的原件字节与缺件拒绝已测；同载荷合成历史显示旧版号，打开缺件有提示。真模型三题待验。[本轮实装与合成证据](docs/evidence/windows-lite-inplace-upgrade-2026-12-11.md#原生-webview2-与验收样本) · [此前夹具](docs/evidence/windows-evening-patches-2026-12-11.md#附件-0110) |
| WLE-NSIS／Windows 日用原位升级已验 | 正式 NSIS 原位安装、匹配回滚点、原生 WebView2 | 从 b731e0dc7 升级到 e61fc3bf6 加工作区源码的候选，882 个载荷文件匹配，Core／Host／Bridge 正常，2 库 56 篇及配置一致。干净首装与真实模型待验。[本轮实装和回滚](docs/evidence/windows-lite-inplace-upgrade-2026-12-11.md) |

## 原生标签治理专项（2026-12-02）

依据 [原生标签治理 v1.0](docs/design/LanRAG-Next-Native-Tag-Governance-v1.0.md)，首批按桌面 Lite 和文档库实施。保留原生标签和现有消费者，按库切换并退役旧全量替换写法。既有 ID 和历史 v1 OR 语义继续保留。

| 任务 | 源码 | 隔离验证 | Windows 安装版 | 真实数据对账 |
| --- | --- | --- | --- | --- |
| TG-00／盘点已记录 | 写入口和状态字典已盘点，`tag-shadow -inventory` 可检查目录、映射、关联、约束及 SQLite 消费者 | P5 Shared、Separate 离线样本均可读，文件摘要前后一致 | 待同批版本验收 | 当前 Shared 快照与 P6 停机备份均已只读核对；只读核对时当前库没有存量标签和映射，2026-12-06 主库已初始化 8 个治理标签与 8 条映射。旧备份第八码及 SQLite 外消费者待核对 |
| TG-01／配置和批量错配已验证 | SQLite 分类写入默认关闭。已有原生保护入口增加逐库白名单和多文档批量编辑版本校验 | 旧 Host 的全量写入、新 Host 的凭据错配、旧 Web 批量请求和新 Web 的未核验读均覆盖，人工和治理标签保留。[本轮证据](docs/evidence/native-tag-governance-round1-2026-12-03.md) | 隔离便携候选通过。干净 Windows NSIS 待验 | 本轮只读副本无目录身份冲突；2026-12-06 主库 13 篇已初始化七项目录并补标（10/10 附件） |
| TG-02／对账和恢复已接入 | `tag-shadow -reconcile` 已按文档和类别比较集合。分类写入和治理健康接口核验目录身份，来源未知、已改名和一 ID 多码的绑定进入阻塞 | Shared／Separate 双进程验证生命周期、业务族和关系两端，覆盖目录软删、旧阻塞队列重试、写入失败后重启和显式撤销。提交后响应丢失由定向测试覆盖 | 待 TG-04 | 只读快照有 6 份有效文档，七项目录均缺失，12 条生命周期投影阻塞；2026-12-06 主库目录初始化完成，outbox 42 条全 done、lifecycle 13 条全 active、无阻塞。其他旧库的身份认领待有来源证据后处理 |
| TG-03／只读入口已验收 | 三入口只读标识：知识库筛选、编辑、FAQ 与上传保留既有治理标签并锁定治理项，治理标签只读、不可切换也不提供创建；工作台健康面板先显示确认范围与阻塞数，阅读器显示状态来源并可跳转对应库文档的工作台详情，深链在所属库打开、跨库链接先切库、不劫持已打开视图。抽屉新增治理同步条带（关联状态、最近同步、受影响类别、未核验依据）与「查看治理健康」只读跳转，`extensions/outbox` 增加按文档聚合的 `LastSyncedAt` 只读查询，健康面板 `outbox` 增加按 `aggregate_id` 去重的 `blocked_documents` 并显示「涉及 n 份文档」。新增文案六语同步 | 前端定向回归覆盖保留既有治理关联、拒绝保留前缀、未核验状态与依据映射、跳转治理健康、切档丢弃旧读、健康面板范围与阻塞、深链不劫持视图；`npm run type-check`、`npm run build`、`npm run check-i18n`（16 项）退出 0，`npm test` 2685 项中 2680 通过、2 项跳过，3 项失败均为 cliIntegration 依赖 Git for Windows POSIX shell 的环境缺项 | 已安装 `b778fb4aa` 并核验（见 TG-04 记录） | 2026-12-06 主库真实数据对账完成（8 个治理标签、mapping 8、13 条 lifecycle 全 active） |
| TG-04／隔离候选与同机安装通过，干净 Windows 待验 | 按源账本推导拆库断言，保留版本和校验和、数据、FTS 与向量检查 | Shared 并发、停写、备份及另一个空白 Shared profile 的恢复通过。Separate 仅复测旧库迁移、拆回和原件保留。两项反馈修订测试 2026-12-03 在当前工作区和干净 `dbeab660` 上均以 `renameat` 无效句柄失败（保留为历史记录），2026-12-06 定向复跑通过（`business` 0.285s、`corrections` 0.196s，退出 0）。[本轮证据](docs/evidence/native-tag-governance-round1-2026-12-03.md#收尾复核) | 当前便携候选五项 SHA-256 复核一致。同机隔离安装、覆盖升级、卸载及 profile 保留已通过（非干净 Windows）；干净 Windows/VM 首装、跨发布版本升级（`b778fb4a`→当前）及卸载保留 profile 仍待验 | 本轮部署和对账限隔离 profile；2026-12-06 主库真实库初始化与补标已完成（8 个治理标签、10/10 附件） |
| TG-04A／功能验收通过，候选经用户授权放行 | Windows Lite 按配置和原生文档库类型确定分类写入范围。Host 核验七项目录，仅恢复缺目录且有已核验事实的投影任务，支持停写 | 功能通过；发布门槛此前已由用户授权放行。Windows 隔离实跑通过，旧件补标保留人工标签，错配时任务保持排队且重试计数为 0。新入库、状态切换、ID 稳定、列表可见及异常隔离也已验证。[本轮证据](docs/evidence/native-tag-governance-round1-2026-12-03.md#收尾复核) | 候选 `1283639a` 经用户授权放行；干净 Windows 实测未执行（首装、Core／Host 就绪、WebView2、从 `b778fb4a` 覆盖升级及卸载保留 profile 待补验）。[同机隔离安装证据](docs/evidence/windows-nsis-install-2026-12-03.md) | 只读副本确认 12 条缺目录任务涉及 6 份已核验文档（保留为历史候选）；2026-12-06 主库 13 篇已完成初始化与补标 |
| TG-05／工作台范围通过，安装版已部分验收 | 普通和生命周期标签组内 OR、组间 AND，先筛选再计数、排序和分页。知识库原生列表保留旧 OR，RAG／Agent 扩展暂缓 | Windows Lite Shared 合成库实跑通过。撤销共享后，同一令牌带筛选和不带筛选均返回 403，响应未暴露文档 ID、总数或统计。无筛选第 2 页 P95 本机三轮未稳定复现变慢。[首轮证据](docs/evidence/tg05-workbench-tag-filters-2026-12-04.md) · [回归及复测](docs/evidence/tg05-workbench-regression-2026-12-04.md) | 安装版实测同库跳转、组合筛选及首页阅读返回。验收库第 2 页返回 200，跨页阅读返回因测试样本解析失败待验。[安装版证据](docs/evidence/document-workbench-installed-2026-12-06.md) | 主库只读核对，写入限验收库 |
| TG-06／跨库读隔离通过，其余逐项待验 | Core 在两处获准文件内逐请求透传现有权限范围，范围解析放在授权与校验之后。Host 在关系清单、业务族关系与历史、当前关联、跨库图、独立补充声明、文档详情和附件列表的分页或遍历前过滤；补充声明写入在含不可读父项时以 409 拒绝 | Windows Lite Shared 合成库实跑通过。撤销对端共享后，同一令牌的关系清单、跨库图、补充声明、文档详情、文档活动以及业务族关系、历史、活动均无对端标记，同库记录正常分页，成员与已移除视图不变，拥有者仍可见跨库关系；旧 Core 搭配新 Host 只显示本库。新 Core 搭配旧 Host 时管理入口返回 400，须先发布 Host。继承附件列表在撤销前后与拥有者视角均返回同一受管附件条目且无对端标记，关系读取按可读范围查询。已关闭：关系清单、跨库图、补充声明、文档详情、文档活动、业务族关系／历史／活动、继承附件列表与撤共享 403。待验：附件预览、业务族完整写入与投影、多库性能、安装版、真实数据。[授权隔离证据](docs/evidence/tg06-cross-library-authorization-2026-12-04.md) | 安装版和真实库待验 | 仅合成库 |
| TG-07／冻结，不计入本轮欠账 | 对账、逐库发布和旧全量写入收尾（按用户指令冻结） | — | — | — |

[TG-00 至 TG-02 首批验收记录](docs/evidence/native-tag-governance-tg00-tg02-2026-12-02.md) · [TG-02 对账与恢复验收](docs/evidence/native-tag-governance-tg02-reconcile-2026-12-02.md) · [TG-03 三入口与阅读中心验收](docs/evidence/native-tag-governance-tg03-2026-12-02.md) · [TG-04 安装与核验](docs/evidence/native-tag-governance-tg04-2026-12-02.md)。

R-01 本轮增量通过 Windows 双进程 WAL 兼容测试及候选的 Shared 备份恢复。证据及未验范围见 [TG-04A 与 TG-04 第一轮 Windows 验收](docs/evidence/native-tag-governance-round1-2026-12-03.md)。

收尾索引：[原生标签治理专项收尾索引](docs/evidence/native-tag-governance-closeout-2026-12-06.md)。

### 发布前待验（2026-12-06）

- 干净 Windows 首装（含 WebView2、Core/Host 就绪）。
- 跨发布版本升级（`b778fb4a` → 当前）与卸载保留 profile。
- 第二账号撤权实机（单用户 Lite 不适用，多人部署时补验）。
- TG-05 工作台范围的安装版与授权真实库场景。
- TG-06 业务族完整写入与投影、附件预览、多库性能的安装版与授权真实库场景。

### Lite 独立检查（不需要第二账号）

- 删库或缩小纳管白名单后旧 Host 停止、旧密钥失效；撤销失败保留待撤销状态并重试（2026-12-06 已实现，见 [证据](docs/evidence/desktop-key-revoke-retry-2026-12-06.md)）。

## 联合路线图：工作台 v1.1 与架构治理 v3.1（2026-11-30）

**2026-12-11 附件保存与解析状态／云端补丁通过定向验证，安装版待验。** 附件面板分别显示已保存与原生解析进度；托管附件失败时可对原文档单独重新解析，不重传、不改归属。解析完成不等于可检索。见[验收记录](docs/evidence/attachment-parse-status-2026-12-11.md)。

**2026-12-10 Windows Lite 应用图标接入。** Lite 启动器、桌面窗口、NSIS 安装器和卸载器接入同一套蓝橙环带图标。光学比例更新已进入安装版 `b731e0dc7`，九档资源和快捷方式来源已核验，Windows 外壳显示待点验。 [接入说明](docs/operations/Windows-Lite-Desktop.md#windows-lite-应用图标) · [本轮证据](docs/evidence/windows-lite-six-ui-upgrade-2026-12-10.md)

**2026-12-09 阅读中心与文档工作台 UI 整改完成，Windows 隔离候选已点验。** 阅读中心按扣除侧栏后的正文实宽在并排与单栏 A/B 间切换（进入 940、恢复 980，边界不抖动），窄窗保留当前文档、选中侧、固定版本与阅读位置；侧栏标题标明 `A · 文件名`，历史、附件与关联仍只读 A；打开按钮由图标改为带文字的 TDesign 主按钮；分隔条支持键盘与减少动态效果。工作台工具栏与原生知识库页对齐，选库、权限标签与跳原生库按组换行；组合标签筛选统一标题与控件高度、允许换行，长说明收进可聚焦帮助弹层，未应用修改有独立标记，超过 50 个条件改用警示条。前端定向 83 项、类型检查、六语审计 16 项与 Lite 构建均退出 0。Windows 隔离候选用 Chrome 做 39 项 DOM、尺寸、键盘与请求断言：1366/1280/1120/911 侧栏开关的布局与溢出、回滞释放、窄窗 A/B、侧栏归属、固定版本、长标题、工作台与原生页对照、标签应用与清空、第 2 页阅读返回均通过；候选复用 `9956d004` 构建的 Core 与未变的 Host，只替换本轮 Web，主库与安装目录未写。安装版未替换，原生 WebView2、真实 100%／150% 系统缩放与独立 Web／Docker 部署仍未验。 [证据](docs/evidence/windows-lite-reader-workbench-2026-12-09.md)

**2026-12-09 关系图退场遗留收口。** 工作台模板补产品判定，旧图链接无 `kb` 时沿用当前库，越权、跨库与不存在仍回工作台并提示，解析器新增三例。接口产品门禁与 Lite 包内图 chunk 均不处理：同一打包 Host 需服务非 Lite 开关，产品边界在 Web 构建，改动会推翻已验候选证据。定向 123、类型检查、六语 16、Lite 构建均退出 0。随后用提交后的源码重建 Host 与 Lite Web，在同一验收库隔离副本点验四档：无 `kb` 旧链接进入同库文档「关联关系」、无当前库回工作台提示且不选库、跨库与 403 均回退且不发关联查询，Lite 未加载图组件；`probe_followup.py` 退出 0，候选已点验，安装版未替换。 [证据](docs/evidence/windows-lite-lineage-retirement-2026-12-08.md#遗留收口2026-12-09)

**2026-12-08 关系图退出 Lite 已接入，Windows 隔离候选已验。** Windows 打包版的工作台顶层、文档详情、关联查询和版本族不再挂载关系图，非 Lite 入口、路由与图组件保留。旧 `/platform/lineage` 与工作台 `view=lineage` 链接先按知识库、文档 ID 和可读性核验，通过后只对该文档查询一次关联并落到「关联关系」；失效、无权或无法识别文档时回工作台提示，保留显式库范围，不触发关联查询、不跳转其他库。Lite 阅读器改用现有版本族接口显示发布头与替代历史。Core、Host、数据库迁移未改。前端定向 125 项、仅换行符还原后同批 5 个文件复跑 122 项、全量 2735 项（2 跳过）、类型检查、六语审计 16 项、Lite 构建及扩展 Go 定向 3 项均退出 0。隔离库副本中 Lite 图请求与图组件资源均为 0，非 Lite 图入口 1 次成功，旧链接在可读／404／403 三档的中英文结果均符合预期，固定版本 ID 与阅读历史保留，源库与本机安装产物哈希未变。复用的 Core 由 `9956d004` 构建、本轮未重建，候选 `REVISION` 记录的是该 Core 来源而非本轮 HEAD `ad5efa5d`，本轮只重建 Web 与 Host。安装版未替换，原生 WebView2、真实文件原句定位与独立 Web／Docker 部署仍未验。 [源码、自动化、Windows 请求与本机基线](docs/evidence/windows-lite-lineage-retirement-2026-12-08.md)

**2026-12-08 未关联提及已接入，Windows 隔离候选已验。** 用户确认采用自定义元数据中的「文号」，无登记时用库内唯一完整标题。现有「关联关系」在展开后发起只读查询，Host 在授权、当前版本及同向关系过滤后分页。正文覆盖不足显示「仅核对了可用正文」，预算用尽显示「未完成核对」。验收库隔离副本中 B 只返回 A 的原句，已确认同向关系被排除，中文和英文页面均通过，原文及源库哈希已核对。Windows 耗时仅覆盖本次 5 条正文样本，规模性能待验。原生 WebView2 和真实文件精确定位留到下次部署一并点验。候选保留在隔离目录，安装版未覆盖。 [源码、预算、回归与 Windows 证据](docs/evidence/document-unlinked-mentions-2026-12-08.md)

**2026-12-08 换版影响已接入待复核，Windows 隔离候选已验。** 现有任务页新增同库直接引用清单。Host 复用关联记录与分页，先校验正式修订发布、准确的 `supersedes` 版本边和三个端点的可读性，再计数。清单显示「依据版本已变化」，可直达原固定关系。前端定向 80 项、全量 2725 通过（2 跳过）、六语审计 16 项、类型检查、Lite Web／Core／Host 构建及扩展 Go 全量均退出 0。以 `WB-2026206-acceptance` 现有数据的隔离快照点验，A 是唯一入列项，原关系维持 revision 2、B 旧版固定 ID。Windows 隔离 Chrome 已核对中英文和关系跳转，当前安装版未替换。 [源码、自动化、Windows 请求与未验事项](docs/evidence/document-revision-impact-windows-2026-12-08.md)

**2026-12-07 阅读返回的滚动偏移已修复。** 标签筛选条在旧版恢复滚动之后才挂载，使恢复时容器暂时高出 68 CSS 像素，保存的 `scrollTop` 被浏览器限幅，在本机显示为 102 个物理像素。工作台同步加载筛选条后，`WB-Sample-37.txt` 第 2 页原行连续三轮均恢复到距容器顶部 262 CSS 像素。恢复原配置后又复验一轮通过。每轮均打开同一文档，保持标题筛选和排序，返回只有 2 次 Overview。请求取消、历史替代等沿用既有证据状态。[滚动轨迹、复测及 Web 回滚点](docs/evidence/document-workbench-six-fixes-windows-2026-12-07.md#阅读返回滚动偏移修复2026-12-07-续验)

**2026-12-07 工作台六项补丁已部署，Windows 验收有未通过项。** 在 `sync/v0.9.1` 的 `58088ad2` 应用指定补丁。前端定向 84 项、全量 2708 项、六语审计 16 项、类型检查和 Lite 构建通过。Host 定向、扩展全量、vet、模块边界和 Windows Host 构建均退出 0。安装版 Core 和 Host 就绪，运行 Host SHA-256 `26043f726c981f17d5469ad4ab7abed18a8b1851b1804c6c0757457ba458ab38`，实际 Web 入口 SHA-256 `d090268e8f5bb3c3a255fae0ce11b0a9d3847a98a70744fd2bd2434abe027a8b`。复用验收库 39 件，第 2 页失败提示和同库跳转通过，仅重解析 `WB-Sample-37.txt`。阅读返回同一 ID、原行和原筛选排序，两次 Overview 均 200。垂直滚动位置两次均偏移 102 像素，未通过。快速搜索和切库的最终结果、现有样本原文件名查询已验。在途取消、Host 停止逐条查询、深页、标题不同的真实文件名和历史替代对照场景的实机证据待补。回滚点为安装目录内 `workbench-six-fixes-rollback-20261207-184118`。[Windows 实测、运行哈希及回滚](docs/evidence/document-workbench-six-fixes-windows-2026-12-07.md)

**2026-12-06 工作台候选续验。** 已部署 Web 的 512 文件及 Core 实际首页哈希一致。原验收库复用，Core 登记 39 件缺失样本。安装版滚动触发第 2 页返回 200，Host 两页为 35／4。任务中心五类请求、Host 离线文案和重试恢复均已验。前端定向 76 项、补充断言 3 项通过。测试库的 39 件因本机嵌入连接被拒绝而解析失败，第 2 页样本治理详情 404。跨页阅读返回、乱序切库和搜索覆盖、旧深链、固定版本附件及批量清理写入仍待安装版复验。[按实测、自动化和待验划分的记录](docs/evidence/document-workbench-installed-2026-12-06.md#windows-重连后续验)

用户已确认按联合审查建议实施。任务以本节记录实际状态，源码、隔离验证与部署验收分别记录。基线为 `sync/v0.9.1` 的 `05d50e66c3014605a1cca113c110038be6d5cfc3`。后续新增项目文档放在 `docs/`。[统一路线图](docs/design/LanRAG-Next-Unified-Roadmap.md)

| 任务／状态 | 范围和当前结果 | 验收证据或下一道门槛 |
| --- | --- | --- |
| B-00／源码、磁盘基线与安装态已核实（2026-12-01） | P0。审查复现提前清理与主附件跨页。安装版原为 Shared 扩展账本 41，源码已有 42。 | 同 HEAD 工作树构建的候选已覆盖安装到 `D:\LanRAG Lite`：`resources/REVISION`=`b6a81da6e…`，四个二进制与 Web `index.html` 哈希与候选一致；真实 profile 由 41 升到 42（R-01 §5.2、§5.3）。 |
| S-01／桌面验收通过（2026-12-01） | P1。旧确认动作复用保留期与 Hold 门禁，Native 删除证据在获得写事务后读取，阻止连带清理正式修订、替代、废止及补充引用。前端行操作、批量确认忽略提前标记。 | 到期边界、并发 Hold、正式修订与跨库补充夹具通过；桌面安装版在隔离 profile 上完成待清理列表、二次确认、批量延期 90 天与到期确认清理，界面状态与 `ext_cleanup_tasks`/`ext_cleanup_audit`/Host API 一致；`cleanup` 0.687s、`management` 1.964s 定向回归退出 0。Shared 写锁同时隔离 Native 并发写入；Separate 的两个文件之间仍无原子事务。证据见 `docs/evidence/s01-desktop-cleanup-2026-12-01.md`。 |
| S-02／真实两进程隔离验收通过（2026-12-01） | P1。沿用 Core 权威范围和 Host 治理限制。 | 真实 patched Core 与真实 worker Host 的隔离 E2E 通过：active 来源进入 RAG/Agent 实际 prompt，stale 来源未进入任何模型请求或重排输入，停 Host 后 `answer_generation_calls=0`；配套 `retrieval`/`provenance`/`store`/`taggov`/`dependencies`/`management` 定向回归退出 0。证据见 `docs/evidence/s02-two-process-isolation-2026-12-01.md`。 |
| M-01／源码与安装版监督器复验通过（2026-12-01） | P1。旧探测覆盖和预启动取消两项回归先复现，再修复。实例引用绑定进程、等待、停止与探活，停止超时保留实例占用直到退出。 | Windows 模型监督器测试及三轮定向 `-race` 退出 0。2026-12-01 用安装版二进制复验：监督器是 Desktop 子进程且只监听回环，Job Object kill-on-close 连带回收子进程与端口，容量预留按 `nvidia-smi` 实测拒绝（428、`reserve_gb=1.5`），见 `docs/evidence/m01-installed-supervisor-2026-12-01.md`。 |
| Q-01／源码完成，10,000 文档与桌面 UI 已测（2026-12-01） | P2。用户授权两个 Core 管理文件薄透传。现有 Overview 新模式在授权主件集合上排序分页，附件按需分页，原生标题、原文件名和语义显示名可回溯。 | 两种隔离模式的真实 Core/Host 均验证 JWT、主件排序分页、旧入口、无效排序和越库父件拒绝。附件名称回溯、真实孤立和展开分页由 Host/前端夹具验证。无 schema 或索引变更；10,000 文档默认主列表 P95 321.68 ms（同数据旧入口 335.72 ms，低 4.2%）、深页 394.37 ms、标题过滤 276.70 ms、子文档 188.80 ms、孤儿 189.07 ms，降级 330.26 ms、BUSY 329.01 ms，13 个场景 780 个样本 0 错误；桌面首屏 1k 230–305 ms、10k 570–607 ms。P5 历史热态参考 134.0/162.4/117.6 ms 未复现，不宣称达到旧基线。证据见 docs/evidence/q01-10k-performance-2026-12-01.md。 |
| O-01／终态事件唤醒未复现波动（2026-12-01） | P2。继续使用终态事件、周期对账、Worker 与扩展账本 42。 | 2026-11-30 在 `05d50e66c` 与工作树上各三次串行运行均两次通过、一次 EOF，全量并行另见一次 503。2026-12-01 在 HEAD `b6a81da6e` 复验：Windows 串行 8 次、WSL 串行 12 次全部 PASS；WSL `./host -count=2` 与 `./... -count=2` 均退出 0，未复现 EOF 或 503。插桩测得单次 10.1s 由两次 5s 唤醒合并窗口构成（`extensions/ingest/reconcile.go:126-147`），非关停停滞；`05d50e66c..HEAD` 未改动 `extensions/host`、`extensions/ingest`。真实负载与生产并发仍待验。 |
| M-02／预留已存在，真实并发不足未复现（2026-12-01） | P2。M-01 后按并发资源实测决定是否补预留。 | 现有实现已含预留：`extensions/modelsupervisor/resources.go:25` 的 `ReserveGB = 1.5`，`:122-131` 的 `CheckCapacity` 以 `free - reserve` 拒绝超预算启动，`extensions/modelsupervisor/http.go:249` 在 428 响应回传 `reserve_gb`；`extensions/modelsupervisor/manager.go:143` 的 `Start` 持锁校验并预留实例，8 并发同 ID 启动只有 1 个成功（`manager_test.go:141`）。Windows 整包 `./modelsupervisor` 0.560s 通过；WSL `-race -count=3` 定向 5 个用例 15/15 通过。真实模型并发（双模型同机显存竞争）仍未压测，保持有条件。 |
| U-01／查询已接入，前端回归和构建通过（2026-11-30） | P3。保留旧路由、筛选和返回状态，分页和附件展开接入 Q-01。 | 六语审计、类型检查通过；工作台组件 34 项通过；前端全量复测 2662 通过、2 跳过、0 失败。Lite Web 构建通过，桌面 zh-CN/en-US 已复核（R-01 §5.4）。 |
| U-02／任务中心已接入，前端回归和构建通过（2026-11-30） | P3。任务页签复用现有复核提醒、附件待办、清理记录、反馈审核和版本提案入口；按来源分组卡片展示状态、现有 ID、时间与 persona 允许动作，独立分页和失败重试；旧 `tab=reviews` 深链继续进入任务页。 | 六语审计、类型检查、Lite Web 构建通过；lifecycle 定向组件测试覆盖 cleanup 首次失败后重试成功、反馈/版本加载和反馈/版本记录深链。前端全量 2661 通过、3 项 Git Bash 环境失败、2 跳过。桌面 zh-CN/en-US 已复核（R-01 §5.4）。 |
| U-03／版本与阅读联动核验通过（2026-11-30） | P3。核对版本与阅读定位，解析或证据展示按实际用例推进；发布主件阅读历史固定到当前发布版本，版本历史定位发布版本节点，阅读返回恢复滚动与来源焦点；无新增界面。 | 六语审计、类型检查、Lite Web 构建通过；family 定向组件 11 项通过（pinned original、版本谱系查询、滚动/焦点恢复），reader evidence 19 项通过（固定版本直接读取、root 不符返回 stale）；前端全量 2665 通过、3 项 Git Bash 环境失败、2 跳过。桌面 zh-CN/en-US 已复核（R-01 §5.4）。 |
| E-01／Gold Set 工具链与运行时映射打通，真实评估待隔离环境（2026-12-01） | P4。新增 `extensions/eval/goldset/v1/gold-set.json`（11 个脱敏 case，覆盖 active、stale、replacement、attachment、weak_evidence、conflict、multi_turn_old、scope、unanswerable）和 `extensions/scripts/gold_set_eval.py`（validate/prepare/score），runtime map 与 run metadata 不提交；`extensions/cmd/agentic-eval` 已捕获 SSE references 并支持同一 session 追问。 | `validate` 退出 0 且 case_count=11；23 项 Gold Set unittest 通过；新增 `build-map`（binding → runtime map，只读 SQLite 或内存演示语料，歧义/缺失报告不猜测）与 `dry-run`（输出映射、manifest 与 `preflight.json`，固定 `dry_run=true`、`live_core_calls=0`、`metrics=null`）；agentic-eval 包测试通过。真实 Core/Host 评估、重复轮次、模型/解析/索引参数记录、标注质量复核与桌面展示待隔离语料验收；安全漏放必须为零。证据见 `docs/evidence/e1-gold-set-2026-11-30.md`。 |
| E-02／离线索引身份盘点完成（2026-11-30） | P4。只读读取 Native model/KB/chunks/Embedding 列与 parser 配置，识别同维度不同向量空间、同 ID 模型替换、维度不一致和未知模型/维度；未知情况只报告，不触发自动操作。 | `extensions/scripts/index_inventory.py` 支持 `--previous` 对比，默认掩码标识；10 项单元测试通过。真实快照报告 `docs/evidence/e2-index-inventory-2026-11-30.json` 显示 3 个模型、1 个活动 KB、70 个活动文档、6501 个 chunk、6095 行向量，声明/存储维度均为 2560，风险为空且按规则 `native_rebuild.eligible=true`；parser 无原生版本列，扩展表为空。证据说明见 `docs/evidence/e2-index-inventory-2026-11-30.md`。 |
| E-03／反馈闭环隔离验收通过（2026-12-01） | P4。真实隔离问答的反馈引用绑定精确分块，重试只生成一条待审核记录；审核批准后冷静期结束可激活。manual/binary 两种正式修订发布均完成 active correction -> formal revision -> native indexing -> new version evidence，原字节不变且旧 correction 归档；ACL、多轮 Agent 引用、旧格式 sidecar reconcile 通过。business 修订发布链按 ADR-Document-Family 显式族成员语义修正夹具后整链通过。 | 隔离 Core/Host 的 7 项功能链 PASS；business E2E 退出 0，M5-FEEDBACK、M5-PUBLISH-GATE、M5-PUBLISH、M5-PUBLISH-LEGACY、M5-PUBLISH-DEPENDENCY、M5-FAMILY-TAG、M4-RELATED、M5-FACTS 及后续生命周期/检索/归档检查全部 PASS。M5-FAMILY-TAG 首轮失败源于 `b09461e96` 改变 `publishedFamily` 语义后夹具未建立业务族成员，已由显式 `family_create`/`family_member_add` 修复。修订前后答案文本差异未单独度量；legacy family cutover 演练需仅有 legacy 历史的语料，本轮未运行。证据见 `docs/evidence/e3-feedback-closure-2026-11-30.md`。 |
| R-01／候选验收通过，安装包与 WebView2 已复核（2026-12-01） | P5。候选 `tmp/r01-20261130/candidate` 由干净提交 `b6a81da6e` 按官方发布参数构建，含 `manifest.json` 与 `SHA256SUMS.txt`（696 个文件，`sha256sum -c` 通过）。 | 双驱动并发（40+40 次写入，P95 547.7 µs、WAL 峰值 37,112 字节、busy 0）、Host 崩溃回滚（Core 41/Host 40/未提交 0）、TRUNCATE checkpoint 通过；Separate 回退演练在临时 worktree 修正 `storage_split_windows_test.go:48` 的过期字面量 41 后整体 PASS（仓库测试未改动，建议改为按迁移目录计数）；隔离副本 41→42 升级 4 秒完成，账本 42/42、quick/integrity ok、FK 0，数据 3 KB/45 文档/942 chunk/423 向量保持，重启幂等且迁移日志未重写。候选运行时复验（分离启动、探针、回环绑定、Host 崩溃自愈、停机重启）通过，见证据 §5.1。安装包覆盖升级（NSIS 产物 217,713,963 字节、SHA256 `60224418f3999afeffbbbcdeda8c4d928dabbfffde669b333ea26f3a41215973`，静默安装 `EXIT=0`，安装目录 `resources/REVISION` 与四个二进制 SHA256 均与候选一致）、生产库 41→42 与桌面 WebView2 zh-CN/en-US（含停机重启持久化）已复核，见证据 §5.2–§5.4；仅 Windows 干净机首次安装与卸载路径未验证。证据见 `docs/evidence/r01-release-candidate-2026-12-01.md`。 |

本轮验证命令及结果

- 扩展 `gofmt -l .` 无输出。 `go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python scripts/check_module_boundary.py` 和脚本 unittest 均退出 0，脚本测试 60 项中跳过 4 项。
- 扩展 `go test -mod=readonly ./cleanup ./management ./modelsupervisor ./retrieval ./taggov ./host -count=1` 退出 0。全量 `go test -mod=readonly ./... -count=1` 退出 1，两项勘误文件重命名测试沙箱外复测通过，Host 终态唤醒波动见 O-01。
- 根模块 `go build -mod=readonly -tags sqlite_fts5 ./cmd/server` 使用仓库 Windows 构建流程的 SQLite 头文件后退出 0。相同构建标签下，Core handler、extensionbridge、chat pipeline 和 Agent 工具定向 `go test` 退出 0。
- 前端 `npm run check-i18n`、`npm run type-check`、`npm run build` 退出 0。沙箱内 `npm test` 有三项 Git Bash 启动失败，沙箱外重跑退出 0。
- U-02 前端：`npm run check-i18n` exit 0（16 项通过）；`npm run type-check` exit 0；`npm run build` exit 0（Lite Web 已部署到 `web/`）。`npm test` exit 1，2661 通过、3 失败、2 跳过，失败均为缺少 Git for Windows `usr/bin` shell 的环境基线（`posixShell.test.ts`、`SandboxTerminal.test.mjs`、`cliIntegration.test.ts`）；新增 lifecycle 任务中心测试通过。
- Windows 隔离的 Shared/Separate 工作台冒烟与治理问答 E2E 均退出 0。反馈扩展用例（business 修订发布链）退出 0，见 E-03。Windows 模型监督器定向 `-race -count=3` 退出 0，Linux 全量 race 待验。
- E-01：`python extensions/scripts/gold_set_eval.py validate --gold-set extensions/eval/goldset/v1/gold-set.json --json` 退出 0（case_count=11）；`python -m unittest extensions.scripts.gold_set_eval_test -v` 23/23 通过；`go test -mod=readonly ./cmd/agentic-eval -count=1` 通过。`build-map --synthetic-corpus` 退出 0（documents=17、chunks=9、unresolved=0），`dry-run --synthetic-corpus` 退出 0 并写出 5 个文件（`dry_run=true`、`live_core_calls=0`、`metrics=null`）；对 `data/weknora.db` 运行 `build-map` 因知识库名称不存在退出 1，未写出映射。`cd extensions && python -m unittest discover -s scripts -p '*_test.py'` 93 项通过、4 项跳过。真实 Core/Host 评估未执行。
- E-01 实测准备（2026-12-10）：提供 17 份合成样本、A/B 库映射与两轮复核门禁；真实 Core／Host 和本机模型的 11 题两轮实测仍待执行。见 [实测流程](docs/operations/LanRAG-Gold-Set-实测.md)。
- E-02：`python -m unittest scripts.index_inventory_test -v` 10/10 通过；`python -m unittest discover -s scripts -p '*_test.py'` 84 项通过（4 跳过）；真实快照 `python extensions/scripts/index_inventory.py data/weknora.db --output docs/evidence/e2-index-inventory-2026-11-30.json --generated-at 2026-11-30T22:32:00+00:00` 退出 0，报告 `native_rebuild.eligible=true` 且 `actions=[]`。
- E-03：`governance_e2e.py` 在隔离 Core/Host 上以 manual 和 binary 两种发布模式各跑一遍，均退出 0，7 项 PASS（QA 反馈绑定、文档反馈、ACL、多轮纠错引用、正式修订发布等）；business E2E 在按 ADR-Document-Family 显式登记业务族成员后退出 0，M5-FAMILY-TAG、M5-FACTS 与后续生命周期/检索/归档检查全部 PASS（`[RESULT] Governance leak E2E PASS; exit=0`）。详见 `docs/evidence/e3-feedback-closure-2026-11-30.md`。
- M-01（安装版复验）：`D:\LanRAG Lite\model-supervisor.exe`（REVISION `b6a81da6e`）以独立 profile 启动后 `/healthz` 200、无令牌 `/extensions/models/list` 401、`host-resources` 为 `state=ok free_gb=7.26 reserve_gb=1.5`、`catalog` 5 个模型；`start` asr 返回 202（0.07 s，pid 20868），`stop` 返回 200（0.01 s）；9B chat 以 `use_gpu=true` 请求返回 428（`estimated_gb=6.09` 超过 5.76 预算）；子进程 9016 在 `18084` 监听后强杀监督器 17324，5 s 后子进程与端口均消失；重启后实例恢复为 `stopped`。脚本 `tmp/m01/{start-supervisor.ps1,probe.py,jobkill2.py}`。
- M-02：`go test -mod=readonly ./modelsupervisor -count=1` 退出 0（0.560s）；WSL `go test -mod=readonly -race ./modelsupervisor -run 'TestManagerRejectsDuplicateConcurrentStart|TestCheckCapacity|TestStartReturns' -count=3 -v` 15/15 通过（1.210s）。预留与容量拒绝见 `extensions/modelsupervisor/resources.go:25,122-131`。
- O-01：Windows `go test -mod=readonly ./host -run TestWorkerIngestEventWakesVerifiedReconciliation -count=8 -v` 8/8 PASS（80.961s）；WSL 同命令 `-count=12` 12/12 PASS（121.743s）；WSL `./host -count=2` 与 `./... -count=2` 退出 0（host 49.851s / 49.958s）。临时插桩显示 first-scan 5.136s、verified 10.141s、shutdown-start 10.141s，插桩已还原（`git checkout -- extensions/host/ingest_test.go`），结论见 `docs/evidence/o01-ingest-wake-2026-12-01.md`。
- R-01：候选由 `tmp/r01-20261130/build-clean.ps1` 从干净 worktree `b6a81da6e` 构建（go1.27.0 windows/amd64），`SHA256SUMS.txt` 696 项 `sha256sum -c --quiet` 退出 0；`TestDesktopSharedWAL` 在修正临时副本字面量后退出 0（并发 52 ms/58 ms、P95 547.7 µs/545.8 µs、WAL 峰值 37,112 字节、崩溃后 Core 41/Host 40/未提交 0、split 保留 41+40 行与 FTS5/vec0）；隔离 profile 首次启动 41→42（4 s），`/health` 200、Host `/readyz` 200、`/bridge/healthz` ok，重启后 42/42 且迁移日志修订号不变；候选运行时复验：分离启动后 `/health` 200、`/readyz` 200、Web 根 4,809 字节与候选 `index.html` 一致、`/api/v1/ping` 401、Core/Host 仅监听 `127.0.0.1`，强杀 host 后约 4 秒 Desktop 拉起新 host 并恢复 `readyz`，停机后进程树与端口全部释放；`makensis` 覆盖升级安装到 `D:\LanRAG Lite` 返回 `EXIT=0`，安装目录 `resources/REVISION`=`b6a81da6e…`、四个二进制与 Web `index.html` 哈希与候选一致；真实 profile 由 41 升到 42（quick/integrity ok、FK 0、3 KB/45 文档/942 chunk/423 向量不变，根 `agentrag_ext.db` 仍 41）；桌面 WebView2 在 zh-CN 与 en-US 下均正常渲染（`shot-zh.png`/`shot-en-settings.png`/`shot-en-workbench.png`/`shot-en-tasks.png`），英文经完整重启后仍保持，复核后已切回简体中文。

- Q-01：`python tmp/q01/measure.py` 在隔离安装版 10k profile 上采样 13 个场景（每场景 warm 3 次 + 3 轮×20 次）：主列表 P50/P95/P99 262.39/321.68/336.41 ms、legacy 290.44/335.72/352.80 ms、深页 350.32/394.37/424.33 ms、标题过滤 205.66/276.70/284.32 ms、子文档 145.09/188.80/199.27 ms、孤儿 144.55/189.07/194.76 ms；1k 主列表 39.77/59.48/62.18 ms。降级 30 样本 288.21/330.26/361.51 ms（degraded=true），BUSY 222.25/329.01/355.98 ms（0 错误）。`EXPLAIN QUERY PLAN` 为 `MATERIALIZE scoped` + `USE TEMP B-TREE FOR ORDER BY`，未改 schema/索引。桌面首屏 1k 296/230/305 ms、10k 607/571/570 ms，截图 `tmp/q01/knowledge-1k.png`、`workbench-1k.png`、`workbench-10k.png`；详见 `docs/evidence/q01-10k-performance-2026-12-01.md`。
- S-02：`PATH=/usr/local/go/bin:$PATH CORE_BINARY=/mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3 AGENTRAG_GOVERNANCE_REPORT=/mnt/d/LanRAG-Next/tmp/s02-governance-e2e.log AGENTRAG_E2E_TMPDIR=/mnt/d/LanRAG-Next/tmp/s02-scratch python3 extensions/scripts/governance_e2e.py` 退出 0，20 行输出全部 PASS（`[RESULT] Governance leak E2E PASS; exit=0`）；`[RAG-ACTIVE]`、`[RAG-FALLBACK-ACTIVE]`、Agent search/read/list active 证明允许来源进入实际 prompt，`[RAG-STALE]`、`[RAG-FALLBACK-STALE]`、Agent search/read/list stale 证明三类 canary 未进入任何模型请求或重排输入，`[RAG-OFFLINE]`/`[AGENT-SEARCH-OFFLINE]` 证明停 Host 后 `answer_generation_calls=0`。6 个包定向回归（retrieval 1.927s、provenance 4.847s、store 5.285s、taggov 1.913s、dependencies 0.610s、management 2.610s）全部 ok。
- S-01：安装版 `b6a81da6e` 在隔离 1k profile 上打开「待清理」3 条，批量延期 90 天后前四行 `held`（保留至 2027/3/1 23:49:36）、页签角标清零；临时到期文档确认清理后 `cleaned`/revision 2，`cleaned_at`=`2026-12-01T15:51:49.0741017Z`；`business_cleanup_list` 返回 total=5、actionable=0、counts={cleaned:1,held:4,pending_cleanup:1}，`ext_cleanup_tasks` 16 行（11 cleaned/4 held/1 pending_cleanup）；`cleanup` 0.687s、`management` 1.964s 定向 `go test -mod=readonly` 退出 0。详见 `docs/evidence/s01-desktop-cleanup-2026-12-01.md`。

## 统一数据架构与信息治理专项 v2.1（2026-11-28）

| 任务／状态 | 范围和当前结果 | 依据及放行条件 |
| --- | --- | --- |
| UNIFIED-DB-P0／源码修复、盘点及成对隔离验证完成（2026-11-28） | 修复 C-10。原生查询故障返回 500，旧 Core 的无确认标记 200 空数组也不能触发投影。核实两份 ext4 文件、迁移账本、14 张重名空表、双驱动和两组成对备份。 | [P0 基线](docs/evidence/unified-db-baseline.md) · [Schema 清单](docs/evidence/native-extension-schema-inventory.md) · [SQLite 门禁](docs/evidence/sqlite-driver-compatibility.md) · [标签生产与消费](docs/evidence/tag-projection-consumer-inventory.md) · [事务调用位置](docs/evidence/cross-process-write-lock-audit.md)。Core/Host 候选已实跑独立 E2E。生产成对发布、全量 race 和真实业务完整覆盖待验收。 |
| UNIFIED-DB-P1／首批读模型接线，双库 API 回归通过（2026-11-29） | 列表、详情与保存响应共享生命周期、日期和已确认业务族摘要，工作台与阅读中心走现有权限门面。实机验证未观测状态及跨租户拒绝。 | [DocumentGovernanceView 契约](docs/design/document-governance-view-v1.0.md) · [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。补齐其余事实来源、授权矩阵和桌面联合验收。 |
| UNIFIED-DB-P2／生命周期标签离线 Shadow 通过，投影退役待验（2026-11-29） | `tag-shadow` 在显式授权文档范围区分旧投影与治理事实的集合差异，保留人工标签语义并拒绝空范围。 | [投影消费清单](docs/evidence/tag-projection-consumer-inventory.md)。真实历史引用/会话只读复核未见非空标签范围；P5-1.3 原标签范围问答/Agent fail-closed 缺口已由 P5-2 修复并正向验证；MCP 带 TagIDs 安全省略；回滚待验。 |
| UNIFIED-DB-P3／Windows 共享存储已接入，隔离双进程通过（2026-11-28） | Windows 新配置以单个 `weknora.db` 启动 Core/Host。Core 驱动实测 SQLite 3.53.4，与 Host 跨进程写入、checkpoint、崩溃恢复、FTS5/vec0 均通过。共享 Host 工作台与检索策略定向通过。 | [SQLite 验收](docs/evidence/sqlite-driver-compatibility.md)。真实安装环境、长时负载、旧样本和联合业务验收见 P5。 |
| UNIFIED-DB-P4／Windows 合库与写入后拆回隔离通过（2026-11-28） | 正式便携启动器完成双库到单库升级，两份旧库哈希一致。拆回夹具从同一共享快照生成双库，保留两域新增记录、迁移历史和原生 FTS5／vec0。 | [SQLite 验收](docs/evidence/sqlite-driver-compatibility.md)。真实历史快照、配套文件资源、远端副作用对账和生产拆回发布仍待验。 |
| UNIFIED-DB-P5／独立 Windows 与性能结论经用户确认，联合测试待通过（2026-11-29） | 隔离便携候选完成合库、持续写入、有效／失效文档问答、Host 断连及恢复、附件独立入库和关联管理。工作台使用现有索引，10,000 文档列表热态 P95 为双库 168.8 ms、单库 134.0 ms。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md) · [SQLite 验收](docs/evidence/sqlite-driver-compatibility.md)。用户接受 P5-3 性能结论，P5-4 历史数据回测免验。P5-5 真实文件联合验收已启动。 |
| UNIFIED-DB-P5-0／Windows 发布候选冻结通过（2026-11-28） | 固化源码差异、Core／Host／启动器／前端，以及隔离双库和单库快照。冻结包 713 项 SHA256 在运行回归后复核通过。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。候选 `p5-rc-20261128-01`。 |
| UNIFIED-DB-P5-A／离线编译及当前用户隔离安装通过，独立环境经用户验收（2026-11-29） | `makensis 3.10-2` 可用，以精确候选编译 NSIS 安装包退出 0；旧包安装、新包覆盖、`--unify-database` 合库、卸载数据保留及 clean install/uninstall 均退出 0，四个二进制 SHA256 与 manifest 一致。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。`independent_windows_user_or_vm=false`，该字段对应 P5-1 原始日志。P5-2 独立验收结论见用户确认。 |
| UNIFIED-DB-P5-B／独立 WebView2 窗口冒烟通过（2026-11-29） | 原生窗口验证回环 CDP、JS／Go 往返、工作台路由及页签。Host 就绪后授权生命周期 API 返回 200，窗口主动退出并释放端口。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。安装版窗口已通过；Wails 桥接请求/响应、错误分支和阻塞/取消语义已探测；`CODEX_CLI_PATH` 仅测试控制入口使用、不是应用依赖；P5-2 独立 Windows 验收另有用户确认。 |
| UNIFIED-DB-P5-1／本轮工程实施与证据收口完成，P5 发布待放行（2026-11-29） | 原 RC 713 项及调试包 696 项 SHA256 复核通过。前端三项环境失败签名一致，候选 Go 全量回归退出 0，38 行均为 ok 或 no test files。离线 NSIS、当前用户隔离安装、原生窗口及 Wails 桥接验证完成。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。P5-1.3 标签范围检索以有限制状态结项，功能修复与独立 Windows 验收转入 P5-2。 |
| UNIFIED-DB-P5-1.1／独立调试及安装版窗口通过（2026-11-29） | 已恢复实机调试包和退出记录，验证工作台控件与真实业务 API。安装版窗口可见、Core health/Host readyz 200、退出释放端口且卸载保留 profile；手动登录表单经阻断 auto-setup 后提交成功。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。`CODEX_CLI_PATH` 仅由调试脚本测试控制入口设置、不是应用依赖；P5-2 独立 Windows 验收另有用户确认。应用内桥接请求/响应与异常路径已通过（`tmp/p5-1-next/webview-run-bridge/evidence.json`），阻塞/取消语义已探测（`tmp/p5-1-next/webview-run-timeout/evidence.json`）。 |
| UNIFIED-DB-P5-1.2／离线安装构建及当前用户安装通过（2026-11-29） | `makensis -VERSION=v3.10-2` 实测可用，以精确候选编译 NSIS 安装包退出 0，SHA256 `9963d8c1...`；旧包安装、覆盖、合库、卸载及 clean install 均退出 0。`nsis-common` 归档 1,689 字节且 `dpkg-deb` 报 truncated/corrupt，不能作为有效发布哈希。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。P5-2 新候选的独立 Windows 验收另有用户确认。 |
| UNIFIED-DB-P5-1.3／离线标签引用与实际消费者核验完成，标签范围检索 fail-closed（2026-11-29） | `tag-shadow` 验证差异、等同、人工标签、未知 ID、空授权和 SQLite sidecar，两个快照哈希相同。实际消费者：原生列表 tag_ids OR 过滤通过；保存筛选写入/恢复及 tag_scopes 转换通过；带 mentioned_items/裸 tag_ids 的问答、Agent 搜索被 M2 桥接以 `no authorized document IDs for the requested retrieval scope` 安全拒绝，无正文泄漏或 whole-KB 回退；执行上下文保留 tag_ids/tag_scopes；MCP 带 TagIDs 目标安全省略。 | [投影消费清单](docs/evidence/tag-projection-consumer-inventory.md) · [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。`search_parallel.go:229-237` 只展开 plain whole-KB target，标签范围问答/Agent 功能不兼容；该限制已由 P5-2 修复。P2 退役与 P5 放行仍需后续决策。 真实数据只读复核：Windows profile 22 会话/56 消息、生产备份 73 会话/168 消息均无非空 tag_ids/tag_scopes；标签 UUID 仅在标签目录、关联、审计目标 ID 和扩展映射中。 |
| UNIFIED-DB-P5-2／标签范围检索与前端显示通过，独立 Windows 经用户验收（2026-11-29） | 问答与 Agent 共用标签范围解析：人工标签保留 OR，`gov:state:*` 生命周期、业务族和关系事实按映射解析；结果限于当前租户与知识库的授权文档，并继续通过 M2 门禁。合成桌面 E2E 通过：state/manual/mixed 及历史会话回放正向检索，未知与空范围拒绝。新 RC `tmp/p5-2-20261129/new-candidate` 已生成 manifest、699 项 SHA256 和差异记录；前端资源已随当前 `frontend/dist` 重建，`resources/REVISION=5d79fdce1785402bc57d627078f0e08c4d17794c`；候选 GUI 烟测通过（窗口 1280x800、Core HTTP 200、Host readyz 200、launcher 退出 0、8090 释放，见 `tmp/p5-2-20261129/candidate-window/evidence.json`）。 | [投影消费清单](docs/evidence/tag-projection-consumer-inventory.md) · [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。P5-2 定向 Core、扩展全量和模块门禁通过；根模块全量仍有与 P5-2 功能无关的环境基线失败（含 tmp scratch 包），不能宣称全量通过。用户于 2026-11-29 确认已自行完成 P5-2 独立 Windows 验收，实际可行、可靠，授权推进后续任务。工作区核对安装包 SHA256 为 `48c945fd…`。独立验收依据为用户确认，逐项原始日志未附。P5-3 的冻结 B 组仍依赖 P1 治理读模型及 P2 投影退役。 |
| UNIFIED-DB-P5-3／用户接受单库性能结论并授权进入 P5-5（2026-11-29） | P5-2 候选 699 项 SHA256 通过。1,000 文档双库、单库各完成两轮，列表 P95 为 73.295 / 39.175 ms。10,000 文档只读 SQL 标题查询的输入签名、总数及分页计划一致，双库、单库 P99 为 73.801 / 92.775 ms。 | [SQLite 验收](docs/evidence/sqlite-driver-compatibility.md)。本阶段按用户接受的性能结论结项。冻结 A/B/C 混合负载仍无完整执行记录。 |
| UNIFIED-DB-P5-4／用户取消历史数据回测（2026-11-29） | 本阶段真实历史备份恢复免验。此前 P4 隔离合库及增量拆回证据仍适用。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。 |
| UNIFIED-DB-P5-5／安装包重建、升级与桌面联合验收完成，P5 发布待放行（2026-11-29） | 新 NSIS SHA256 `7cf48b667afb050b9857e7f38c82c8a053cb195d94e02e10b3107d504758c365`，静默升级退出 0。DeepSeek SSRF 白名单生效且用户确认测试连接成功。真实 PDF 重启 Embedding 后重解析成功：48 chunks ready、165 条 2560 维 embedding，生命周期 active。KB 范围语义检索 5 条命中；MCP 治理查询 fail-closed；correction-sources 200；before_retrieve 对 unknown/cross-tenant/stale 正确拒绝。 | [Windows RC 验收](docs/evidence/windows-p5-release-candidate.md)。显式 knowledge_ids 检索受机器密钥权限限制返回 403；反馈写入因无原生登录 JWT 未触发，ext_qa_feedback 等表仍为 0。P6 已完成生产合库与观察，P7 未开始。 |
| UNIFIED-DB-P6／生产合库与观察通过（2026-11-29） | 本机安装版在维护窗口内完成双库到 shared-storage/weknora.db 的合库，重启后 Core=ok、Host=ready、StorageMode=shared；基线探针、KB 语义检索、MCP fail-closed、correction-sources 和治理 before_retrieve 均通过。共享库 integrity_check ok，knowledges/chunks/ext_lifecycle_current 计数与源库一致。 | [P6 生产合库与观察](docs/evidence/windows-lite-p6-shared-storage-2026-11-29.md)。备份、干跑、合库、日志和回滚材料见证据文档；本地模型服务未启动导致 8081/8082 拒连与一次非致命 review_scan_failed，记为环境观察而非 P6 回归。正式生产发布仍按 REL-04 约定维护窗口及回滚负责人。 |
| UNIFIED-DB-P7／已结项，生产原路径只读与兼容退役转维护（2026-11-29） | 旧扩展库只读归档已核验。以 P6 备份和归档在隔离环境恢复 Separate，Core 和 Host 就绪，原件下载摘要匹配，全文和向量检索各返回 5 条命中。 | [Windows P7 验收](docs/evidence/windows-lite-p7-archive-2026-11-29.md)。按用户授权跳过冻结观察期并结项。生产原路径的只读设置受权限限制，原件保留。双库升级与回滚继续使用跨库 ATTACH，标签投影退役继续由 P2 跟踪。 |

## Host 运行可靠性（2026-11-29）

**上游 #6848 桌面子集（2026-12-11）**：仅 HTTP 请求头与连接空闲超时；Core 在途任务与多副本不纳入本轮。[范围和验证](docs/evidence/upstream-6848-desktop-http-budget-2026-12-11.md)

| 任务／状态 | 范围和当前结果 | 依据及放行条件 |
| --- | --- | --- |
| HOST-WORKER-SUPERVISION／首批源码改造及 Windows 隔离验收完成（2026-11-29） | 拆分 Host 组件组装和运行控制。可选任务退出后带抖动退避重启，`/readyz` 保留原就绪字段并列出降级任务。关键任务退出时撤销就绪、取消在途请求，等其他任务退出后关闭存储。 | [Host 任务监督证据](docs/evidence/host-worker-supervision-2026-11-29.md)。Host 和 Bridge 回归通过。扩展全量回归最终退出 0；测试清理已补齐 042 迁移新增表。 |

**Shared 复核扫描（2026-12-11）**：合成数据复现写事务读取 SQLite 系统表被拒；已改为直接访问迁移后的扩展表，不放开权限。空日期、逾期去重及投递回归通过，Windows 待验。[诊断与复现](docs/evidence/windows-lite-shared-review-scan-2026-12-11.md)

## 扩展模块依赖（2026-11-30）

| 任务／状态 | 范围和当前结果 | 依据及放行条件 |
| --- | --- | --- |
| EXTENSION-DEPENDENCY-BOUNDARIES／首批拆分及源码验收完成（2026-11-30） | 拆出关系只读核验，仓储集中关系及文档族查询，管理端按生命周期、业务、附件和反馈组织。扩展 CI 限制 `store` 直接调用数量和原生 API 客户端引用范围。 | [验收记录](docs/evidence/extension-dependency-boundaries-2026-11-30.md)。文档族、反馈、废止等写入领域仍待进一步分包。 |

## 原生补丁重放（2026-11-30）

**上游 #6433（2026-12-11）**：会话分组改按本地日历日，夏令时回归通过；安装版待验。[适配证据](docs/evidence/upstream-6433-session-calendar-2026-12-11.md)

| 任务／状态 | 范围和当前结果 | 依据及放行条件 |
| --- | --- | --- |
| NATIVE-PATCH-REPLAY／首批重放与本地构建通过（2026-11-30） | 登记上游 `v0.9.0` 的 M0 桥接及 `c05942701` 后三个受管原生提交。CI 重放核对树摘要及 `HEAD` 漂移。两套重放树的 Core 均在本地 Windows 构建通过。 | [验收记录](docs/evidence/native-patch-replay-2026-11-30.md)。检查点之前的其他历史补丁保留在 Git 提交和 `PATCHES.md`，远程 CI 待首次运行。 |

## DOC-VIEWER 多格式阅读引擎升级（2026-11-25）

- **阅读导航与选区提问已部署（2026-11-26）。** 缩略图每批最多渲染 8 张，查找结果按命中页显示上下文并支持跳转，两个对照窗格独立操作。文本或表格选区可打开原生快速问答草稿，预选该文件并带入页码、文本位置或单元格范围，提交由用户触发。当页正文继续由原生问答按当前权限读取。源码基线 `2d20a78c2`。工作区 Web 与 Windows Lite 安装目录的入口 SHA-256 均为 `4592821a544a2edc353fc7f82344a0f59123fbf7b364e3c8242b52e7dff64d3a`，两处分别校验 506 个发布文件并保留运行配置。整目录备份在 `tmp/zrimo-reading-publish-20261126-225047`。前端全量测试 2537 通过、2 跳过、0 失败，六语审计、类型检查、构建和两处已部署资源的隔离 Edge 回归均退出 0，覆盖 DOCX 选区及 XLSX 单元格草稿。Windows Lite 原生 WebView2 窗口及真实模型回答待复核。
- **DV-P0 部分完成，DV-P1a 已通过隔离 Edge 冒烟。** 基线为 `87642ade`，候选为 `@zrimo/viewer@0.1.2`。候选包签名通过核验；多格式静态矩阵与 DOCX 及十种合成格式浏览器夹具通过。原型对照见 [首轮 DOCX 实测](docs/evidence/doc-viewer-poc-2026-11-25.md)。
- **DV-P1b 已实现并通过隔离 Edge 集成。** 根据用户选型，正式阅读中心的普通文档默认使用 Zrimo，支持 DOCX/DOCM/XLSX/XLSM/PPTX/PPTM/PPSX/DOC/XLS/PPT/PDF/CSV/TSV/PNG/JPEG/GIF/WebP/SVG/BMP/TIFF；保留原生读取鉴权、证据定位和兼容渲染。阅读窗格使用连续滚动布局（`layout: 'continuous'`），支持工作表切换、按页、搜索、全屏和适宽/整页。预览流上限 50 MiB。运行配置 `READER_DOCX_ENGINE: 'native'` 可切回原生。已验证生产构建及 DOCX 默认渲染、双窗、中文搜索、全屏、拒绝、超限和回退；另以合成夹具验证 XLSX/PDF/PNG/PPTX/CSV/SVG/JPG/WEBP/BMP/TIFF 的真实加载与画布渲染，验证 PDF/PPTX 连续多页滚动，并以 PDF+PPTX 验证双窗同时渲染；复杂业务件排版与双窗资源峰值已用 61 页 DOCX、20 页 PPTX、30 页 PDF 合成夹具及 PDF+PPTX 双窗采样补测。多格式设计见 [Zrimo 多格式阅读设计](docs/design/document-reader-zrimo-multiformat-2026-11-25.md)。
- **工作区 Web 已切换。** `D:/LanRAG-Next/web` 已使用该构建，保留原 `config.js`，并通过部署前后两次 Edge 浏览器夹具验证。整目录备份为 `tmp/doc-viewer-zrimo-web-backup-20261125-211001`。
- **Windows Lite 安装版资源已切换并启动。** 已逐文件验证 504 个构建文件，原 `config.js` 保留。已运行安装版 Core/Host 探针，真实测试 DOCX 的授权预览返回 200，匿名返回 401。使用安装目录资源的独立 Edge 回归通过。原安装资源备份为 `resources/web-backup-zrimo-20261125-211410`。
- **多格式与阅读体验第三轮已部署。** 搜索区按原生骨架改为三列卡片，打开/对照按钮与文档选择同一行，窄窗自动堆叠；阅读侧栏 18–24rem，标签页标题不再被 14em 截断；版本沿革、附件与关系列表压缩为单行省略，版本沿革日期只显示日期、移除重复的“当前观测版本”标签，阅读标签栏无多余纵向滚动条；附件行只保留图标、标题与打开/对照操作；打开/对照按钮均为纯图标方钮（眼睛/交换，aria-label/title 保留对应文字）。`frontend/dist` 505 个文件、入口 SHA-256 `4f1e25f65589cd07b8cc24cb663a40d3bce53931049945795f84afb9b71b4d9a`；`resources/web` 与 `tmp/doc-studio-windows-stage` 均为 505 个文件、同哈希，备份 `resources/web-backup-20261125-2359` 与 `tmp/doc-studio-windows-stage-backup-20261125-2359`，部署脚本 `tmp/deploy-doc-studio-web-20261125-2359.ps1`。
- **双页视图已实现并部署（2026-11-26）。** 应 m03785 请求，在 ZrimoReader 增加可选双页模式：同一已加载 viewer 通过 renderPage 渲染两块 canvas，按页对翻页，单页/双页图标切换，保留连续滚动与原生回退；六语新增 spreadPage/spread/singlePage/spreadFailed。DOCX 夹具验证两页 canvas、Pages 1–2 of 6、Pages 3–4 翻页与单页恢复。`frontend/dist` 505 个文件、入口 SHA-256 `882a3a9eb7209f178aa57c46b78e865ee9f1de347d7840803196c9b0035158ea`；`resources/web` 与 `tmp/doc-studio-windows-stage` 均 505 个文件、同哈希，备份 `resources/web-backup-20261126-0020` 与 `tmp/doc-studio-windows-stage-backup-20261126-0020`，部署脚本 `tmp/deploy-doc-studio-web-20261126-0020.ps1`，启动并确认 `LanRAG Desktop` PID 24096、`LanRAG Lite` PID 5408 运行。`npm test` 2539 tests / 2537 pass / 2 skip；type-check/build/check-i18n 退出 0。
- **安装版界面验收由用户复核。** 最新构建已切换并启动 `LanRAG Desktop`；用户明确自行验证，不再以截图替代验收。安装窗口内的单窗、双窗、搜索、全屏和双窗资源预算、跨库目标权限、附件失效及 Host 停止场景仍待用户确认。

## DOC-STUDIO 文档阅读中心与关联研读（2026-11-24）

- **文档关联第一轮（2026-12-07，已实现，Windows 安装版业务与界面点验通过）。** `sync/v0.9.1` 基线 `56fd02b73`。阅读中心快捷项明确打开或对照当前文件，可前往该文档的关系记录。关系详情依据记录保存的两端固定版本，核对记录身份和两端原生读权限后进入已有阅读路由。旧版原件无法核验时仅显示记录。前端定向 76 项、全量 2720 通过（2 跳过）、六语审计 16 项、类型检查、Lite Web 构建及 Host 定向测试均退出 0。Windows 安装版完成真实发布链、API 与界面点验：A/B 两端进入同一记录、固定版本仍指 B 旧版，旧正文不可读提示清楚、未跳新版，工作台按原文档 ID 打开 B 旧。验收库补最小 manual 旧版并发布新版；主库未动。首轮既有缺陷（已在后续修复中处理）：`target_inactive` 显示原始 i18n key；B 端关系页签偶发 409 提示。候选 Web 已部署到安装目录并核对哈希。[源码映射、自动化与实机点验](docs/evidence/document-relation-evidence-2026-12-07.md)
- **文档关联第一轮后续修复（2026-12-07 22:20–22:33，已实现、部署并复点，未提交）。** 六语把 14 个扁平 `relationReview.*` 改为嵌套，`target_inactive` 显示「关联目标已不是当前有效版本」；`model.ts` 回退文案同步。B 端 409 定位为 `GET .../business/related?document_id=94f24275...` 对 superseded 文档返回 `revision_conflict`；`BusinessView.vue` 仅对内嵌文档当前关联查询显示 warning，手动查询与记录写仍保留冲突提示。定向 29 项、check-i18n 16 项、type-check、Lite build 通过；新入口 `923ad0d3...`，`BusinessView-CzSWKmyp.js`，备份 `resources/web.relation-backup-20261207-223000`；隔离 Chrome 复点 B 旧关系页签 warning、详情新文案、固定版本证据不跳新版。

- **问答联动已加载到 Windows Lite 原生窗口（2026-11-28）。** 用主工作区前端生成包含「治理健康」和「文档问答」的合并构建，复用安装版 Core 和 Host。安装目录逐一校验 509 个发布文件，入口 SHA-256 `1e9d407732d0934ba57eea60aea8603d40cf288c9f88f3e8a5e6eec0c1dd6168`。原运行配置按哈希校验，回滚目录为安装目录下的 `resources/web-backup-reader-qa-20261128-004307`。前端全量测试 2654 通过、2 跳过、0 失败，类型检查、六语审计、构建和合并构建的隔离 Edge 回归均退出 0。重开后 Core `ok`、Host `ready`，实际服务返回新入口。WebView2 原生窗口显示文档阅读中心、31 页 DOCX 的阅读窗与新「文档问答」入口。本次原生验收范围为窗口和前端加载。
- **阅读中心与原生问答联动已发布至工作区 Web（2026-11-28）。** 文档问答菜单支持当前文档、A/B 对照和适用性草稿。按文件预选原生快速问答范围，用户确认后发送。答案的来源面板可返回原对照顺序和引用侧，重新核对文件哈希或手工 Markdown 内容指纹后定位。例外与冲突链接复用工作台记录筛选，反馈使用原答案的既有审核入口。源码基线 `e263b528e`，入口 SHA-256 `6fd426b4d01183693acec8f50c773fd6a875c0847459456ed955df030532c1c3`，校验 507 个发布文件，回滚目录 `tmp/reader-qa-web-backup-20261128-003525`。复用主工作区前端依赖。前端全量测试 2654 通过、2 跳过、0 失败，类型检查、构建、六语审计和发布前后隔离 Edge 回归均退出 0。浏览器覆盖问答草稿、范围限制、窄窗 B 位回跳、引用失配提示和反馈入口。真实模型回答和 Windows Lite 原生窗口待验收。
- 用户授权以完成整个改造为目标。Windows LanRAG Lite 是首要交付和验收环境。按 P0 原生预览双实例核验、P1 台账到原文和关联对照、P2 版本族／附件／引用／勘误与来源衔接、P3 桌面回归和旧图替代推进。
- 实施依据为[阅读中心 v1.1](docs/design/LanRAG-Next-文档阅读中心与关联研读系统-v1.1-最终方案-2026-11-24.md)及桌面优先代码审查。阅读只使用现有授权入口和事实。固定版本原件证据不足时显示记录，旧图在实际替代验收前保留。
- **当前里程碑**为 P1 阅读闭环通过隔离浏览器验收，并在 Windows Lite 安装版完成真实 DOCX 选择／预览和附件与模板面板验收；P2 和 P3 的部分代码已落地。仓库工作区基线为 `87642ade`，本轮 DOC-VIEWER 功能提交为 `d8445458`（`feat(document-reader): ship Zrimo multi-format reader with two-page view`；阅读中心实现提交 `5311e503`；核心构建基线 `d6057e41` / `batch6-1-gd6057e41`）。安装版前端已切换至入口 SHA-256 `882a3a9eb7209f178aa57c46b78e865ee9f1de347d7840803196c9b0035158ea`（2026-11-26 00:20，505 个文件）；安装版核心 `resources/REVISION` 为 `d6057e41`。

| 阶段 | 当前状态 | 剩余验收或工作 |
|---|---|---|
| P0 源码与原生预览核对 | 已确认冻结基线和原生预览复用契约。两个原生预览实例同时显示 Markdown，固定历史版本走记录展示。 | 用真实授权文档核验 PDF、DOCX、XLSX 等格式、双实例工具栏及权限边界。 |
| P1a 路由与单窗 | 阅读中心菜单、路由、原生文档选择与单窗预览已实现，类型检查、构建和六语键审计通过；Windows Lite 已验证“文档阅读中心”菜单、测试库选择和 DOCX 单窗预览。 | 继续补测 PDF／XLSX／图片以及无权限、异常预览。 |
| P1b 工作台阅读闭环 | Windows Chrome 使用隔离 API 夹具验证台账打开原文、同库关联加入双栏、关闭末标签后返回并恢复原详情，以及固定旧版不获取当前原文；安装版已通过真实 Core／Host 打开真实授权 DOCX。 | 在安装版完成台账抽屉→阅读中心→返回并恢复详情的真实往返。 |
| P2a／P2b 业务衔接与关系细节 | 代码已接入版本族沿革、附件入口、知识库与问答原文跳转、勘误对照入口和来源列表。固定版本原件无法核验时显示历史记录。安装版真实附件文档已验证父件提示本地化；按用户要求附件列表只保留标题与纯图标（眼睛/交换）打开、对照操作（aria-label/title 保留对应文字），不再显示摘要、序号、原文件与正文引用。 | 补齐待复核、修订及条款证据定位等链路，验证版本身份、附件许可、勘误撤回和返回状态。现有问答入口传递文档身份，阅读中心的条款锚点仍待贯通。 |
| P3a 阅读体验 | 双栏鼠标／键盘调宽、窄屏 A/B 切换、488px 内容区无横向溢出和简中／英文阅读页通过隔离浏览器回归。 | 核验阅读位置与标签恢复、双栏独立缩放、主题和真实桌面中英文界面。 |
| P3b 旧图替代 | 旧图已有跳转到阅读中心的入口。 | 验收关系、沿革和来源列表能覆盖旧图入口，完成旧链接兼容回归后再退役旧图 UI。 |

- **部署状态**：Windows Lite 安装目录 `resources/web` 已于 2026-11-26 00:20 切换至双页视图构建（505 个文件，入口 SHA-256 `882a3a9eb7209f178aa57c46b78e865ee9f1de347d7840803196c9b0035158ea`）；回滚目录为 `resources/web-backup-20261126-0020`，更早备份保留 `resources/web-backup-20261125-2359`、`resources/web-backup-20261125-2258`、`resources/web-backup-20261125-0020` 等。`tmp/doc-studio-windows-stage` 已同步为 505 个文件、同入口哈希；部署脚本为 `tmp/deploy-doc-studio-web-20261126-0020.ps1`。
- **验证记录**：`npm run check-i18n` 退出 0（15/15）；`npm run type-check && npm run build` 退出 0，`frontend/dist` 505 个文件、入口 SHA-256 `882a3a9eb7209f178aa57c46b78e865ee9f1de347d7840803196c9b0035158ea`；`npm test` 退出 0（2539 tests，2537 pass、2 skip、0 fail；使用 `C:\Program Files\Git\cmd` 置于 PATH 的 cmd.exe 运行，排除 POSIX shell 环境误报）；`node frontend/scripts/verify-document-reader.mjs`（带 DOCX、十种合成格式与复杂夹具）退出 0，覆盖 DOCX 双页 canvas、Pages 1–2／3–4 页对翻页和单页恢复及 PDF/PPTX 双页切换，XLSX/PDF/PNG/PPTX/CSV/SVG/JPG/WEBP/BMP/TIFF 多格式加载、PDF/PPTX 连续多页滚动、PDF+PPTX 双窗同时渲染、61 页 DOCX／20 页 PPTX／30 页 PDF 复杂业务件连续滚动（单窗浏览器堆采样峰值约 78–95 MiB，PDF+PPTX 双窗约 92–107 MiB）、488px 内容区无横向溢出、中文搜索、全屏、拒绝、超限、回退与切回原生；附件行仅保留标题与纯图标打开操作（截图 `tmp/doc-studio-reader-icononly.png`、双页截图 `tmp/doc-studio-reader-spread-20261126.png`）。Windows Lite 安装版已实测真实 DOCX 单窗预览与附件面板，附件文案本地化；最新构建已部署。
- **恢复顺序**为使用 `tmp/deploy-doc-studio-web-20261126-0020.ps1` 重新部署或从 `resources/web-backup-20261126-0020` 回滚；启动 Windows Lite 后校验 `resources/web/index.html` 哈希与候选一致，再验收真实文档和业务链路。旧图替代验收单独记录。

## 问答流程灰度验收（2026-11-21）

- 按审查清单完成期限证据约束、项目适用范围、勘误冲突确认、勘误降级与范围状态、Agent 前置取证和多轮引用。隔离候选通过按库回退、手工与二进制修订发布，真实 DeepSeek 请求与答案完成独立重判。生产部署未执行。构建标识、验收命令和边界见 [问答流程修复与隔离验收](docs/evidence/qa-hardening-2026-11-21.md)。

## 发布前收口（2026-11-19）

- P1 清理确认与自动清理按修订、状态及原生删除时间核对任务后再写，清理审计与删除同事务。旧确认返回冲突并保留主管理员或其他成员已经提交的保留决定。30 天证据批次从仍有待处理证据的 run 和版本选取，保留当前／根版本、条款关系和解析产物正在引用的证据，以及仍用于会话预算的指导用量。
- P1 启动器支持空库阶段及首库创建后的工作模式绑定。通过同一提交的归档构建 Core、Host 和前端发布包，部署入口可指定该发布目录。初始化审计命令及恢复边界见 [启动与运维指南](docs/operations/AgentRAG-启动与运维指南.md#初始化后发布)。真实 WSL 两库、Linux 发布包及浏览器联验仍需确认。
- P2 整库问答沿用 Bridge v1 的显式候选上限和请求大小限制。旧 200 份限制已移除，超限作为可区分的检索错误返回，仍由 Host 逐项决定活跃文档。受管路径的 200／201 份边界在 Core 定向回归覆盖范围内，待具备 CGO 的环境执行该包。Agentic 问答人工质量评估按用户要求延后。

## 文档族语义整改（2026-11-09）

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| DOC-WORKBENCH-RETENTION／已实施（2026-11-18） | schema 35 与 `extensions/retention/` 实现 provenance/快照证据 30 天滚动保留；清理铃铛扩展到共享空间成员。 | 用户 2026-11-18 要求处理剩余两项待办：证据表保留期与共享成员通知。 | 见 [实施与验证记录](docs/evidence/document-list-cleanup-2026-11-18.md)。retention 单测通过（旧 run 儿童证据被剪、run 头保留、family root 证据保留）；Core handler 新增 recipient 单测通过。 | 工作台「全部文档」改用原生 `knowledges` 作为文档集合来源，已删除文档不再以 UUID 显示；新增 30 天清理队列（schema 34）、「待清理」标签与保留/确认操作；到期提醒接入原生顶部铃铛通知。文件：`extensions/management/{list,read,cleanup}.go`、`extensions/cleanup/`、`extensions/host/cleanup_notifier.go`、`extensions/store/migrations/034_cleanup_tasks.sql`、Core 内部通知薄端点、前端 lifecycle 视图与六个语言包。 | 用户 2026-11-18 要求按 30 天设计、清理要有提示，且列表与原生一致、通知进原生铃铛。 | 见 [实施与验证记录](docs/evidence/document-list-cleanup-2026-11-18.md)。extensions 全量测试（除既有 host 基线失败用例）、Core 变更包测试、前端 type-check/build/test/i18n 通过；实机 overview total=76、待清理 12 条、铃铛 1 条。provenance 证据表保留期、共享空间其他成员通知另行处理。 |
| DOC-WORKBENCH／已实施，隔离联合验收通过 | `/platform/documents` 收敛六个旧导航；单文档详情接入日期、版本族、关系、图、审计、建议及修订；schema 28 区分提交摘录、意见和审核定稿。 | 用户批准的文档工作台交互设计。 | Core、Host 与 Chrome 联合 E2E 退出 0，验证文档级读取、方向、跨库拒绝、反馈审核权限及审批激活后同来源引用指导。正式启用前检查 schema 28 备份恢复、真实账号权限和旧接口消费情况。只读账号提交需另行确认原生授权范围。 |
| DOC-WORKBENCH-FOLLOWUP／已实施并完成本机正式切换（2026-11-11） | `extensions/business/{feedback,family_workspace}.go` 和单文档抽屉补齐双向补充关系、建议处理审计及拆分发布批次。REL-04 升级检查按仓库迁移序列核对。 | 2026-11-10 接口复审和用户要求补齐工作台、完善迁移。 | 正式扩展库 19→28，两库完整性及扩展外键通过，登录态复验七个详情标签和反馈审核。部署前的 19 版快照保留。旧业务族映射继续依赖明确确认。见 [工作台实施与切换记录](docs/superpowers/plans/2026-11-10-document-workbench.md)。 |
| DOC-WORKBENCH-AUDIT／已实施，隔离与生产 E2E 通过（2026-11-14） | 按 [工作台审计](docs/evidence/document-workbench-audit-2026-11-13.md) 完成：overview/list 统一 verified current 与降级标记；family workspace 跨库关系/补充 incoming/outgoing；review inbox 增加 lifecycle/availability 门禁；overview 批量注解与标题 fallback 分块；前端 knowledgeBases、跨库 open/query/title、dirty/409/degraded、待复核标题、表格排序、URL 状态与 authority 轻量化。文件：`extensions/management/{read,list,server}.go`、`extensions/business/{family_workspace,feedback,related}.go`、`extensions/review/service.go`、前端 lifecycle/families/business/lineage。 | 用户 2026-11-13 明确“先按建议推进”（m07773）；审计报告 P0-1/P0-2/P0-3 与 P1 优先。 | `go test -mod=readonly ./... -count=1`、`go vet -mod=readonly ./...`、`npm run type-check`、`npm run build` 通过；新增 corrupt current、跨库 family relation、review stale/availability、附件父件日期测试。隔离 `governance_e2e.py` 联合回归退出 0，覆盖 `[DOCUMENT-WORKBENCH]`、`[DOCUMENT-FEEDBACK]`、`[FAM-04-WORKSPACE]`、`[AGENT-SEARCH-ACTIVE]` 等标记（报告 `docs/evidence/document-workbench-e2e-2026-11-13.log`）。测试夹具的临时 `Unrelated workbench source` 在 guidance 反例后清理，避免污染后续 Agent search provenance。CreateForm 从目标文档创建跨库关系时按 2026-11-17 用户决策**禁用入口并明确提示前往源知识库发起**（不改后端）；family_suggestions 保持单 KB；待复核列表新增 review_due 正序/倒序筛选，证据见[`docs/evidence/workbench-ui-final-2026-11-17.md`](docs/evidence/workbench-ui-final-2026-11-17.md)；2026-11-14 隔离 Core/Host + 真实 Chrome 浏览器 E2E 退出 0，覆盖 `[DOCUMENT-WORKBENCH]`、`[DOCUMENT-FEEDBACK]`、`[FAM-04-WORKSPACE]`、`[FAM-04-BROWSER]`、`[FAM-04-SUGGESTIONS]`、`[FAM-04-JWT]` 等标记（报告 `docs/evidence/document-workbench-browser-e2e-2026-11-14.log`）；同日完成正式生产登录态 Core/Host 浏览器 E2E：旧入口跳转、侧栏、台账搜索、详情日期表单、关系图、治理记录与只读角色通过，生产库无反馈记录，反馈审批/引用仅由隔离 E2E 覆盖（报告 `docs/evidence/document-workbench-production-e2e-2026-11-14.md`）。 |
| DOC-WORKBENCH-AUTHORITY／已实施（2026-11-15） | 工作台内嵌版本族/业务视图直接复用 `LifecycleView` 已读取的 `can_write`，scope 内嵌模式不再为权限额外请求 `overview`；未提供权限时保留原 `overview` 回退。文件：`frontend/src/views/lifecycle/LifecycleView.vue`、`frontend/src/views/families/FamilyWorkspaceView.vue`、`frontend/src/views/business/BusinessView.vue` 及两处组件测试。 | 2026-11-15 用户要求按当前文档工作台设计要求继续推进；审计报告 §6/§10-C2 的“轻量 authority/can_write 或复用 workspace header”。 | `npm run type-check`、`npm run build` 退出 0；`npx tsx --test src/views/families/component.test.ts src/views/business/component.test.ts` 16/16 通过；完整 `npm test` 2421 项中 2417 通过、3 个既有 Git for Windows POSIX shell 环境失败、1 skip。 |
| DOC-WORKBENCH-HEAD-RECOVERY／已实施（2026-11-15） | 文档族工作台在发布头缺失时显示告警，并在当前成员页提供“选择可用成员 + 恢复原因 + 二次确认”的恢复表单；调用既有 `family_head_recover`，保留历史记录和审计。文件：`frontend/src/views/families/FamilyWorkspaceView.vue`、`frontend/src/api/{families,business}.ts` 及组件测试。 | 2026-11-15 用户要求继续推进；`PROJECT_CONTEXT` 规定发布头缺失只能通过显式确认的 `family_head_recover` 恢复，但原工作台缺少操作入口。 | `npm run type-check`、`npm run build`、`npx tsx --test src/views/families/component.test.ts src/views/business/component.test.ts`（17/17）、`go test -mod=readonly ./business ./management -count=1` 均通过；完整 `npm test` 2422 项中 2418 通过、3 个既有 Git for Windows POSIX shell 环境失败、1 skip；未修改原生核心或迁移。 |
| ATTACH-ACCESS／已实施并完成本机正式切换（2026-11-11） | 单文件下载、预览、批量下载和 `/files` 复用同一附件许可。 | 接口审查实测失效附件仍可通过三个入口读取。 | 隔离 REL-04 验证过期、Host 离线和删除窗口返回 403，混合批次不生成 ZIP。正式登录态读回生效附件，覆盖四类入口。新增原件访问入口或变更原生存储路径布局时重审。 |
| FAM-P1／已实施，隔离验证通过 | `extensions/retrieval/` 在许可时读取有效期和原生状态；`extensions/business/` 普通修订先绑定禁用草稿，索引完成后以同一治理事务释放目标、使旧件失效；`extensions/mcp/` 按原生范围返回补充通知与核验过的附件。 | 治理架构审查发现日扫间隔内过期、发布中泄漏和关联回复越界。 | 扩展全量测试及隔离 Core/Host 联合回归退出 0。已复现并阻断原生已索引但未发布的目标、旧版丢回执未绑定的侧车，以及切换后新件依赖失效的情形。正式部署前只读盘点旧版进行中的发布并复验正式环境 MCP。 |
| FAM-01／已实施，隔离验收通过 | 扩展 schema 23 和 `extensions/business/family.go` 提供同库人工建族、成员加入／移出及查询，独立返回业务族和观察链 ID。见 [架构决策](docs/design/ADR-Document-Family-2026-11-09.md)。 | Frozen §8.1、§9.1、§17.2；图、提案和原生标签的 `family_id` 当前语义冲突。 | schema 22 升级和外键检查、幂等、跨库拒绝、并发单赢家和审计回滚通过。隔离 Core/Host E2E 验证三份独立文档同族，原生读入口随 FAM-04 联合复验。正式启用前复验部署和授权。 |
| FAM-02／已实施，隔离验收通过 | 扩展 schema 24 和 `extensions/business/family_replacement.go` 实现同族替代的明确确认、预约、版本锁定和原子切换。 | 替代需产生治理效果；归族和候选均不能触发生效。 | 定向测试覆盖竞争审批、版本漂移、审计回滚。隔离 Core/Host 通过 `AGENTRAG_FAMILY_REPLACEMENT_E2E=1` 复验预约前后 RAG/Agent 放行集、自动执行和血缘方向。正式启用前复验角色权限和实例配置。 |
| FAM-02-HISTORY／已上线并完成正式补录（2026-11-11） | 在版本族工作台按生效日查看更替，阻止过期草案直接批准，连续到期草案可从当前发布件整链预览和确认。 | 用户确认保留 2014→2018，并补录 2020-01-01、2024-01-01、2024-09-01 三段。 | 隔离治理 E2E 与正式登录态回读均通过。正式工作台四段已执行，2024 年 9 月版为当前发布件。正式 RAG／Agent 许可均排除四份旧件。见 [实施与上线记录](docs/superpowers/plans/2026-11-09-fam-02.md)。后续补录其他版本链时重新核对日期及版本锁。 |
| FAM-03／正式库只读盘点完成（2026-11-11） | `extensions/business/family_backfill.go` 提供只读盘点、显式确认、历史发布头和映射。分库切换仅处理当前成员及曾明确纳入投影的文档。 | 发布提案、观察链和旧标签均不足以证明业务族归属。 | 隔离回归验证幂等确认、图和标签回切、用户标签保留。正式配置唯一知识库的快照显示 2 个现有业务族、7 份成员文档、0 个旧发布链回填候选。正式投影未启用。2026-11-15 工作台已增加投影状态、待处理/失败任务和显式确认的开关入口，未改变正式库开关；新增旧链候选时再审核映射并评估试切。见 [正式盘点记录](docs/superpowers/plans/2026-11-09-fam-03.md)。 |
| FAM-04／已实施，隔离联合验收通过 | [工作台与验收记录](docs/superpowers/plans/2026-11-10-fam-04.md)。工作台聚合成员、关系、生命周期和审计。扩展 schema 27 支持同库扫描、证据、分库评分和建议确认／忽略。原生 JWT 开放五项只读动作。 | 用户的文档族工作台构想及 Frozen §9.2。 | Core、Host 与 Chrome 联合 E2E 退出 0。管理员和只读成员权限、跨库拒绝、候选证据及忽略持久化均通过，同轮复验 FAM-02、FAM-03。正式启用建议前每库用 20–50 组人工标注验证精确率 ≥ 0.70、召回率 ≥ 0.60。正式库迁移另需备份恢复演练、映射审批和分库回切验证。 |
| FAM-REVIEW／部分已实施 | `family.go`、`family_replacement.go`、`taggov/family.go` 与 `lineage/graph.go` 修复成员历史、附件端点、版本证据、标签保护、发布头绕过与补充撤销。 | 2026-11-10 工作区复审。 | 正式库观察链覆盖已核查。54 份缺少观察链的生效文件中，53 份在正式库副本通过快照接口、幂等采集和工作台未归族查询，另 1 份确认为空 DOCX。空件需由业务确认是否替换原件。原生删除对账、发布头缺失恢复、状态词表和历史检索边界继续复核。见 [零分块排查与副本验证](docs/superpowers/plans/2026-11-09-fam-03.md#零分块排查与副本验证2026-11-11)。2026-11-15 已补原生删除后 `FamilyMembers`/`FamilyWorkspace` availability 对账测试；发布头缺失恢复已补工作台入口；状态词表已补 `historical`/`removed` 标签；历史检索边界由 `related_test` 的 revoked/stale 排除和 `family_workspace_test` 的当前/历史分离覆盖；生产库只读对账见[`docs/evidence/fam-review-production-recon-2026-11-15.md`](docs/evidence/fam-review-production-recon-2026-11-15.md)。 |

## 一键启动（2026-11-05）

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| ONEKEY-01／已接线并实测（主链，2026-11-07 复验） | Windows `start.cmd`＋`scripts/onekey.ps1`，WSL `start-all.sh`（status/doctor/logs/token/stop 子命令），`launcher_config.py` 的 `plan`/`token`/`mcp-key` 与 STATE_ONLY 状态键；WSL 网络自愈（nat→mirrored）、supervisor 令牌只生成一次、模型按 spec 逐台 ensure running 并做能力验真、Core/Host 幂等复用；8GB GPU 上 rerank 遇 `capacity_exceeded` 时自动以 `gpu_layers=0` CPU-only 重试。 | 用户 2026-11-05 要求一键启动，并选定“Windows 伞＋WSL 半壳、自动切 mirrored、docreader 纳入、签发专用 MCP key”。 | 2026-11-07 实测：WSL 3.0.3.0 恢复 mirrored；Docker/docreader 冷启动 healthy、MinerU 与 supervisor ready、embedding 2560 维、rerank 首次 GPU 启动成功；容量不足时自动 CPU 兜底（本次未触发，CPU-only 手工验证通过）；Core/Host ready、Windows 浏览器 `http://127.0.0.1:18880/` 200、`/bridge/healthz` ok；`start.cmd -Stop` 全停 exit 0，`status`/`doctor`/`token` 正常。mcp-key 仍未签发（需原生登录凭据）。 |
| ONEKEY-02／部分完成（docreader 已验证） | docreader 自动拉起与配置已实测（host override 发布 50051、`AGENTRAG_DOCREADER_IMAGE` 固定镜像、`DOCREADER_ADDR` 按可达性写入）；`launcher_config.py mcp-key` 交互签发 + `register_related_mcp.py` 刷新目录仍待跑通一次。 | 同上 | 首次拉取超时/失败时重审镜像源与提示文案；mcp-key 跑通一次后在此补记结果。 |

## SQLite 存储性能与 Management Overview 可用性整改（2026-11-07）

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| SQLITE-P0／已完成（2026-11-07 实机复验） | 管理页 `overview` 在 native `ATTACH` 遇到 `SQLITE_BUSY`/`SQLITE_LOCKED`/`SQLITE_CANTOPEN` 时降级为扩展库查询 + `titles()` 批量标题，响应标记 `degraded=true`、`degraded_reason=native_database_unavailable`；数据库损坏、SQL/Schema 错误仍返回错误。文件：`extensions/management/list.go`、`read.go`、`extensions/store/native_view.go`、`extensions/management/read_test.go`。 | 用户 2026-11-07 确认三层次根因：Core 9p+单连接、Host `ATTACH` 失败+回退过窄、前端放大；用户明确要求允许降级但不得伪装完整成功。 | `go test -mod=readonly ./management ./store -count=1` 通过；`TestOverviewCannotOpenNativeFallsBack` 覆盖 `SQLITE_CANTOPEN` 降级（`degraded=true`、批量标题）；重建 Host 后实机 `overview` HTTP 200、132ms、total=69、20 条首页，`degraded=false`（该次 native join 已恢复）；隔离测试（缺失 native path + fake Core 标题服务）`overview` HTTP 200、`degraded=true`、`degraded_reason=native_database_unavailable`、20 条首页且标题正常。扩展库损坏/SQL错误仍为 503。 |
| SQLITE-P1／已完成（2026-11-07 WSL ext4 迁移） | 备份 `data/weknora.db` 与 `data/agentrag_ext.db`，停止 Core/Host 写入后迁移到 WSL ext4 `/home/ybochuan/.local/share/agentrag/`，修改 `data/agentrag-launcher.json` 的 `DB_PATH`/`AGENTRAG_EXT_DB`；迁移前后 `PRAGMA integrity_check` 与记录数核对，复测知识库列表/文档列表接口。文件：启动配置与 `docs/operations/AgentRAG-启动与运维指南.md`。 | 用户 2026-11-07 采纳“数据库迁移到 WSL ext4”为首要基础设施调整，要求迁移前停写、备份、处理 WAL/SHM，不能直接复制运行中的数据库。 | 备份 `data/backups/p1-20261107-143930/`：两库与 launcher 状态完整；四份数据库 `integrity_check=ok`、`foreign_key_check=0`、关键表计数一致。迁移后 10 次：`knowledge_bases` P50=4.2ms/P95=15.6ms、`knowledge_list` P50=9.2ms/P95=10.6ms、Host `overview` 10/10 HTTP 200 P50=7.8ms/P95=10.2ms、degraded=false、total=69；业务接口 rules/reviews/relation/feedback/guidance/revision 均 200（1.4–2.5ms），lineage_graph 200（10ms），knowledge-search 200（2.48s）。原始数据库未删除、未覆盖。 |
| SQLITE-P2／P2-A A4 完成、P2-B 评估完成、P2-C 已提交（0ab3bbd）、P2-D 轮询优化已提交（5dd40b9）、P2-E 性能监控审计完成（2026-11-07）、P2-E-01 离线基线完成（2026-11-08）、P2-E-02 最小埋点完成（2026-11-08） | 评估 Core `SetMaxOpenConns(1)`/WAL/读写连接池；前端 `documentTitle` 批量查询、合并重复 `api.list`、减少 5 秒轮询并将 Overview/业务数据独立加载；P2-A 已完成 A4-01～A4-04：Core readiness 启动门控、错误分类脱敏、5→10→20→40→60 秒退避与恢复/幂等测试；A4-05 Outbox dead-letter 明确暂缓；审计见 `docs/evidence/P2-A-reconciliation-2026-11-07.md`，修复证据见 `docs/evidence/P2-A-reconciliation-fix-2026-11-07.md`。P2-B 已完成只读审计、空载读并发、ext4 WAL 写压测、隔离 Core 写读竞争与混合负载测量，结论为暂不修改 Core 连接池/WAL，证据见 `docs/evidence/P2-B-sqlite-pool-wal-2026-11-07.md`。文件：`extensions/weknora/client.go`、`extensions/ingest/reconcile.go`、`extensions/host/runtime.go` 及测试。 | 用户 2026-11-07 同意第二阶段优化，并强调不能简单把连接池从 1 改成 10，需先做并发/事务测试；P2-A 完整 A4 已获用户批准。 | P2-A A4：`go test -mod=readonly ./... -count=1` 全扩展包 PASS、`go vet`/`go build`/模块边界 PASS；生产启动 `data/launcher-run-lY5BJT` 无 `reconciliation_failed`，SIGSTOP/SIGCONT Core 时 Host 保持运行并恢复对账。P2-B：`data/p2b-read-concurrency.json`、`p2b-sqlite-read.json`、`p2b-sqlite-write.json`、`p2b-core-write-contention.json`、`p2b-mixed.json` 全部完成；16 并发 `knowledge_list` P95 75.51ms 全 200，ext4 写压测期间隔离 Core 读 P95 13.5–14.2ms 无错误，结论为暂不修改连接池/WAL；P2-C 已实现批量标题、KB 列表/文档选择器缓存、Business tab 与 Lifecycle Reviews 独立加载、Overview 错误隔离，`npm run type-check`/`npm run build` exit 0，`npm test` 2402 项、2398 pass、1 skipped、3 个既有 POSIX shell 环境失败，缓存一致性与竞态定向测试 17/17，真实浏览器 fixture 已验证请求数；P2-D 实施与验收：`npm run type-check`/`npm run build` exit 0，`npm test` 2405 项、2401 pass、1 skipped、3 个既有 POSIX shell 环境失败；headless Chrome fixture 验证隐藏/恢复/卸载请求计数，证据见 `docs/evidence/P2-D-polling-audit-2026-11-07.md`；P2-E 只读审计完成，现有可观测能力、指标缺口与最小契约见 `docs/evidence/P2-E-performance-monitoring-audit-2026-11-07.md`（P2-E-02 最小埋点已实现）；P2-E-01 离线基线完成，脚本/测试为 `extensions/scripts/p2e_offline_baseline.py`、`p2e_offline_baseline_test.py`，6/6 tests pass，真实 run `MZLn17` 解析 7,423 条请求且 parse_errors=0，Outbox 174 条 dead，证据见 `docs/evidence/P2-E-01-offline-baseline-2026-11-08.md`；P2-E-02 实现 Core HTTP RED、SQLite slow/busy/locked/DBStats、Host reconciliation/Outbox 指标，`go test -mod=readonly ./internal/metrics`、`internal/middleware` 文件级测试及 `cd extensions && go test -mod=readonly ./...` 全部通过，证据见 `docs/evidence/P2-E-02-minimal-metrics-2026-11-08.md`。 |
| RAG-PERF-01／只读拆解完成（2026-11-08）；P2-E P1 RAG 阶段指标完成（2026-11-08）；RAG-ISOLATION-01／已完成（2026-11-08） | 解释 P2-B 混合负载 `knowledge_search` P50 11.8s：按日志将 `knowledge_search` 拆成 `chunk_search`/`chunk_rerank`/`chunk_merge`/`filter_top_k`，区分冷启动/并发排队与远程 rerank。证据：`docs/evidence/RAG-mixed-load-analysis-2026-11-08.md`。后续隔离实验已完成，见 `docs/evidence/RAG-isolation-experiment-2026-11-08.md`；P2-E P1 阶段指标已实现，见 `docs/evidence/P2-E-P1-rag-stage-metrics-2026-11-08.md`。 | 用户 2026-11-08 要求按 P2-B 建议继续定位 RAG 混合负载延迟，不改服务/数据库。 | 只读日志分析完成：第一波搜索 6.214–6.482s、rerank 6.557–7.021s、总 13.243–13.635s；第二波搜索 2.183–2.399s、rerank 5.581–7.772s、总 8.030–10.239s；merge/filter <0.25s；单请求 rerank 4.172–4.880s，离群 rerank 17.714s。后续 P2-E P1 已实现 `rag_stage_duration_seconds`/`rag_stage_errors_total`/`rag_stage_empty_total` 指标，`internal/metrics` 测试通过。隔离实验：预热后 `search_only` P50 6.21s、`search_list` 4.09s、`search_host_overview` 5.74s，三组搜索 P95 18–20s；列表 P50 18.24ms、Overview P50 26.88ms，未发现稳定额外拖慢。带指标复跑（run `mkZb0T`）：搜索 P50 3.51/4.96/5.11s，`chunk_rerank` 占搜索总耗时约 82.8%，`chunk_search` 约 15.9%，`SQLITE_BUSY`/`locked` 为 0；证据见 `docs/evidence/RAG-isolation-metrics-2026-11-08.md`。 |
| SQLITE-ACCEPT／已完成（2026-11-07 先于 P2 的联合回归） | 完成 P0/P1 后做一次完整联合回归；验收基线：知识库列表 <500ms、文档列表 <1s、Overview 200、Rules/Reviews/Business 列表正常、后台对账稳定。证据：`docs/evidence/SQLITE-ACCEPT-2026-11-07.md`。 | 用户 2026-11-07 最终建议：先不要继续开发新的 M6 功能，先处理本专项再完整回归；并明确先做联合回归、再进入 P2。 | 六阶段回归结果见证据文档；P2-A A4 已完成（见 `docs/evidence/P2-A-reconciliation-fix-2026-11-07.md`）；MCP key/真实 XLSX 解析为已知限制。 |

**Core／Host 联通首批（2026-12-11）**：单库对账故障独立退避；现有健康页区分原生扫描和标签写回；详情的最近投影不再受复核提醒影响。云端回归完成，Windows 安装版待验。[证据与验收](docs/evidence/host-scoped-reconciliation-health-2026-12-11.md)

## 关联文件MCP（2026-11-03）

- 状态：代码接线（含 `relations` 同库/跨库关联元数据）与组件验证完成，部署/真实模型自主调用待验。

**Host 生命周期快照读优化（2026-12-11）**：无依赖普通文档先同时核对声明历史和当前指针，不跳过生命周期检查；万文档稳定轮同机夹具 3.35 → 2.77 秒。Windows 与有依赖库性能待验。[快路径与证据](docs/evidence/host-dependency-snapshot-fast-path-2026-12-11.md)

- 期望结果：Agent通过原生按需发现调用query_related_docs，返回active补充通知、关联元数据、附件及下载卡片；文件见`extensions/mcp/`、原生MCP薄白名单/运行范围DTO及前端结构化结果适配。
- 依据：用户明确授权MCP白名单、/mcp、提示词和验证方法；attachment_of不在现有schema，沿用阶段一Metadata，不改迁移。
- 何时重新审视：生产重编译与连接注册后，按`docs/operations/query-related-docs-MCP.md`验证真实模型；新增跨库/标签范围或attachment_of事实时重新审视。

**Core／Host 对账性能基线（2026-12-11）**：万文档无变化仍刷新 10,000 条观察时间，不新增生命周期事实或意图。会先定位 Host 生命周期快照成本，再决定批处理；真实 Core 与 Windows 争用待验。[性能证据](docs/evidence/host-reconciliation-scale-baseline-2026-12-11.md)

**Host 对账批写观察时间（2026-12-11）**：仅合并同 scope 未变化记录；有变化、陈旧或冲突则回滚小批再走原路径。万文档空闲夹具 2.74 → 1.69 秒；Windows 导入争用待验。[批写对照](docs/evidence/host-observation-touch-batch-2026-12-11.md)

**Host 规则查询去临时排序（2026-12-11）**：同租户原主键选库覆盖／租户默认，保留事务内规则 token 与重验；本轮万文档稳定夹具 2.72 → 2.52 秒。Windows 待验。[对照证据](docs/evidence/host-rule-index-order-2026-12-11.md)

## 附件阶段二／三（2026-11-03）

**附件优化第 5–7 项（2026-12-11）**：卡片区分标题、原文件名与来源，保存历史区分本地文件与来源版本；万文档回环基线已测，两条链路均有每次 100 次列表读取。真实 Windows Core/Host 性能和安装版交互待验。[容量基线与后续](docs/evidence/attachment-scale-baseline-2026-12-11.md)

**附件解析进度刷新（2026-12-11）**：纯解析进度仅更新附件面板。解析终态、标题及归属等变化继续刷新概览；已复现旧行为并通过定向回归，Windows 安装版待验。[刷新回归](docs/evidence/attachment-overview-polling-2026-12-11.md)

**附件大库分页（2026-12-11）**：原生附件列表每页 100 → 250，超出原响应预算才从第一页按 100 条重读；不改权限、不漏读尾页。万文档夹具和 Windows 实机口径分开。[分页证据](docs/evidence/attachment-native-pagination-budget-2026-12-11.md)

**附件待办批读（2026-12-11）**：移除状态每组最多 128 个主件按当前版本批读，保留权限、归属、排序及截断；SQLite 与 Host 夹具通过，Windows 实机待验。[批读证据](docs/evidence/attachment-task-removal-batch-2026-12-11.md)

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| ATTACH-04／已接线并验证 | 主命中关联附件、直接命中自身链接；`weknora/attachment_read.go`、`retrieval/attachments.go`、Bridge after-retrieve、原生RAG/Agent薄DTO | 用户明确授权阶段二 | 真实Core/Host/原生上传后的RAG主/子和Agent均返回下载Metadata；增强失败不保留旧链接。原生API、检索输出和权限形态变化时重审。 |
| ATTACH-05／已接线并验证 | 父active前置条件、附件点击时许可；`retrieval/policy.go`及原生下载薄门卫 | 用户明确授权阶段三 | active/stale/archived/缺失及元数据故障单测；真实父active→stale而子保持active，链接消失、旧下载403；停Host旧地址403。不包括原生/files、signed grant和流中撤销，相关需求另行审视。 |
| ATTACH-06／已交付（聊天配套） | TDesign卡片、RAG/Agent去重、登录下载和Markdown链接点击；`RelatedAttachments.vue`及相关工具/薄渲染 | 用户明确要求原生聊天UI | 全前端2379项中2378通过/1既有skip；type-check/build退出0；实际组件浏览器下载字节核对、403提示及截图。完整App生产替换未执行；新消息/嵌入页协议变化时重审。 |
| ATTACH-07A／已交付并生产验证（2026-11-08） | DOCX/Office附件真实标题识别、正文附件引用映射、`ext_attachment_semantics` v14、Bridge DTO可选语义字段、`RelatedAttachments.vue`语义卡片与排序；`extensions/parser/attachment/semantic.go`、`importer.go`、`extensions/store/attachment_semantics.go`、`extensions/retrieval/attachments.go`、`frontend/src/components/RelatedAttachments.vue`、`frontend/src/utils/relatedAttachments.ts`及`extensions/cmd/attachment-backfill/`。 | 用户2026-11-07选择ATTACH-07A最小闭环：先做DOCX/Office标题、正文引用映射、扩展库存储、接口、聊天卡片和现有附件回填；管理端与PDF/PPTX后续。 | 扩展`go build`/`go test ./...`/`go vet`/模块边界全通过；前端type-check、排序单测5/5、全量`npm test` 2406项2401通过/4个既有环境失败（3个POSIX shell依赖Git for Windows usr/bin、1个cache TTL时序）/1 skip、build退出0。生产ext DB已备份并迁移schema14、语义表17行（confirmed11/candidate5/unmatched1）；新Host `/bridge/after-retrieve` 对0fa411f8返回4条带`display_name/reference_title/parent_title`的附件，678a8d05仍0（6个deleting/disabled）；`web`已同步并重启；登录态聊天UI已目视验收：新回答显示「相关附件（7） 可下载」、语义标题、原文件、对应正文、来源与下载按钮，candidate 项显示「待确认」。 |
| ATTACH-08A／自动归属已接线并隔离验收 | schema15、上传意图及回执恢复、附件→主件的系统关系、文档关联列表、同库图投影及读取核对。复用 `parser/attachment`、`store/attachment_links.go`、`business/feedback.go`、`lineage/graph.go`、`retrieval` 与现有前端入口。另提供 `attachment-backfill -audit-ownership`。 | 用户确认 ATTACH-07A 并要求开始文档关联改造。旧标签和语义映射只作兼容读取。 | 丢响应、重启、版本不符、缺失父件、图中方向和版本隔离通过。隔离 Core/Host 上传两附录、JWT 关联列表、原生分块、重提取同 ID、RAG/Agent 下载和过期/断 Host 拒绝均验证。扩展全量测试、构建、vet、模块门禁、受影响四包 Linux race、前端 type-check/build 均退出0，前端 2405 通过、1 跳过。只读盘点前后两库哈希相同。2026-11-13 补充：关系图对无版本族活跃附件用归属记录合成文档节点；生命周期快照读取时动态继承父件生效/失效日期（不复制子件注解，父件日期变化即时反映，父件到期后的重评估可使附件进入`stale`），文档关联列表展示该继承日期。正式部署前先盘点旧附件。 |
| ATTACH-08B／删除联动已接线并隔离验收 | `executeKnowledgeDelete` 薄接线、schema16、上传围栏、原生软删除证明、子件清理续跑与文档关联状态。实现位于 `extensions/attachmentcleanup/`、`store/migrations/016_attachment_cleanup.sql`、`bridge/attachment_delete.go` 和 `weknora/attachment_delete.go`。 | 用户要求继续所提议的下一步；保留原生异步接口和删除算法。只自动清理有确认回执的同库受管附件。 | `attachment_e2e.py --cleanup` 退出0，真实候选 Core/Host 通过离线拒绝、重启恢复、单删、批删、清空库以及零活跃分块与向量索引记录核对。批量意图回滚、未提交上传围栏和错误归属保留已测试。正式部署、旧附件归属核验、主件替换及其他原生删除入口另审。 |
| 附件工作台 P0–P1／待原生联验（2026-11-19） | 扩展 schema 37。整库删除和数据源操作接入删除保护，原件与有归属的派生资源按索引回执和原生删除记录回收。提取清单只在完整时用于退役。共享模板按关系修订保存正文引用。工作台展示逐项导入结果并支持重试。 | 用户批准附件管理 v1.0 及 P0–P1 整改。 | 扩展构建、静态检查、模块边界检查、前端类型检查和生产构建通过。旧派生资源缺归属时保留复核状态。Windows 环境的 Core CGO 与浏览器联验仍待完成。生产未切换。 |

相关证据：`docs/evidence/attachment-downloads-2026-11-03.md`、`docs/evidence/attachment-semantics-2026-11-07.md`、`tmp/attach-08-e2e.log`、`tmp/attach-08b-e2e.log`。

文档关联总清单见 [文档关联总体改造](docs/design/文档关联总体改造.md)。REL-04 已完成正式切换、登录态验收、真实 DOCX 与问答联调及旧版回滚演练，扩展库已升至 schema 18。ATTACH-08D 的换版重解析在隔离库验证，当前原生未提供公开换版上传入口。见 [REL-04 发布与回滚](docs/operations/REL-04-发布与回滚.md)。

| 任务 | 期望结果 | 依据 | 何时重新审视 |
|---|---|---|---|
| ATTACH-08C 真实库回填／已完成（2026-11-08） | 按审核清单登记 23 条同库历史附件归属，启用随主件治理。 | 停写备份两库，重新提取后与批准清单逐项一致。应用退出 0，范围内未确认旧归属为 0。重启后管理接口读回 23 条 `attachment_of`，两库完整性和扩展外键检查通过。见 [REL-04 发布与回滚](docs/operations/REL-04-发布与回滚.md#历史附件)。 | 新增旧库、存储后端或路径规则变化时，重新按库核验。 |
| REL-03 工作台按文档查关联／预览验收通过（2026-11-08） | 标题筛选定位生效文档，从记录详情或结果继续查两端关系，进入同库关联图。查询结果补齐标题并丢弃过时响应。 | 沿用原生已授权的标题筛选、当前关系查询和图路由。18 项定向回归、前端全量 2408 通过／1 跳过、类型检查和独立构建均退出 0。登录态预览验证真实标题筛选、两条有效关系、继续查询及同库关系图。 | 正式静态资源部署时复查；扩展关系类型或跨库权限变更时重审。 |
| REL-05 制度拆分发布／已上线（2026-11-08） | 首份新制度正式发布时旧制度失效，后续分件继续追溯同一旧版本。 | 隔离环境通过登录态发布与回滚验收。正式切换前停写备份两库，确认扩展库已具备完整 schema 19。正式服务启动后，页面、修订列表和 RAG/Agent 许可检查通过。见 [实施与验证](docs/superpowers/plans/2026-11-08-rel-05.md)。 | 变更原生 Markdown 接口、迁移版本或拆分门卫时，重跑同库双分件和升级回滚验证。 |
| REL-06 制度废止／隔离验收通过（2026-11-08） | 同库审批锁定版本，按时归档旧制度，保留原件、废止依据和历史审计。 | 真实 Core/Host 验证定时执行、常规 RAG/Agent 不消费旧正文、归档 MCP 受控可读、原生草稿变更转复核。回归验证临时拦读不改变补充件状态，以及审计失败回滚。见 [实施与验证](docs/superpowers/plans/2026-11-08-rel-06.md)。 | 正式上线时停写备份并升级到 schema 20，复核登录态审批与环境时钟。 |
| REL-07 条款例外与冲突／隔离验收通过（2026-11-08） | 同库锁定两端原生条款，审核例外、人工裁决冲突，保留历史依据。 | 真实 Core/Host 验证错配分块、正文编辑后的 409、关系图和裁决记录；浏览器夹具实测条款选择、两端正文和完整裁决。另验证到期废止等待、并发和审计回滚。见 [实施与验证](docs/superpowers/plans/2026-11-08-rel-07.md)。 | 正式环境升级 schema 21 并刷新前端后，复验管理者和只读账号权限。Agent 关联消费由 REL-09 处理。 |
| REL-08 解析转换件溯源／源映射（真实 MinerU E2E 与权限回归通过，2026-11-15） | 用正式解析回执、原件字节和版本证据建立 `rendition_of`，原件失效时阻断读取。 | 已实现 `RenditionBinding`、绑定/读取、原件 SHA-256 与版本钉扎校验，以及文档 root 的转换件图投影；2026-11-14 隔离真实 MinerU4.0.1 E2E 通过 `[REL-08-BIND]`、`[REL-08-RESTART]`、`[REL-08-DRIFT]`，含 scope/credential/role 拒绝，证据见[`docs/evidence/rel-08-rendition-e2e-2026-11-14.log`](docs/evidence/rel-08-rendition-e2e-2026-11-14.log)；2026-11-15 使用当前源码构建的核心复跑真实 MinerU E2E 退出 0，见[`docs/evidence/rel-08-e2e-current-2026-11-15.log`](docs/evidence/rel-08-e2e-current-2026-11-15.log)，收尾记录见[`docs/evidence/rel-08-closeout-2026-11-15.md`](docs/evidence/rel-08-closeout-2026-11-15.md)；跨库读取/管理权限、并发绑定与丢响应重放已覆盖。 | 验证同 ID 换件、跨库拒绝、并发绑定、丢响应恢复、只读下载与原生权限后再发布。2026-11-15 已补 `extensions/lineage` 丢响应重放/并发绑定回归和 `extensions/management` 的 rendition_bind 只读/未配置/跨库权限测试；正式生产部署/发布仍需按发布流程执行。 |

其余关系和原生独立入口按总清单的前置条件重审。

## 文档附件阶段一（2026-11-03）

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| ATTACH-01／已实现并验证 | Registry、PDF/三类Office内嵌文件、正文DOCX附录；`extensions/parser/attachment/` | 用户指定提取设计，并追加批准正文附录拆分 | 真实嵌入PDF字节往返、三类ZIP目录、白名单/严格20MiB、普通引用不拆；用户样本6附录/4表格。更换文件格式、标题识别规则或pdfcpu版本时重审。 |
| ATTACH-02／已实现并验证 | 官方multipart上传与强制父标记；`extensions/weknora/attachment{,_test}.go`和Importer | 用户要求独立入库、可见于原生列表 | 同父同hash回执复用、不同父/跨scope/503拒绝、8并发只创建一次；不直接重放未知POST。新增并行Host或原生去重机制变化时重审。 |
| ATTACH-03／已接线并隔离验收 | PDF预检前提取、Host认证端点、Office原生薄包装及定向测试 | 用户明确批准Office薄接线 | 真实候选Core/worker Host/隔离SQLite：用户DOCX上传后1主+6子列表可见、4表格下载核对、全部原生分块/索引完成，重复请求同ID。DocReader及模型为本地夹具；生产Office引擎/真实库部署未验收。启用说明及日志见`docs/evidence/attachments-2026-11-03.md`。 |
| ATTACH-LATER／阶段外 | 复杂意图路由、OLE容器及跨父附件复用；父状态读取联动已转ATTACH-05 | 用户阶段一不写ext_lineage_edge；阶段三另批准父状态门禁，当前无专用原生去重键 | 用户另行授权持久血缘/递归或遇到跨父相同字节409时再审视。 |

## 本机启动闭环（2026-10-31）

| 任务 / 状态 | 期望结果 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| M2-OPS／本地闭环已验证 | 独立扩展库默认路径、严格手工DDL认领、可诊断初始化错误；一键Host本地Ready→Core、官方机器凭证初始化、Ctrl+C清理；完整启动指引。 | 用户本轮启动崩溃修复、一键脚本、真实M2上传E2E和运维文档请求。文件：`extensions/store/manual_schema*`、`host/{config,runtime,database_error}.go`、`bridge/server.go`、`extensions/scripts/{launcher_config,startup_e2e}.py`、`start-all.sh`、`data/.gitignore`、`docs/operations/AgentRAG-启动与运维指南.md`。 | 真实WSL原生TXT上传、2个chunk、Observer active、正常RAG、有效期输入后生产扫描stale、实际LLM上下文和引用无过期文档；Ctrl+C端口释放、源DB校验不变。完整日志`docs/evidence/m2-startup-e2e-2026-10-31.log`。更换启动配置/迁移/权限/网络拓扑时重审；本轮未重跑真实MinerU与云端模型。 |
| M2-UI提前／已交付（2026-11-01，生命周期范围） | 原生 `/platform/lifecycle`：库切换、状态分布与分页、日期、事件时间线、待复核、库级规则；沿用登录及KB权限。 | 明确授权原生导航/薄管理接口；真实Core/Host/SQLite上传、过期排除、8并发单赢家、401/403/404及浏览器只读验收，见 `docs/evidence/m2-lifecycle-ui-validation-2026-11-01.md`。 | 新增归档审批、谱系/修订UI或权限变化时；不随此项宣称其他M2/M6完成。 |

本文件只管理任务生命周期。强制规则见 `AGENTS.md`；稳定事实与基线源码映射见 `PROJECT_CONTEXT.md`。2026-10-29 用户已授权按方案开展项目；遇到扩大核心补丁或改变实现边界的冲突，先报告和决策，不擅自硬改原生代码。

架构依据统一指向 `docs/design/AgentRAG 技术方案 v1.0 — Frozen Architecture.md`。已有明确的冻结里程碑，因此以下不是空占位 backlog，也不重新估算架构文档中的周期。

## 生产环境整改项目（2026-11-16 起）

用户设立完整整改项目为长期目标：逐项推进仓库剩余未完成接线与任务，围绕重新设立的文档工作台重新评估后续开发路线，验证一律使用当前真实生产环境（Core 18880 + Host 8090 + 生产 KB `164bfd73-d231-4d5c-994e-057ac0cdf48a`），不建隔离或虚拟环境。范围排除血缘图（M6）与运维工程遗留（ONEKEY-02、TEST-MODEL-PORT、TEST-NATIVE-RACE）。

路线重排与优先级见[`docs/design/文档工作台重新评估与路线-2026-11-16.md`](docs/design/文档工作台重新评估与路线-2026-11-16.md)：顺序按「先接线、后界面；先可观测、后可评分」，凡「能力未接线」的项必须先接线才有工作台界面。

| ID／状态 | 期望结果 | 依据与验证 | 何时重新审视 |
|---|---|---|---|
| REM-BASE／生产验证基线已建立（2026-11-16） | 真实生产栈在线并可验证：Core 18880、Host 8090、docreader 50051、MinerU 8000、模型 supervisor 8092、embedding 8081、rerank 8082；Core JWT 可由原生登录取得；四个业务接口（feedback/guidance/revision/relation list）均 200；扩展库 schema 32（2026-11-16 当时）。 | 本机按 `start.cmd` 契约分步拉起：Docker Desktop → docreader healthy、MinerU health 200、supervisor healthz 200 并按 spec 启动 embedding/rerank、WSL 侧用当轮构建的 Core（`tmp/WeKnora-lite-remediation`，含当前 `internal/`）与 Host 启动，`launcher-run-MGvtMB`；Core JWT 登录后 `/api/v1/models`、`/api/v1/agents`、`/api/v1/sessions` 均 200。生产库 76 篇文档中 75 篇 active 且解析完成。 | 模型账户或生产配置变更时；重建生产栈后复验。 |
| REM-WORKBENCH／文档工作台顶层入口已补齐（2026-11-16） | 工作台作为统一治理入口，5 个工作区视图均可从顶层 tab 到达，URL 契约不变。 | 现状核对：侧边栏仅一个「文档工作台」入口；顶层 tab 原先只有「全部文档/待复核/库级规则/反馈审核」，`families`、`associations`、`revisions`、`lineage` 无入口，只能改 URL 到达。本轮新增 `workspaceTabs` 并让 5 个视图全部成为顶层 tab，只改 `frontend/src/views/lifecycle/LifecycleView.vue`，不动组件接口、路由与后端契约。生产部署：`npm run build` 退出 0，`web/` 增量同步（旧目录备份 `tmp/web-backup-20261116-162911`，315 文件 / 38.9MB）；生产 Core 提供的 `LifecycleView-BpzQVcdt.js` 中 5 个标签与 `tab-workspace-` 标记均在，`showFeedback` 残留 0。`npm run type-check` 退出 0，lifecycle 组件测试 5/5 通过（含 2 个新增导航契约测试）。 | 工作台视图集合变化时；组件接口或路由契约变更时。 |
| REM-AGENTIC／评估工具与问题集就绪，执行待云端账户恢复 | 每库 15–20 道多跳问题的 Agentic 评估可执行：工具 `extensions/cmd/agentic-eval`、15 题清单、轮次与工具序列口径正确。 | 工具为纯评估客户端，读服务端 SSE 中 `tool_call` 帧自报的 `iteration` 计轮次，区分轮次与工具调用数。生产执行两轮：DeepSeek 轮 15 题全部发起、14 题产出答案，工具调用 376 次（read_document 162、search_knowledge 90、list_documents 50、discover_mcp_tools 42、call_mcp_tool 16、mcp_agentrag_query_related_docs 16），13 题实际触达 MCP 路径；本地 Qwen3.5-9B 轮验证链路可用。证据见[`docs/evidence/m4-agentic-eval-2026-11-16.md`](docs/evidence/m4-agentic-eval-2026-11-16.md)。 | 云端生成模型账户恢复可用后重跑并补人工评分；不得在人工评分前声称 Agentic 评估完成。 |
| REM-MCP-REG／原生 MCP 按需发现注册已完成（2026-11-16 生产环境） | 用原生 MCP 按需发现注册本机 Extension MCP Server，Streamable HTTP `/mcp`，不改 ToolRegistry。 | 非交互签发 `MCP_ADMIN_KEY`（`launcher_config.py mcp-key` 接受 `AGENTRAG_LOGIN_EMAIL`/`AGENTRAG_LOGIN_PASSWORD`），`register_related_mcp.py` 幂等注册「AgentRAG」服务 `c518d652-0fe6-43d2-8e1c-2225abc170a6`；工具目录 `synced: true`、`tool_count: 2`（`query_related_docs`、`search_archived_documents`）；原生 Agent 按需发现消费已由同轮生产 Agentic 评估观测（13/15 题触达完整发现→调用链）。证据见[`docs/evidence/m0-mcp-registration-2026-11-16.md`](docs/evidence/m0-mcp-registration-2026-11-16.md)。 | 定向复跑「发现并调用本次新注册服务」需云端账户恢复；`query_related_docs` 答案正确性归入 Agentic 人工评分。 |
| REM-ROUNDLIMIT／已完成（2026-11-16，上限改为 4） | 冻结架构要求 Agent 轮次上限 3–4；生产 `builtin-smart-reasoning` 原为 50。 | 用户决定取 **4**。内置 Agent 两处来源且数据库行优先：`config/builtin_agents.yaml` 的 `max_iterations` 已改为 4，同时经原生 Agent 更新接口把 `custom_agents` 行改为 4（其余配置原样回传），接口读回 4。证据见[`docs/evidence/rem-roundlimit-message-centre-2026-11-16.md`](docs/evidence/rem-roundlimit-message-centre-2026-11-16.md)。 | Agent 编排或默认值策略变化时。 |
| REM-T4-PRODUCER／写入侧 producer 接线已完成，完整闭环待真实输入证据（路线第 1 项） | 真实写→归档→跨轮读闭环；覆盖不缩源；ACK 未知不重放；重启撤销。 | 写入侧接线已完成：`internal/agent/tools/sandbox_producer.go` 新增预留/提交桥接，`sandbox_write.go` 与 `sandbox_edit.go` 在文件锁内写入前预留 producer、写入后回读实际字节且摘要一致才提交；无 provenance handle 时不阻断写入、文件保持未归属；producer ACK 丢失只记日志不重放写入。生产验证：`runs/begin` 成功、`kind=write` 的 step 首次在生产库出现（model 77/tool 80/write 1），守卫 405/401/400 均按预期。`reserve` 因 run 无已登记的真实输入来源被拒（设计意图，未绕过）。证据见[`docs/evidence/t4-04-producer-wiring-2026-11-16.md`](docs/evidence/t4-04-producer-wiring-2026-11-16.md)。`gofmt`、`build`、`vet`、整包测试通过。 | 完整 reserve→写→commit 需真实检索链提供输入证据，且依赖云端账户恢复；跨轮读与撤销属 P9 与 P7。 |
| REM-M2-NOTIFY／已改为原生铃铛（2026-11-17） | M2 外部通知通道与生产配置入口接线。 | 用户决定采用**站内信／本地待办**（消息中心提醒），不接邮件或外部系统。实现：扩展库 schema 33 增加 `acknowledged_at` 与未读索引；`review.Acknowledge` 幂等标记已读；管理接口 `business_notification_ack`（复用原生 `business_` 转发，未改原生路由）；工作台新增「消息中心」页签，跨知识库合并既有 `/lifecycle/reviews`，显示未读圆点与「标记已读」。生产验证：schema 33 生效、真实告警 `unread: true`→确认→`unread: false` 且写入阅读时间、重复确认幂等、临时数据已还原；前端产物含全部文案。证据见[`docs/evidence/rem-roundlimit-message-centre-2026-11-16.md`](docs/evidence/rem-roundlimit-message-centre-2026-11-16.md)。 | 只读账号可查看但不能标记已读（写权限限制）；需要邮件或外部待办时另立需求。 |
| REM-RETRIEVAL-BASELINE／库级检索基线已实测达标，调参与量化受约束待决策（路线第 4 项） | 每库 Recall@5/10/20 与 MRR 实测；RRF 参数实验；重排降级与查询扩展门控。 | 新增 `extensions/cmd/retrieval-eval`，只读调用生产原生 hybrid-search，按 knowledge_id 做文档级指标。生产实测两组各 35 题零失败：标题组 Recall@5/10/20 均 0.9714、MRR 0.8795；描述组三档均 1.0000、MRR 0.8976。冻结判据 Recall@5 ≥ 0.85、MRR ≥ 0.80 均达标。RRF 网格搜索、重排降级、查询扩展门控与 int8 量化未做：生产 RRF 参数来自租户 RetrievalConfig 且无原生只读 API，改动会影响生产检索行为；冻结要求 CI 无原生 RRF 修改、量化只经 flag 且 Recall@10 退化 ≤ 2%。证据见[`docs/evidence/m1-retrieval-baseline-2026-11-16.md`](docs/evidence/m1-retrieval-baseline-2026-11-16.md)。未改原生 RRF、生产配置或生产数据。 | RRF/降级/门控/量化需用户决定是新增原生只读配置 API，还是授权在生产检索配置上做受控实验。 |

## Windows Lite 正式包原位升级与三组验收（2026-12-09）

**WLU-2026-12-09／已完成。** 安装版由 `145a93da` 原位升级到 `63750b08902d44a789fb7eaff498bbd476587084` 的正式包（实际为基线 `63750b089` + 当时未提交的窄窗修复；包 SHA-256 `FE830E0FD50E8B049AD7D4CECF47D204C02B5A1B91FE8110E8D6555534E762E0`），升级前安装与 profile 全量备份在 `tmp/prewupgrade-20261209-225922`。升级后从快捷方式启动，四个组件版本一致、Core 动态端口正常、Host `/bridge/healthz` 返回 ok、原两知识库（43/13 文档）与设置保留。三组验收：清理宽窗定位不选中不执行通过；清理窄窗发现并最小修复 grid 覆盖缺陷，720/600/560 无横向溢出；阅读中心重复对照、旧/当前正文、Mermaid Enter/Escape 焦点归还通过；模型进程管理长名/路径布局与探测/日志隔离通过。阅读中心含同族旧版（A 栏“已替代”，版本节点 `e7cfa658…`）对当前版（B 栏“生效中”）两栏两份正文通过，两栏 `/preview` 均 200；显式 version-pinned correction 归档正文无样本，按原件不可读 fail-closed 记录；原生 WebView2 内部 DOM 自动化不可用，三组 UI 为同源正式产物+专用 profile 夹具（Chrome）。证据见[docs/evidence/windows-lite-update-acceptance-2026-12-09.md](docs/evidence/windows-lite-update-acceptance-2026-12-09.md)。

## Windows 工作台治理设置与关联补丁验收（2026-12-10）

**WBG-2026-12-10／已完成（仅留工作区，未提交、未推送、未部署）。** 在 sync/v0.9.1、HEAD 366832c468ba3321b7d761c88089c2789c8032c2 上按顺序应用 Windows 下载目录四份工作台补丁：governance-settings、01-feedback-hub、02-contextual-links、03-governance-header，四份均为「已应用」，无阻塞。补丁 1 与 3 因 locale/BusinessView 工作树 CRLF 触发精确检查失败，已按补丁内容用最小手工改动保留 CRLF/LF 并恢复被 --ignore-whitespace 改写的 locale；未使用 --reject 或整文件替换。最终规范化差异 15 files +471/-74，git diff --check 退出 0。验证：定向 15 文件 169 项全通过；六语审计 16 项通过；前端全量在修正 PATH 后 2801 项（2799 通过、2 跳过、0 失败）；type-check 退出 0；Lite Web 构建退出 0。候选 Chrome（正式前端产物 + 专用夹具 profile）重点：治理设置位于页头右侧且旧 tab=rules/cleanup 链接分别进入库级规则与遗留记录清理；反馈与修订只有一个一级入口，三个子页与旧记录 ID 链接打开正确内容；关联与业务族可双向定位同库原记录（relationEndpoint=98ee2014…、record=89659e1e…，保留固定版本，不跳新版）；固定旧版保持固定版本、原件不可读 fail-closed；清理待办宽窗只定位不勾选不执行，720/600/560 窄窗失败原因可见且无横向溢出。安装版未更新；界面为 Chrome 候选而非原生 WebView2，清理窄窗使用受控 mock，业务族样本仅写专用夹具 profile。证据见[docs/evidence/windows-workbench-governance-patches-2026-12-10.md](docs/evidence/windows-workbench-governance-patches-2026-12-10.md)。

## Windows Lite 2026-12-10 补丁批次原位升级与验收（2026-12-10）

**WLU-2026-12-10／已完成。** 在 sync/v0.9.1 上从 756a7eb9dda3e2c0b03da0baf5a01d46eb4d7864 接续，13 份待应用补丁全部落地：reader-compare-exit、reader-history-load-more、reader-relation-sidebar、reader-sidebar-ab、reader-session-resume、sidebar-wordmark、login-browser-brand、product-copy、windows-lite-app-icon、workbench-relation-draft-guard、model-supervisor-action-isolation、workbench-single-reparse-v2、windows-patch-acceptance；上游 #6804、#6782 已在基线 756a7eb 中，未重打。另纳入 frontend/src/stores/documentReader.test.ts 的 session-resume 测试装载适配，gold-set 实测准备单独提交。无部分应用；i/lf 文件按 LF、i/crlf 文件保持 CRLF，提交前 `git -c core.whitespace=cr-at-eol diff --cached --check` 退出 0。提交 6dbc63545（48 files，+2024/-269）、16d58f818（7 files，+564/-1）、a02a343cb（1 file，+5/-1）。
验证：前端定向 89/89、i18n 审计 16/16、type-check、build 通过；extensions `gofmt -l` 无输出、`go build -mod=readonly ./...`、模块边界 335 imports、unittest 102 项 OK（4 skipped）通过；docreader Markdown 图片 7/7；前端全量 2844 项中 2838 通过、3 个既有 POSIX shell 环境失败、3 跳过，未新增失败。候选安装包 LanRAG-Lite-windows-amd64-setup.exe，218,492,929 bytes，SHA-256 B36488E4B8A7F247662B96B64BC4E55A3F7CD64B7487E58C789B23F0035B815C；四个 exe、resources/web/index.html、config.js、REVISION 的 SHA-256 见证据文档。升级前正常退出四进程并全量备份 install/profile 与旧安装包且逐文件校验；安装器静默升级 exit 0，未卸载、未清理用户数据。安装后 REVISION=a02a343cb2de2ed935bc8393a084b4593d44caf5，文件哈希与候选 manifest 一致；Core /health=200、Host /bridge/healthz=200、/readyz=200；profile quick_check=ok、12 库、knowledges total_rows=70（deleted_rows=14、active_rows=56）、验收库 468bdeb9 total=43 不变。
A 级原生 WebView2：侧栏字标 1000x720 窄窗无裁切；阅读中心历史首屏 20 条加载后 25 条且按钮消失、对照打开后退出仍保留 A/B 两标签、annex-01.docx 第 1/2 页翻到第 2/2 页关闭重开仍为第 2/2 页；关联记录绑定 source_version_id=3df82adff232afdb90d884c1f54c7a36 而 98ee 当前版本为 21c000aa244b49b4d3507cfef618ecd2，未静默当作当前版本；治理设置 panel-governance 三页签可用、UIA 全树“关系图”命中 0；业务族→关联与关联→业务族双向草稿保护均出现“有未保存的更改”且未离开原页；单篇重解析仅 1 次 POST /api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse（200，request_body={}），响应仍为原 id/原库，无上传、切库或批量请求；模型卡可见状态独立启停（chat 运行中、asr 已停止；停止后四卡均停止）。登录页中英文品牌、favicon 与深色主题为 B 级同源 Chrome；模型卡在途交叉启停精确语义与重解析超时/响应不明负例为 C 级组件测试，原生受控夹具未验。观察：重解析成功后点“重新载入”详情曾瞬态显示“文档不存在或已不在当前知识库中”，同 id 仍存在且 parse_status 为 processing；已复现并定位为 UI 将治理记录 404 映射为文档不存在，修复见 WLR-2026-12-10。回滚：tmp/a02a343cb-upgrade/preupgrade/install 与 /profile（manifest.json 校验），回滚包 tmp/dec10-closeout/release/LanRAG-Lite-windows-amd64-setup.exe（C203828D4C4192910AEED7F89C58D12847E084994CECAB17A96DBB44ABF07F9B，756a7eb）及更早 tmp/dec10-closeout/preupgrade/prior-setup.exe（FE830E0F...）。证据见[docs/evidence/windows-lite-update-acceptance-2026-12-10.md](docs/evidence/windows-lite-update-acceptance-2026-12-10.md)。

## Windows Lite 重解析刷新误提示修复（2026-12-10）

**WLR-2026-12-10／已完成（源码与测试；未重新构建安装包）。** 复现“重解析成功后立即刷新显示文档不存在”的误提示：原生文档 `6cbe9c9e-cdbd-4b61-9763-1df835081f93` 始终存在、同一 knowledge_base_id、`deleted_at` 为 null；POST `/api/v1/knowledge/6cbe9c9e-cdbd-4b61-9763-1df835081f93/reparse` 返回 200 后 7 ms，原生读取已是 `processing`，但 `extensions/management/lifecycle.go:68-75` 因治理记录缺失返回 `errNotFound`，`extensions/management/server.go:221-223` 映射为 404 `document_not_found`。读取链路没有空窗，是前端把“治理记录缺失”的 404 误映射成“文档不存在”。

修复：`frontend/src/views/lifecycle/LifecycleView.vue:1390-1398` 新增 `nativeParseStatus(scope,id)`；`LifecycleView.vue:1449-1457` 对 404 先读取原生 `parse_status`，`failed` 仍进入原生解析失败，`processing`/`pending` 显示新增 key `workbench.errors.nativeParseProcessing`，其余错误保持原映射。六个 locale 均补齐该 key；`frontend/src/views/lifecycle/component.test.ts` 新增 processing/pending 用例。修复前该用例 65/66 失败（actual=“文档不存在或已不在当前知识库中。”），修复后 66/66 通过；前端全量 npm test 在 Git for Windows usr/bin 前置 PATH 后 2845 项、2842 通过、0 失败、3 跳过；原 3 个 POSIX shell 用例定向 12/12；type-check、check-i18n 16/16、build 均通过。

证据脱敏：33 个证据文件中，5 个 UIA TXT 的测试账号标签已替换，21 张原生截图裁掉左侧桌面区域，深色侧栏截图裁掉底部账号区，证据文档本机路径改为 `%LOCALAPPDATA%`；未发现密码、JWT、API key 或真实文档正文。本批只提交源码与前端构建产物，未重新生成/覆盖安装包，安装版仍为 `a02a343cb` 候选包，不含该 UI 修复；修复后原生 WebView2 视觉复验待下一次构建/升级补验。证据见[docs/evidence/windows-lite-reparse-refresh-2026-12-10.md](docs/evidence/windows-lite-reparse-refresh-2026-12-10.md)及[windows-lite-reparse-refresh-race-2026-12-10.json](docs/evidence/windows-lite-reparse-refresh-race-2026-12-10.json)。

## Windows Lite 六项界面更新原位升级（2026-12-10）

- **源码与本机部署已完成。** `sync/v0.9.1` 本地提交 `b731e0dc762af692ad7032302712fb941494155b` 含六项界面改动、测试和跟踪的 ICO／`.syso` 共 11 个文件。正式安装包 SHA-256 为 `523D2996BD63170F0EF21522BCB748FDD585EAD0F0BDFA36CD8DF69F9A110625`。从 `a02a343cb` 原位升级退出 `0`。回滚点位于 `tmp/ui-six-preupgrade-20261210`，含经过逐文件校验的程序目录、profile 和旧安装包。
- **本机实测。** 经启动器启动四个组件。Core `/health` 与 Host `/readyz` 返回 `200`，Bridge 返回 `ok`，Core 实际提供的首页与安装文件一致。安装器执行期间 profile 保持逐文件一致，启动后数据库 `quick_check=ok`，12 个知识库、70 条文档记录和持久设置摘要与升级前一致。
- **候选和资源证据。** 复用上一轮 166 项定向测试、2,846 项全量通过及 3 项跳过、类型检查和候选 Edge 结果。正式安装包及已安装的启动器、桌面 EXE、卸载器的九档图标均与 ICO 逐帧匹配。桌面、开始菜单快捷方式和应用列表图标来源已通过只读方式核对。
- **待原生点验。** 新版 Windows Computer Use 在开始采集时由用户按 Esc 停止。阅读中心的标题和提示、侧栏和工作台、模型表单及原生选文件、Windows 外壳四处实际显示均未完成点验。 [安装、验证与回滚证据](docs/evidence/windows-lite-six-ui-upgrade-2026-12-10.md)

## 当前里程碑

**M0／已完成（2026-10-30，按用户确认的验收范围）。** 默认Pass-Through校验协议/格式及显式非空文档范围，原样保留原生授权候选；Host不可达时原生HTTP门卫fail-closed，Host运行时真实RAG完成。真实WSL E2E退出0：offline=True、online=True、M0=PASS；通网SSE含answer/references/complete且答案生成1次。完整日志：`docs/evidence/m0-e2e-2026-10-30-pass-through.log`。上一轮503失败日志原样保留。

用户明确接受既有Linux race断言失败，作为已知待办保留，不阻塞单机场景的本次M0验收。**这是用户批准的阶段验收，不声称Frozen原版所有治理/Hook/MCP/负载门禁均已实现。** 下表原M0编号中尚未交付或验证的项目保留真实状态，转后续增强；不得把它们伪记为已完成。

**历史记录：M2（2026-11-02 起，进行中，尚未整体验收）。** 生命周期、Observer、24h扫描、RAG策略、本地复核、登录管理界面与T3补充依赖已交付。用户已批准T4整批薄接线；来源底座、组件视图、有限原生文本输入/模型步骤与终态已接入，真实Core/Host已验证运行封存、停用/离线拦截及无开放运行遗留。实际写入producer与已封存文件正向链路继续实施，T5另列。M2尚未整体验收；M1真实语料标定等缺口保留。

## M4/M5 业务冲刺（2026-11-02）

| 任务／状态 | 期望结果 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| BIZ-01／后台主链已接线 | 原生JWT管理→同库关联；反馈→指导→提案→真实manual ingest/index→supersedes和旧文档停用。路径`extensions/business/*`、`management/business.go`、`host/runtime.go`、schema11；原生仅handler/management DTO/router薄转发。 | 用户本轮业务优先授权；`docs/operations/M4-M5-业务验收.md`及`docs/evidence/m4-m5-business-2026-11-02.md`。 | 并发8单赢家、审计失败回滚、远端丢ACK不重复创建、失效/撤销复查、PDF模式拒绝与真实Core/Host联合验证。对业务状态、权限或发布协议改动时重审；不代表完整M4/M5完成。 |
| BIZ-UI／已交付（2026-11-03） | 原生导航的文档关联、反馈与指导、修订发布三页；持久候选列表/确认/撤销，反馈与种子录入、审批/冷静期/二次确认，提案创建/审批/发布恢复；KB切换、只读与20项分页。路径`frontend/src/{api/business.ts,views/business/*,router/index.ts,stores/menu.ts,components/menu.vue,i18n/locales/*.ts}`；后台仅补relation_list，原生仅已有handler的一个只读动作。 | 用户继续快速推进及已授权业务UI；`docs/evidence/m4-m5-business-ui-2026-11-03.md`。 | 全量前端测试/type-check/build、扩展测试/受影响race、定向原生/候选构建、真实Core/Host API联合验证与浏览器组件交互。操作结果未知不丢原请求，旧scope响应不覆盖新详情；权限/路由/状态变更时重审。浏览器使用合成业务数据，未替换生产服务，不代替完整M4/M5验收。 |
| M4-MCP／生产真实模型 discover→call 与停用已验证（2026-11-16） | 经原生按需发现调用可信Host的query_related_docs，返回active补充通知、同库/跨库确认关联及附件，保留scope/active/版本门禁；不放开不透明外部MCP。实现位于`extensions/mcp/server.go`及既有原生MCP薄点。 | 冻结9.4；现有M2/T4未知MCP摘要/schema/结果拒绝仍可能阻挡真实路径。扩展侧管理查询成功不能算Agent已可用。验证证据见[`docs/evidence/m4-mcp-live-2026-11-14.md`](docs/evidence/m4-mcp-live-2026-11-14.md)：原生 Agent discovery→tool call→结构化下载在隔离Core/Host E2E通过；真实模型自主调用、停用与Host离线尚未验证；2026-11-15 已补 MCP 原生上游不可达时 fail-closed 组件测试；2026-11-16 生产环境使用真实 DeepSeek 模型验证 `discover_mcp_tools`→`call_mcp_tool`→`mcp_agentrag_query_related_docs`，并将 MCP 服务临时停用后确认无 MCP 工具调用，随后恢复启用，见[`docs/evidence/m4-mcp-production-2026-11-16.md`](docs/evidence/m4-mcp-production-2026-11-16.md)；Host 停机时生产 `knowledge-chat` 返回 SSE error、无 answer，Host 已恢复。 | 可信描述/参数/结果来源方案确认并做真实模型自主调用、停用/Host离线测试时；不重构ToolRegistry。 |
| M4-CAL／生产元数据校准已通过，独立人工复核与Agentic待补，GraphRAG初步门禁保持关闭 | 20–50组每库关联对标定权重，真实precision≥0.70/recall≥0.60；Agentic问题集与GraphRAG预算门禁。 | 冻结9/14；本批用生产KB的33组文档元数据/标题/描述/分块哈希构造清单，train 15、holdout 18，策略0.60/0.25/0.15/0.60；train precision/recall 1.0/1.0，holdout 1.0/0.625，accepted=true。标签由生产家族/血缘和业务语义构造，仍非独立双人人工标注；证据见[`docs/evidence/m4-calibration-production-2026-11-16.md`](docs/evidence/m4-calibration-production-2026-11-16.md)；GraphRAG 初步门禁见[`docs/evidence/m4-graphrag-budget-gate-2026-11-16.md`](docs/evidence/m4-graphrag-budget-gate-2026-11-16.md)，当前保持关闭且无索引预算。 | 独立业务人工标注到位时复核；Agentic 15–20多跳评估未执行（阻塞是云端账户与网络，不是凭据：Core JWT 可由原生登录取得且 `/api/v1/models`、`/api/v1/agents`、`/api/v1/sessions` 均 200；此前记录的 403 源于 API Key 作用域。真实阻塞为 `deepseek-flash` 返回 402 Insufficient Balance 及 `api.deepseek.com` DNS 超时。评估工具与 15 题问题集已就绪，证据见[`docs/evidence/m4-agentic-eval-2026-11-16.md`](docs/evidence/m4-agentic-eval-2026-11-16.md)，账户恢复后重跑并补人工评分），GraphRAG 开启仍按冻结门禁审批。 |
| M5-QA／快速问答入口、Agent 文本重排反馈及单库指导注入已接线（2026-11-05） | `feedback_capture` 将本人已封存答复的实际检索分块绑定到反馈。`before_generate` 从认证run选择同库 active 指导，临时追加到 RAG/Agent 请求，有model step时登记指导指纹。重试、会话预算和指纹持久化到 schema13。 | 冻结10.2/10.4/12及已批准的原生薄点。聊天反馈入口覆盖快速问答；指导每次≤3、同ID每会话≤2，总800采用UTF-8字节加消息开销保守扣减。指导不赋予unattributed运行封存资格。 | `AGENTRAG_QA_FEEDBACK_E2E=1 AGENTRAG_GUIDANCE_E2E=1` 核对实际模型输入、Agent/RAG封存、默认快速问答保留unattributed、跨库与隔离拒绝。并发、重启、回执与事务故障、503/超时省略指导回归。精确tokenizer、语义选取及跨库指导尚未接入，后者需用户确认。证据见 `docs/evidence/m5-qa-2026-11-05.md`（真实 Core/Host E2E 退出0，`M5-QA-FEEDBACK`/`M5-QA-RERANK`/`M5-GUIDANCE` 均 PASS）。 |
| M5-PROJECTION／已接线并隔离验收（2026-11-05） | `extensions/taggov/family.go` 由既有单写者消费 `family_tag`，按已发布的修订事实向新旧文档投影同一个库内 `gov:family:` 标签；`extensions/cmd/outbox-retry/` 可按租户、库与任务 ID 重排死信。 | 冻结方案的因果 Outbox 与治理标签命名空间；复用原生标签 API，C-10 `tags:null` 安全拒绝继续有效。 | 隔离真实 Core/Host 发布后两条意向均完成，新旧文档共享一个原生 tag ID，原有业务标签保留；定向回归覆盖创建丢 ACK、未知标签不覆盖和死信重试范围。原生标签契约、版本族语义或部署变更时重审；当前未部署到真实知识库。 |
| M5-BINARY／后端、工作台与生产环境链路已验证，故障覆盖已补（2026-11-16） | `revision_create_binary` 建立 binary_source 建议，`revision_bind_binary` 绑定用户已上传的同库 native 文档并记录观察版本，`revision_approve` 后 `Publish` 直接校验目标当前版本并原子 finalize；不自动把 PDF/DOCX 换成 Markdown，也不覆盖源原件。工作台新增正式修订文件上传、解析等待和自动绑定入口。文件：`extensions/business/revision.go`、`service.go`、`revision_binary_test.go`、`frontend/src/views/business/BinaryRevisionPanel.vue`、`BinaryRevisionPanel.test.ts`。 | 冻结12.8；本轮复用现有原生上传结果，不新增原生上传接口或 schema 迁移。 | `go test -mod=readonly ./business -count=1`、`npm run type-check`、`npm run build` 通过；测试覆盖 binary 建议→批准→绑定→发布、源文档 superseded、目标发布头及版本漂移拒绝。真实 Core/Host 联合 E2E 已跑通 `[M5-BINARY] PASS`，但同轮 governance 脚本后续 RAG-active 正控失败，未把全量脚本标为通过；本轮补齐未知观察 `binary_source_version_unknown`、版本漂移、finalize审计回滚与源原件保留测试。2026-11-16 生产环境使用临时测试文档完成原生上传→`revision_create_binary`→批准→`revision_bind_binary`→`revision_publish`，源文档 `superseded`、目标文档已发布，测试文档已删除；证据见[`docs/evidence/m5-binary-production-2026-11-16.md`](docs/evidence/m5-binary-production-2026-11-16.md)。生产环境故障注入未做：远端 ACK 丢失、SQLite 进程崩溃与并发负载仅由真实 SQLite 事务/审计触发器测试覆盖，主链 happy path 通过不等于故障矩阵已验证。 |
| M5-ACCEPT／真实时钟激活与质量回归已完成（2026-11-17） | 自动激活扫描、快速通道10–20%抽检/主题恢复、完整SQL/进程崩溃/负载矩阵与每库生成质量回归。 | 冻结B/C/D及12/14；代码已接入Host ticker，schema 032保存抽样/恢复记录；测试覆盖审计失败回滚、24条反馈/6并发sweep幂等、SQLite关闭重开恢复、high不自动激活和负反馈熔断。证据见[`docs/evidence/m5-acceptance-2026-11-16.md`](docs/evidence/m5-acceptance-2026-11-16.md)。 2026-11-16 生产合成实时探测通过：低风险 feedback 自动激活、确定性抽样命中、sample review passed、withdraw 后 guidance 同步 withdrawn；生产 schema=32。 | 2026-11-17 补证：真实时钟 20 秒向前推进后 ticker 自动激活 approved→active、withdraw→withdrawn 且 guidance 同步，合成数据已清理；每库质量回归两组各 35 题与基线逐项一致（标题 R@5 0.9714/MRR 0.8795，描述 1.0/0.8976）。证据见[`docs/evidence/m3-m5-acceptance-closeout-2026-11-17.md`](docs/evidence/m3-m5-acceptance-closeout-2026-11-17.md)。本次真实等待是 20 秒级，**非** 24/48h 跨日等待，不冒充完整冷静期验收；抽检复核 UI 已于 2026-11-17 交付（BusinessView 抽检复核区，提交 feedback_sample_review）。schema 032 其他环境仍须维护窗口迁移。 |

## T4 实施与验收门禁（2026-11-02）

用户2026-11-02要求业务冲刺，当前优先推进M4/M5后台接线；T4未完成项保留，不回退已生效治理。

| 任务／状态 | 期望结果 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| T4-00／依赖许可修复已验证 | 副本读/登记展开最新T3父依赖，最终事务重查；权限依赖不混入实际模型来源。文件：`extensions/provenance/{permission,policy,manifest}.go`、`lineage/dependency_ledger_test.go`。 | 已批准T3语义及T4方案，5个错误放行先RED再修复；只读复核无Critical/Important。 | active/review、父stale/过期/编辑/离线/损坏、并发新增依赖、再派生已测；扩闭包或改依赖语义时重审。 |
| T4-01/02／底座已实现，故障矩阵已补全（2026-11-16） | 完整root绑定的组件视图、schema10运行/步骤/核验意向/producer与回执审计；未知/未完成/空源不能封存。路径：`internal/handler/extension_source_*`、`extensions/{lineage/components,provenance/*}.go`、迁移010。 | v1 golden、字段/root错配拒绝、16并发单赢家、幂等/错误绑定、核验/结束竞争、审计回滚与提交前后进程退出恢复。本轮补齐：封存与生产者逐表 SQL 故障矩阵（含 UPDATE 路径，首版只注入 INSERT 会假绿）、授权 256/空集与父副本 16 上限、路径规则、跨进程封存 CAS；生产库已存在真实原生 agent 封存记录（sealed，2 来源、3 model + 2 tool success、117 输入）。证据见[`docs/evidence/t4-01-02-failure-matrix-2026-11-16.md`](docs/evidence/t4-01-02-failure-matrix-2026-11-16.md)。 | 多主机/网络文件系统、真实生产压测与写入 producer 闭环（P1b）仍需另行验收。 |
| T4-03／原生文本主链接入，rerank 已适配，其余七项需派生输入链（2026-11-16） | QA以原授权scope/owner/native消息身份建run；completion/stream、think/act登记实际指纹及独立步骤，read_document、Agent search正文与受支持的重排文本可核验；终态收束，取消或证明失败不能封存。 | 本轮判定：重排只选择/排序、不改字节，已移除 `RerankModelID != ""` 的过度保守拒绝并补测试（配置 rerank 时仍产出相同原生绑定；开启查询改写仍拒绝）。其余七项均属派生或合成内容——查询改写与图像描述是模型输出、FAQ 与合并是复合正文、自定义元数据经格式化、历史/记忆/附件非原生——没有原生字段可逐字节作证，需要「派生输入链」这一新架构能力。生产探针因检索阶段 `search_nothing` 未取得来源，rerank 适配仅有单元测试证据。证据见[`docs/evidence/t4-03-input-composition-2026-11-16.md`](docs/evidence/t4-03-input-composition-2026-11-16.md)。 | 需用户决定：是否投入建立派生输入链，或接受这些组成长期保持 unattributed。 |
| T4-04／**Blocked by Security/Infrastructure**（2026-11-16 用户决定） | 实际写入、原run/step/path/hash、旧源继承、收集与资源别名闭环，已封存active副本可读，撤销后拒绝。 | 接线见 `b47cd88`：`internal/agent/tools/sandbox_producer.go` 写入前 reserve、写后读回 commit，摘要不符拒绝；8 个定向测试全 PASS。生产 `ext_provenance_producers` 为 0：写/编辑/命令工具属 switch-managed，开关来自 `sandbox_config_id`，而沙箱仅支持 cube/e2b/docker；实测 Core 在 WSL 内无 Docker socket，无法创建沙箱。证据见[`docs/evidence/p1b-producer-status-2026-11-16.md`](docs/evidence/p1b-producer-status-2026-11-16.md)。**因单机环境不宜暴露 Docker Socket 权限，且本地模型 Function Calling 能力不足，决定不接入沙箱。保留代码骨架与测试，门禁保持下线。** | 除非部署形态改变（独立沙箱提供商 + 具备多步工具调用的模型），否则不再验收。 |
| T4-05／拒绝代码已接入，联合捕获待验 | shell启动前拒绝；未知memory/skill/目录/网页/后台正文不进模型；未知外部MCP服务摘要/schema/pin在模型读取前省略；保留任务控制、用户附件，图片先于VLM拒绝。 | 定向RED→GREEN与原生包回归；MCP描述spy验证加载次数0。不改ToolRegistry、存储或调度算法。 | 全部LLM/VLM/重排输入捕获及通知ACK/取消真实联合E2E前不标完成。 |
| T4-06/M2／待整体验收 | 真上传→Observer→文本来源→模型→producer→文件→撤销/重启，内置模型正向冒烟、故障捕获、全检查与最终整批复核。 | 用户M2/M3目标；本批无生产替换、真实库迁移、提交/推送。 | 组件验证与真实E2E分开报告；T4全部门禁完成后再评估，T5不在本批授权。 |
| TEST-MODEL-PORT／已知测试隔离问题 | 并行端口观测不误报临时端口，不弱化断言。文件：`extensions/modelsupervisor/probe_test.go`及观测实现。 | 普通全量退出1，仅`TestObservePortsReportsOnlyListening`失败；隔离串行全量/race退出0。本批未改该模块。 | 独立处理模型管理器/网络观测时重审；保留两种运行结果，不抹去原失败。 |
| TEST-NATIVE-RACE／既有工作区失败待核实 | 消除认证、沙箱和技能测试共享fake数据的竞态。文件：`internal/application/service/tenant_{api_key,sandbox_config,skill_install,skill_served}_test.go`及对应实现。 | 2026-11-02六包完整race退出1，service中5个测试报告数据竞态，其余5包通过；普通五包全量退出0。本批未修改这些失败路径，未在干净基线独立复现，不能直接称上游已知缺陷。 | 独立处理这些测试/服务并完成基线对照时；不以来源定向race替代失败的完整race。证据见`docs/evidence/m3-t4-native-inputs-2026-11-02.md`。 |

## 待办

状态可使用“待开始／进行中／阻塞／已完成”。每个条目保留期望结果、依据、何时重新审视；开始实施时再补充负责人、验收证据和完成日期。

| ID／状态 | 期望结果 | 依据 | 何时重新审视 |
|---|---|---|---|
| M0-01／进行中 | Change Map和冲突报告已形成；用户已确认C-01至C-04的M0取舍。核心物理补丁清单在实际接入前再核实，不能按协议类别数代替调用点数。 | 架构3.3/3.8/16/17.3；Change Map的2.1决定及C-09排除字段差异。 | 首次核心接入前；上游变更后。 |
| M0-02／已完成（本次HTTP门卫+默认透传范围） | 原生500ms门卫与Host默认Pass-Through接通，断网阻断、通网完整RAG E2E均通过。保留原生检索/过滤；复杂策略、响应收窄及其他Hook转后续，不声明已实施。 | 用户2026-10-30明确采用M0默认放行并要求E2E通过后完成M0；C-09作为后续项保留。 | 开始真实治理过滤、其他Hook、Agent接入及策略变化时。 |
| M0-03／进行中（终态 Hook 首批接线完成） | 对账和生命周期事实写入已接入 worker Host。原生 `completed`、`failed` 通知在 Host 持久提交后确认收件，较新事件触发原生状态核实。解析、分块和索引中间阶段仍待接线，桌面装机联调待验。 | [入库终态 Hook 证据](docs/evidence/ingest-lifecycle-hook-2026-11-29.md)。不变量 A/E、架构 4/16、用户 C-01 决定。 | 真实桌面服务联调及后续阶段接线。 |
| M0-04／进行中，C-10接受为Baseline Limitation | 标签队列/API Store/KB映射/Outbox Handler已接入Host，多KB共用唯一Writer已测；null标签安全拒绝获用户接受，无标签首写留后续只读API，真实服务仍待验。只声明扩展内部串行，不保证原生UI并发安全。 | 架构6、用户C-02及2026-10-30 C-10决定；本批不改原生API。 | 首次真实投影、标签只读API接入及并发来源变化后。 |
| M0-05／已完成（2026-11-16 生产环境） | 使用原生 MCP 按需发现注册本机 Extension MCP Server，采用 Streamable HTTP `/mcp` 与本机认证；不改 ToolRegistry。 | 架构 3.5、16；`query_related_docs`／`discover_peers` 目标能力。 | 生产环境：非交互签发 `MCP_ADMIN_KEY`（`launcher_config.py mcp-key` 接受登录环境变量），`register_related_mcp.py` 幂等注册「AgentRAG」服务（`c518d652-0fe6-43d2-8e1c-2225abc170a6`，`http://127.0.0.1:8090/mcp`，http-streamable），工具目录刷新为 `synced: true`、`tool_count: 2`（`query_related_docs`、`search_archived_documents`）。原生 Agent 按需发现消费已由同轮生产 Agentic 评估观测：13/15 题触发 `discover_mcp_tools`→`call_mcp_tool`→`mcp_agentrag_query_related_docs`。证据见[`docs/evidence/m0-mcp-registration-2026-11-16.md`](docs/evidence/m0-mcp-registration-2026-11-16.md)。定向复跑需云端账户恢复。 | 上游注册／发现实现变化时；`query_related_docs` 答案正确性需纳入 Agentic 人工评分。 |
| M0-06／进行中 | 独立门禁、专用CI定义、SQLite/FK/事务/Outbox及Host本地联合测试已通过；真实QA全链路、真实来源对账和上游混合并发待验。并发2有上游竞态则记录后降至1重跑。 | 架构4.4/15–16；M0范围按用户四项决定限定；远端Actions尚未运行。 | 首个实现PR前；module/workflow/DB变化后。 |
| M1／进行中 | PDF预检、原生身份薄接线/Host、真实4.0.1单job与文件归档→原生分块闭环已验证；SQL产物/恢复、真实标定和完整M1验收仍待做。 | 架构7/15及用户M1-03/原生接线授权；每库指标不以合成文件替代；C-11–C-17。 | 真实语料、容量/恢复、规则及后端版本变化时。 |
| M1.5／基线已实测达标；调参与量化按用户决定暂缓（2026-11-16） | 完成库级检索基线、RRF 参数实验、重排降级与查询扩展门控；量化只通过 feature flag 验证，保留原生 RRF 实现。 | 生产检索基线两组各 35 题已达标，见[`docs/evidence/m1-retrieval-baseline-2026-11-16.md`](docs/evidence/m1-retrieval-baseline-2026-11-16.md)。用户 2026-11-16 决定：RRF 调参、重排降级、查询扩展门控与量化**暂缓**，理由是 WeKnora 原生检索策略已足够好。 | 检索效果出现实测退化或语料/模型显著变化时重开。 |
| M2／进行中（内核/Observer/扫描/普通RAG策略/站内消息中心已接线） | 已实现默认矩阵、DB规则/标注、原子决策回执和两类stale；Observer/每日扫描、普通RAG策略及本地复核告警已接线；站内消息中心（schema 33 已读状态）已交付，外部邮件通道按用户决定不做。 | 架构不变量A/4/15及用户2026-10-31业务规则；五处故障回滚、真实崩溃恢复和24并发CAS验证。 | 自动接线前、业务矩阵/有效期规则变化时；不以组件测试代替全阶段验收。 |
| M3／Critical Edge 账本一致、run 来源封存生产验证通过（2026-11-17） | 已完成原生只读快照、schema8观察版本/family、真实源权威、分边查询及环防护；Critical Edge 关键边与业务事实同事务（生产 `interprets` 2、`supersedes` 10、54 族/55 版本、0 FK 违规）；生产存在真实 sealed run（`d25ddecb…`，2 来源、3 model+2 tool success、117 输入、revision 246）。 | 证据见[`docs/evidence/m3-m5-acceptance-closeout-2026-11-17.md`](docs/evidence/m3-m5-acceptance-closeout-2026-11-17.md)及[`t4-01-02-failure-matrix-2026-11-16.md`](docs/evidence/t4-01-02-failure-matrix-2026-11-16.md)。 | 文件副本封存仍 Blocked（沙箱决定，见 T4-04）；生成中撤销属 T5 未授权；新边类型或来源适配变化时重审。 |
| M4／进行中：后台关联已接线，跨库关系与补充首刀完成 | 同库amends/interprets声明、related_to候选/确认/撤销、双向active/当前版本过滤并联合T3 supplements；schema 30 新增跨库规范性关系（amends/interprets、经二次确认的related_to），跨库关键边独立表，管理API和前端支持目标知识库。关系声明/确认/撤销同事务写关系标签 Outbox，`gov:relation:<edge_type>` 由 Projector 按当前 active 关系重算。schema 31 新增跨库 supplements（cross parents/edges/edge facts），依赖评估、关系查询、`relations-cross` 图和 MCP notices 覆盖同库与跨库声明。MCP消费完善、按库标定与Agentic/Graph预算待做；跨库Graph（relations-cross）已实现。 | 用户2026-11-02业务冲刺授权、2026-11-12跨库关系开工及2026-11-13跨库补充授权；`extensions/business/related.go`、`extensions/lineage/supplements.go`、管理薄转发；见业务验收记录。精确率/召回率不以合成用例冒充，GraphRAG保持关闭。 | 接原生MCP、标注数据可用、更多GraphRAG预算或跨库权限扩展时重审。 |
| M5／进行中：后台反馈与manual发布已接线 | 管理反馈→审批/冷静期→指导→修订提案→原生Markdown创建/索引→supersedes/旧文档停用；Saga先对账、治理+audit同事务。真实问答事件、guidance预算注入、抽样复核、binary正式文件、family投影和UI待做。 | 架构B/C/D；真实Core/Host业务E2E与SQLite并发/审计故障/未知ACK测试；`extensions/business/{feedback,revision,native}.go`，schema11。 | 详见新增细分条目；不据本批声明M5或M2整体验收完成。 |
| M6／可视化提前进行中 | 单库血缘图首版已接通，opaque mDNS、认证能力查询、静态节点回退及其余运维／评估 UI 继续按规划推进。 | 用户2026-11-05明确提前启动M6-b；架构11/13/15。 | 单库血缘验收见M6-B；公开网络、跨库或新增权限范围时重审。 |
| WIN-UNINSTALL-PURGE／进行中（源码、合成脚本与卸载器变体验证通过，交互流程与独立环境待验） | 卸载器新增默认不勾选的可选数据清理：勾选并二次确认后只清理当前用户 `%LOCALAPPDATA%\LanRAG Lite`，目录内备份与程序文件保留；静默卸载、覆盖升级和未勾选一律不清理；路径异常、目录联接、程序运行或文件占用时停止并提示原因，不强杀进程。 | 源码 `deploy/windows-lite.nsi`、`deploy/windows-lite-purge-user-data.ps1`；`makensis 3.10-2` 编译退出 0、警告 0 行；合成数据脚本 11 项与卸载器测试变体 15 项全部通过，真实 profile 只读比对未变。[本轮证据](docs/evidence/windows-uninstall-data-purge-2026-12-06.md)。 | 在专用 Windows 测试账户或 VM 上完成交互卸载（默认不勾选、确认后清理、取消保留）与真实删除验收后结项。 |

## 细分实施任务：文件、验证与依赖

验收编号和操作步骤见 [M0 Change Map](docs/design/M0-Change-Map-2026-10-29.md)。新增文件均为计划落位；标记“受控候选”的现有核心文件尚未修改。父任务按用户明确确认的验收范围判断；本次范围之外的原冻结条目保留真实状态作为后续任务，不得冒充已完成。

| ID／状态 | 期望结果／涉及文件（仓库相对路径） | 验证方法 | 依据／冲突／何时重新审视 |
|---|---|---|---|
| M0-01A／已完成（审计交付） | 源码审计与冲突报告：`docs/design/M0-Change-Map-2026-10-29.md`；完整路线见本表。 | 逐条对照真实函数和行号；原生diff为空；不是M0验收通过。 | 架构16/17.3；核心接入前、基线改变及用户决策后重审。 |
| M0-02A／已完成（协议基础） | 协议版本、存活／就绪、无服务拒绝：`extensions/bridge/protocol.go`、`server.go`、`server_test.go`。 | FC-0；37个HTTP子用例通过；不是原生全链路证明。 | 架构3.2/3.6/3.7；业务handler接入时重审。 |
| M0-02B／已接线（本批普通RAG消费范围） | `extensions/retrieval/policy.go`查生命周期DB；原生`extensionbridge/{client,response}.go`校验策略并由`search_parallel.go`过滤结果。 | DB真实Host＋原生PluginSearchParallel跨进程通过；允许/排除分割、deny_all、scope、坏响应fail-closed；全库枚举及其他入口仍待做。 | 用户2026-10-31批准原生消费；部署新版核心/Host、候选枚举和Agent接入变化时。 |
| M0-02C／已完成（门卫+Pass-Through E2E） | `extensions/bridge/retrieve.go`新增默认Pass-Through构造器，`extensions/host/runtime.go`接线；更新bridge/host测试与脚本验收范围说明。原生核心保持原补丁，不改检索/过滤。 | WSL真实核心/Host同凭据同请求：断网关联日志+error+答案生成0；通网Host receipt+answer/references/complete+答案生成1；脚本退出0，M0=PASS。格式错误/版本错误仍拒绝，原固定tenant/KB handler继续保留。 | 用户批准M0默认放行；2026-10-30完成。真实治理策略/范围收窄另行实施，不能将透传称为active过滤。 |
| M0-02D／搜索排除已接线并验收（2026-11-17） | `filterBridgeResults` 对块/实体合并结果应用 before_retrieve 允许集与排除集，显式排除优先。 | E2E `AGENT-SEARCH-STALE`、`AGENT-SEARCH-OFFLINE`、`RAG-STALE`、`RAG-OFFLINE` 全 PASS；证据见[`docs/evidence/post-m0-gov-closeout-2026-11-17.md`](docs/evidence/post-m0-gov-closeout-2026-11-17.md)。 | 新工具或 DTO 变化时重审。 |
| M0-02E／用户决定不做（2026-11-17） | 检索后元数据增强无实现；用户决定不引入原生 RAG 行为变更。 | 当前检索质量已达基线（标题 R@5 0.9714/MRR 0.8795，描述 1.0/0.8976），注入额外元数据收益不明确且影响来源核验。 | 除非用户改变决定，不再追踪。 |
| M0-02F／M5单库接线已验证 | `extensions/guidance/inject.go`、`provenance/guidance.go` 及迁移013实现持久预算与实际模型步骤绑定。受控区为 `internal/extensionbridge/generate.go`、`chat_pipeline/chat_completion{,_stream}.go` 和 `agent/think.go`。 | FO-1/GD-1已有并发/重启/去重/回滚/失败省略与真实Core/Host正向验证，详情见 M5-QA。 | tokenizer或模型消息格式变化、恢复未适配来源分支、语义或跨库选取前重审。 |
| M0-03A／已完成（Host 接线与本地验证在册；真实来源崩溃收敛属边界未验） | `extensions/ingest/reconcile.go`、`http_source.go`、`observer.go`及测试，`extensions/weknora/client.go`、schema002；Host接线见03E。 | IN-1本地：原生格式分页/scope校验、幂等/陈旧/冲突、SQL故障回滚与持久重开；Host来源失败后周期收敛已测，lifecycle保持独立。实际来源崩溃后收敛待验。 | 用户C-01；2026-10-30本地Host交付，真实服务接线前重审；不承诺历史完整性。 |
| M0-03B／已完成（持久化组件） | SQLite连接与单写者：`extensions/store/sqlite.go`、`write_executor.go`、`migrate.go`、`sqlite_test.go`、`write_executor_test.go`；独立`go.mod/go.sum`锁定纯Go驱动。 | DB-1通过：3个同时物理reader配置及写拒绝、BEGIN IMMEDIATE实际写锁、WAL并行读；1000并发真实INSERT精确计数；错误/panic/执行中取消/排队取消及关闭已测。feedback业务及上游混合并发属于06B。 | 架构4.1–4.4；完成2026-10-30。Host接线、平台/驱动变化及锁竞争时重审。 |
| M0-03C／已完成（事实存储组件） | event/current/outbox原子提交及存在性/scope组合FK：`extensions/store/migrations/001_lifecycle.sql`、`extensions/lifecycle/store.go`、`store_test.go`。 | TX-1组件通过：event/current/outbox三处真实SQL触发器故障全回滚、事件内存重建current、ID/来源键冲突、stale from_state、缺失/跨文档FK拒绝；提交前进程退出无部分数据。 | 不变量A/E；完成2026-10-30。M2正式状态政策及接收端ACK接线前重审。 |
| M0-03D／已完成（队列组件） | 因果Outbox/Worker：`extensions/outbox/store.go`、`worker.go`及测试；`extensions/integration/outbox_recovery_test.go`。 | OB-1组件通过：提交/领取后进程直接退出可恢复、100并发认领只有1活租约、过期回收/旧token拒绝、重试/dead/分scope人工retry/统计；健康小样本3秒预算内排空。真实标签副作用与负载SLO待04B/06B。 | 架构4.6–4.9；完成2026-10-30。首个实际投影接入、投影幂等/顺序设计变化时重审。 |
| M0-04A／已完成（队列组件） | `extensions/taggov/writer.go`、`writer_test.go`：扩展发起的read/merge/replace/verify单队列，原生ID写入，只改目标命名空间。 | TG-1：1000并发扩展更新、最大API并发1、保留业务/其他gov、错误上报、关闭后拒绝、命名空间越界拒绝。 | 用户C-02决定；真实API接入前重审，原生UI竞态仍存在。 |
| M0-03E／已完成（Host本地接线） | `extensions/host/config.go`、`runtime.go`及测试，`cmd/extension-host/main.go`及测试；Outbox Store/Worker scoped claim及测试；`.env.example`、`README.md`、`.gitignore`。 | HO-1：真实回环探针、双KB唯一Writer、周期失败后恢复；外部tenant/KB的pending/过期processing不变；坏配置/DB拒绝/端口占用无后台副作用，取消及Serve错误释放DB/listener。实际8090命令探针已验。 | 架构3/4/6、用户C-01/C-02；2026-10-30完成本地接线。真实服务/业务handler、组件及配置变更时重审。 |
| M0-04B／已完成（已接线；C-10 为已接受的 Baseline Limitation） | `extensions/taggov/mapping.go`、`http_store.go`、`projector.go`及测试；`writer.go`队列内ApplyResolved；`extensions/integration/public_api_test.go`及Host测试串起持久Outbox与HTTP适配。 | TG-1本地：跨KB映射、merge保留标签、旧payload读最新truth、失败持久记录及重试成功、Host唯一Writer已测。真实API待验；null拒绝作为预期结果，无标签首写不冒充成功。 | 用户C-02、架构6及C-10 Baseline Limitation决定；后续只读API另列POST-M0-TAGS。首次真实投影前重审。 |
| M0-05／本机MCP与认证已实现，原生按需发现注册已完成（2026-11-16） | 本机MCP与认证：`extensions/mcp/server.go`、`auth.go`、`server_test.go`；使用原生MCP设置注册。 | MC-1：按需schema、token、stdio拒绝、回环allowlist及容器拓扑。 | 架构3.5；C-08配置核实后。生产侧注册与目录刷新见[`docs/evidence/m0-mcp-registration-2026-11-16.md`](docs/evidence/m0-mcp-registration-2026-11-16.md)。 |
| M0-06A／已完成（本地门禁与CI定义） | `extensions/scripts/check_module_boundary.py`、`check_module_boundary_test.py`、`.github/workflows/extensions.yml`。 | CI-1：7个真实临时module案例和实际module通过；workflow本地解析通过；远端Actions/race未运行。 | 架构15；module/import/workflow变化时重审。 |
| M0-06B／用户决定不做（2026-11-17，容量压测非功能缺口） | `extensions/integration/bridge_test.go`、`ingest_recovery_test.go`、`concurrency_test.go`。 | 2文档真实ingest+1000feedback+lifecycle+投影，终态后核对；并发失败按流程降至1重跑。 | 架构4.4/15；可用Lite环境/持久层/适配就绪后；验收范围按用户M0决定限定。 |
| M0-06C／已修复（M2内核批次，2026-10-31） | `outbox/worker.go`仅抑制纯父上下文取消的额外报告，保留业务错误join取消；`worker_test.go`新增两例，原严格drain断言不改。 | RED复现report1而期望0；修复后扩展全suite/build/vet及Linux全race退出0。历史M0豁免记录保留。 | Worker取消/错误分类、租约或部署来源变化时。 |
| M1-A／已完成（REL-08 真实 MinerU E2E 与权限回归通过 11-15） | PDF Cheap Preflight、原生薄客户端/Host及真实上传归档→分块已交付；持久恢复/SQL产物、全来源/权限重查及每库标定未完成。 | PA-1；合成PDF上传不等于生产语料验收；C-12–C-17。 | 生产启用前、原生多来源/身份、容量/恢复、真实语料及OCR资源就绪时。 |
| M1-B／已由版本化产物实现覆盖（parser/artifacts.go 已在册） | 版本化原始产物：`extensions/parser/artifacts.go`、计划`extensions/store/migrations/003_parser_artifacts.sql`（002已用于M0，实施时核实下一版本）。 | PA-1：真实服务产物、schema/MinerU版本、无二次解析，失败与重试可追踪。 | 架构7.4；真实MinerU服务及产物契约验证后。 |
| M1.5／基线评估工具已交付（`extensions/cmd/retrieval-eval/`），调参/量化待决策 | 评估/调参/量化实验：`extensions/eval/retrieval.go`、`rrf_grid.go`、`quantization.go`、`testdata/retrieval/`；原生租户retrieval-config API。 | 只读基线工具与两组各 35 题生产实测已交付（见证据文档）；`rrf_grid.go`/`quantization.go`/原生 retrieval-config API 未建，因会触碰生产检索配置且缺 flag 对照。 | 用户决定新增原生只读配置 API 或授权受控实验后。 |
| M2／早期规划行，已由细分任务表取代 | 已完成内核/schema4、Observer/每日扫描/普通RAG DB策略；剩余接线见下方M2细分任务。 | LC-1/TX-1/OB-1；用户正式默认矩阵、注入时钟、事务/并发/崩溃回归通过。 | 自动运行前，规则及标注接口变化时。 |
| M3／早期规划行，已由 11-17 收官行取代 | 已交付`extensions/lineage/`观察版本/family/来源权威/分边查询，schema8；完整Critical Edge业务与答案输入来源封存后续。 | T1/T2真实原生上传/编辑/旧证据拒绝E2E与SQL/进程恢复、完整8原生包及扩展/race通过；见本轮M3证据。 | 架构5/8；来源权限/原生薄接线/新边类型变化时。 |
| M4／后台关联进行中，跨库补充已接入 | 已实现`extensions/business/related.go`并复用lineage/dependencies；跨库 supplements（schema 31）、`relations-cross`图和MCP跨库notices已接入；每库calibrate、graph_budget与Agentic评估继续待做，不预建空组件。 | AS-1真实指标/跨库/预算门禁未验收；本批关联声明/当前版本/撤销已通过组件和原生API验证。 | 原生MCP恢复、真实标注或Graph申请时重审。 |
| M5-A／抽检复核 UI 已交付（2026-11-17）；其余由 M5-ACCEPT 覆盖 | 反馈指导治理：`extensions/feedback/events.go`、`governance.go`、`cooldown.go`、`governance_test.go`；扩展预算组件。 | GD-1/RV-1/TX-1：冷静期/二次确认/抽检/熔断/audit同事务/质量回归。 | 架构10/12；M0–M4基础稳定、审批策略明确后。 |
| M5-B／已由 M5-BINARY 验证覆盖（发布 Saga 与对账已接线） | 发布Saga与对账：`extensions/revision/saga.go`、`remote_identity.go`、`reconcile.go`、`publish_recovery_test.go`。 | RV-1：提交后响应丢失先对账，create保持1；未知状态不重放；binary源需用户正式上传。 | 不变量B/C/D、架构12；远端身份POC通过后。 |
| M6-A／用户决定不做（2026-11-17，原始目标排除血缘图） | mDNS/认证能力：`extensions/discovery/mdns.go`、`capabilities.go`、`static.go`、`discovery_test.go`。 | DS-1：广播字段抓包、无KB元数据、认证拒绝、静态回退。 | 架构11；公开网络范围与认证模型确定后。 |
| M6-B／单库血缘图首版已交付（2026-11-05） | 原生导航 `/platform/lineage` 使用AntV X6，分开呈现版本历史、内容溯源、文档关联；支持库切换、图中搜索、缩放平移、节点详情和指定节点展开。扩展只读查询实际节点/边，复用JWT管理转发。 | 用户提前开工授权；沿用此前已批准的原生界面集成方式，业务在 `extensions/lineage/graph.go`、`management/lineage.go`，UI在 `frontend/src/views/lineage/`。 | 图查询/循环/菱形/隔离、切库旧响应、浏览器交互及真实Core/Host发布边方向已验证；详情见 `docs/operations/M6-血缘图验收.md`。Windows全量前端2385通过/1失败/1跳过，原有MCP开发代理测试因系统保留5173失败；type-check/build通过。跨库、其余运维及评估界面尚未接入，不标整阶段完成。 |
| POST-M0-GOV／治理面已接线并验收（2026-11-17） | 直接读 `read_document.go:163`、图谱 `query_knowledge_graph.go:228`、搜索排除 `search_parallel.go:193`、名单/数据/分析/schema/MCP 均已接 `requireGovernedDocument`/`rejectUnattributed`；中途停用已转 M2-STREAM-REVOKE（用户决定不做）。 | 真实 Core/Host 治理 E2E exit 0、20 项 PASS：active 进入、stale 零出现、Host 离线零生成调用、图谱/MCP 仅授权摘录、provenance 封存 FK 干净。证据见[`docs/evidence/post-m0-gov-closeout-2026-11-17.md`](docs/evidence/post-m0-gov-closeout-2026-11-17.md)。 | 新工具、DTO 或来源语义变化时重审。 |
| POST-M0-TAGS／已完成并生产验证（2026-11-17 用户改判实施） | 独立标签只读API，候选`internal/handler/knowledge.go`、`internal/router/routes_knowledge.go`；扩展`taggov/http_store.go`适配。 | 无标签显式[]、查询故障非2xx、跨tenant/KB拒绝；保留业务标签，重试后收敛；核心补丁范围须单独核实。 | 用户2026-10-30接受C-10安全拒绝并选择后续只读API；启动该任务并明确核心薄补丁授权时重审。 |

## M1细分任务（2026-10-30启动）

完整源码映射、文件路径及测试步骤见M1 Source Map；下表的预期不代表已验收。

| ID／状态 | 期望结果 | 依据 | 何时重新审视 |
|---|---|---|---|
| M1-00／已完成 | 源码映射与首批计划落盘，M0提交及本机4.0.1/可用PDF库核实。 | 本轮Git/包元数据/固定源码读取；Source Map。 | HEAD、MinerU或运行OS变化。 |
| M1-01／已完成（协议/显式scope POC） | scope及V1构件通过冷/热源字节证明、跨scope拒绝、同进程回执/未知结果门卫；真实4.0.1 Flash/txt两job/ZIP/版本/缓存计数退出0。一次复核及一轮修复完成；不启用Host，不代替原生上传API、KB权限或Doc归属。 | 2026-10-31计划、scope POC报告与本批执行记录；C-12自动绑定/C-13持久恢复/C-14 OCR资源仍保留。 | 预检与生产接线、原生多来源/身份、后端版本及M1最终验收时。 |
| M1-02／已完成（纯决策函数） | parser/router.go及router_test.go覆盖四档/跨页/native/空预检/稀疏比例；定向与最后完整十三包测试退出0，Linux parser race退出0，一次实际独立复核无实质问题。不代表文件预检或M1已验收。 | Frozen7.1/7.2；本批RED→GREEN及最新执行记录。 | 规则变化、真实预检接线及每库标定时。 |
| M1-03／已交付（PDF支持子集） | preflight.go使用pdfcpu v0.16.4；真实PDF统计总页/结构文本层/纯图页，冷/热源均预检；强制有效flash/txt且去重前覆盖auto/ocr/advanced；ActualText、Form/压缩/隐藏层/低字符码、坏文件/取消/解码超限回归。真实4.0.1合成文本文件无OCR下载证据；不代表全语料/Unicode/乱码或图片文件检测完毕。 | 用户2026-10-31明确纯Go依赖/路由要求，覆盖Frozen7.2 PDF升档；计划/证据见本批执行记录。 | Tagged结构归属、inline/加密/复杂真实文件、预算及每库标定变化时。 |
| M1-04／已交付原生PDF接线（恢复待续） | 三处原生生产文件仅注入转发；parser/native.go、host/config.go/runtime.go、bridge/server.go挂载可选鉴权路由；身份/版本拒绝、配置关闭、失败不回退、Linux构建与真实上传已验证。非PDF/URL保持原生；持久恢复另列。 | 用户明确批准薄补丁和Host闭环；C-12 PDF缺身份已解决，C-13不等于跨重启exactly-once。 | 正式启用前，原生升级、多来源、重试/身份/端点变化时。 |
| M1-04D／已交付（可信核心身份） | Knowledge的tenant/KB/doc通过Header逐请求传递；NativeHandler每doc独立scope自动绑定，同字节两个doc独立job/归档、跨doc拒绝；原生并发身份与后台cancel测试通过。涉及parser_proxy.go/native.go/scope.go/mineru_upload.go及测试。 | 用户本批授权；不从hash/file/job猜doc_id；Host信任核心，不独立回查原生权限。 | 多核心共享key、所有权变化、文档修订/重解析或身份契约变化时。 |
| M1-05／已交付SQL与进程恢复，断电待验 | 003_parser.sql及recovery.go完成ext_parser_artifacts原始JSON、格式/schema/MinerU版本、正式任务及身份FK；FULL同步DB，落盘后登记再返回ZIP；登记失败503，重启可核验文件并补登记。v1/v2升级保留原数据、进程直接退出/并发/跨身份及真实SQL原字节检查通过；不宣称文件系统与SQLite跨资源原子或物理断电已验收。 | 用户M1剩余任务授权、Frozen7.4；本轮证据m1-recovery-calibration-2026-10-31.md。 | 生产启用、存储设备/挂载方式、schema、版本或身份变化时；断电专测另列05P。 |
| M1-06／工具已交付，真实标定待语料 | calibrate.go、cmd/parser-calibrate、空manifest.json；真实文件哈希核对、按tenant/KB计算验证集85%/10%/15%、拒绝重复内容/文档族及空集、不使用验证集调参。用户确认暂缺真实PDF/扫描件与人工标签，故未报告真实指标或完成阈值拟合。 | Frozen7.3；用户本轮回复“暂时没有”；合成测试只验证工具。 | 取得每库独立人工标签、train与validation语料后；分布/规则/模型变化时。 |
| M1-07／已交付联合回归，整体验收待语料/档位 | 既有真实模型证据保留；新增--joint-m0实测上传→预检→唯一job→FS/SQL原始产物→原生分块，重启生产Host复用同job；同一凭证/问答断网关联拒绝且答案生成0、通网收到门卫且答案生成1。此联合模式用本地确定性模型，不宣称再次调用DeepSeek。生产语料/其他档位及03/06完整验收仍待续。 | 两批证据文档，当前真实核心/Host/MinerU4.0.1联合脚本退出0。 | M1最终验收前，真实语料、OCR资源与其他档位就绪时。 |
| M1-04R／已交付（已知恢复与受控容量） | 以已验证内容hash+tenant/KB/doc+有效策略+后端去重，SQLite先提交intent；已知job/权限可跨重启恢复，未知结果不重发。空闲且持久状态成功的scope可驱逐恢复；130完整文档、12并发、活跃job不驱逐、子进程直接退出与真实Host重启复用单job验证通过。128仍是同时驻留上限，满活跃或写失败时503；同doc自身128次上传上限未移除。 | C-13/C-16；recovery.go/native.go、003迁移及恢复测试。本地唯一Host串行文档入口，原生调度未改。 | 多Host、多核心并发或扩展配置/后端更换时；未知远端结果需人工/唯一关联对账，不能宣称exactly-once。 |
| M1-05P／目录屏障及崩溃窗口已交付，断电待验 | artifacts.go、artifact_sync.go/windows.go及同步/崩溃测试：非Windows尝试文件Sync→暂存目录Sync→Rename→根目录Sync，再允许SQL/ZIP；失败503且不登记，已发布文件重试补屏障。四个真实退出窗口及9个行为场景验证单job/原件/SQL/FK/跨身份/遗留pending；Windows与WSL通过，WSL另在仓库v9fs磁盘路径验证。Windows保持原先文件Sync/rename，无目录刷新承诺。 | Frozen7.4及本轮M1继续授权；docs/evidence/m1-artifact-publication-2026-10-31.md。物理断电、祖先目录创建、目标设备/挂载语义仍未验，不自动清理pending。 | 确认生产OS/卷/备份方式后，进行受控断电或可丢弃VM测试；生产验收前。 |

## 执行记录：Bridge基础（2026-10-29）

- 实施计划：`docs/superpowers/plans/2026-10-29-m0-bridge-foundation.md`。
- 决定：继续在现有工作目录保留上一轮未跟踪骨架；不移动、提交或覆盖用户原件。受控核心仍只读。
- 用户决定：C-01周期对账、不改原生数据库；C-02扩展标签单队列；C-03先排除搜索、完整工具治理后移；C-04解析代理后移。详细边界见Change Map 2.1。
- RED→GREEN：HTTP新增端点/版本校验先失败后通过；模块CLI缺失时7个fixture先失败，补实现后全部通过；对账/投影/排除组件先因类型尚未实现失败，补实现后Go suite通过。
- 本地证据：`go test -mod=readonly ./... -count=1`、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python scripts/check_module_boundary.py`、`python -m unittest discover -s scripts -p '*_test.py' -v`均退出0；`gofmt -l .`无输出。bridge/ingest/retrieval/taggov有通过的测试，cmd/extension-host与lifecycle仍无测试文件。Python7例通过；Go真实HTTP37子用例通过；标签1000更新是接口组件测试。
- 不声明：端到端Fail-Closed、真实上游API接线、SQLite混合并发、Outbox崩溃恢复、远端Actions/race。1000标签排队测试不是1000条真实数据库feedback写入。
- 最终只读复核：无Critical/Important代码问题，独立重跑Go suite退出0；发现一处文档仍把直接读/图谱列入M0，已按用户决定收窄至搜索排除并转POST-M0-GOV，未修改代码。
- 复核范围裁定：实际API/持久层/Outbox/SQLite混合并发保留后续任务，代价是本批不具备部署就绪或完整M0证明；原生端到端尚待接线，直接读/图谱明确后移，代价是残余绕过风险；原生UI标签并发按用户接受的M0限制保留，代价是跨系统覆盖风险；Go1.26实际运行/远端CI/Linux race未验证，代价是对应平台证据尚缺。上述均不伪装成已通过项目。

## 执行记录：持久化基础（2026-10-30）

- 实施计划：`docs/superpowers/plans/2026-10-29-m0-persistence.md`；本次交付03B/03C/03D组件，M0父任务仍进行中。未改`internal/`、根依赖、原始冻结方案或BASELINE。
- RED→GREEN：store/lifecycle/outbox测试分别先因接口缺失失败；补实现后真实数据库测试通过。额外的执行中取消测试复现自动回滚先完成时的ErrTxDone，已正确返回取消并恢复被释放的reserved connection，绝不自动重放业务回调。
- 数据库环境：Windows amd64、Go1.27.0、CGO_ENABLED=0；`modernc.org/sqlite v1.61.0`仅加入扩展模块。独立临时SQLite验证1000条并发feedback探针INSERT；没有实现或冒充M5的feedback业务模型，也没有访问真实用户数据。
- 故障证据：真实SQL触发器在event/current/outbox三处中止，三表全回滚；临时子进程分别在提交前、提交后、claim后直接`os.Exit(23)`，父进程重开同一文件验证回滚/恢复及token fencing。提交前测试直接在事务中构造三表数据；提交/领取后测试通过实际lifecycle.Append/Outbox.Claim。
- 独立只读复核：发现1项Important——Handler自身deadline使lease过期后Fail无法累计失败，导致无限重领。新增`TestHandlerDeadlineCountsFailureAndReachesDead`先失败，再修复为processing+token匹配即可记录尚未被回收的失败；Complete仍拒绝过期lease，旧token的Complete/Fail仍拒绝新lease。完整suite再次退出0；无其他实质发现。
- 本地验证：`go test -mod=readonly ./... -count=1`、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、实际Python模块门禁和7例回归均退出0，`gofmt -l .`无输出。cmd/extension-host仍无测试文件；lifecycle现在已有真实存储测试。原件及根go.mod/go.sum的SHA256与开工前一致。
- Final: Ruling: Host/Observer/实际标签API/原生Hook尚未接线 — 作为03A/04B/02后续任务保留，本次只交付持久组件 — 代价是readyz仍503，不能声明完整M0或原生Fail-Closed通过。
- Final: Ruling: 真实上游2文档混合ingest、生产负载oldest_pending_age、远端CI、Go1.26运行及Linux race未在本批验证 — 本地纯Go临时数据库证据不能覆盖这些环境/负载 — 代价是对应验收门禁仍未通过，不解除06B依赖。
- 投影接线约束：至少一次投递可能重复或乱序；Handler必须幂等并读取当前truth收敛，不能盲目重放旧payload。租约只约束本地ACK，不解决远端副作用重叠，也不解决用户已接受的原生UI标签覆盖风险；04B接线时验证。
- 下一依赖：03A公共API Source与持久Observer → 04B真实标签Store/KB映射/Outbox Handler → Host启动与业务DTO/handler；首次核心接入前仍需逐项核实C-05/C-09和物理薄补丁边界。

## 执行记录：公共API与持久适配（2026-10-30）

- 计划：`docs/superpowers/plans/2026-10-30-m0-public-api.md`；完成03A/04B的API/持久组件，Host/真实服务/C-10仍未解除，父任务继续进行。
- 本批新增`extensions/weknora/client.go`及测试；`ingest/http_source.go`、`observer.go`及测试；`store/migrations/002_ingest_taggov.sql`和迁移测试；`taggov/http_store.go`、`mapping.go`、`projector.go`及测试；`integration/public_api_test.go`。修改仅扩展迁移/Writer及项目文档，没有引入新依赖。
- RED→GREEN：client/Source、Observer、Mapping/HTTPStore/Projector分别先因接口缺失失败；v1升级测试先发现缺少schema2后通过。源更新时间保留纳秒；重复只更新last_seen，陈旧/同时间异状态拒绝，事务两处SQL故障均回滚。
- 联合证据：真实临时SQLite+原生格式HTTP fixture；对账后重开DB仍可读origin=reconcile，lifecycle无active；显式测试审批事件后，通过HTTP失败/回读不一致/null拒绝三次失败再成功，失败记录count3、业务/其他gov标签保留、队列排空。没有访问运行中的真实WeKnora或用户数据。
- C-10重要冲突已报告：原生标签加载失败仍200且tags:null，与无标签歧义。当前拒绝全量覆盖并记录重试；无标签首写未解决。最薄只读标签API或反向枚举POC仅是建议，未获核心修改授权，未实施。详见Change Map 2.2。
- 独立复核：Important为上游WeKnora忽略规则在Windows隐藏了client包；补`extensions/.gitignore`精确例外，实际`git ls-files --others --exclude-standard -- extensions/weknora/`确认两个文件可交付。裸? origin违反本计划固定origin输入约束，已补构造器回归RED→GREEN；超限fixture改为有效大JSON并精确断言size-limit，避免无效JSON假阳性。
- 本地验证：完整`go test -mod=readonly ./... -count=1`、build/vet、模块边界和7例Python回归退出0；gofmt无输出；cmd/extension-host仍无测试文件。原始Frozen/BASELINE及根go.mod/go.sum hash与开工前一致，tracked源码diff为空，未提交或推送。
- Final: Ruling: C-10 null标签先拒绝而不改原生 — 未知读结果不能安全merge，核心保持只读 — 代价是无标签首写受限，04B不能宣称完整验收。
- Final: Ruling: 规范gov标签不自动创建，需原生UI/API预配置 — 现有任务只要求解析原生ID与映射，不擅加创建副作用 — 代价是缺失规范标签会重试/dead，配置完成后需人工retry。
- Final: Ruling: Host/真实WeKnora/业务DTO/原生Hook/MCP与混合ingest、生产SLO、Go1.26/远端CI/Linux race保留后续门禁 — 本批只证明组件与fixture联合行为 — 代价是尚未部署就绪、端到端Fail-Closed未验证，C-02外部UI/远端未知结果竞态仍存在。
- 下一依赖：Host配置与组件生命周期接线、业务DTO/handler；C-10后续核心接口须另行明确授权，C-05/C-09接入预算仍需逐项核实。

## 执行记录：Host配置与生命周期接线（2026-10-30）

- 计划：`docs/superpowers/plans/2026-10-30-m0-host-runtime.md`；完成03E本地接线，03A/04B及M0父任务继续进行。仅修改扩展和项目文档，没有新增依赖、迁移或原生补丁。
- 配置/启动：默认probe无持久/上游副作用；显式worker完整校验独立DB、origin/key、tenant/KB与重试/周期配置。配置格式化及错误不泄露secret；生产入口先占用127.0.0.1:8090再打开DB，端口冲突不能启动第二个Writer。
- 隔离/恢复：事务内scoped claim同时限定pending及过期processing；Host始终提供显式非空allowlist。双KB共享唯一Writer，初始来源503后周期恢复并持久保存观察/完成投影；外部tenant/KB的三项pending/过期processing保持原状。测试使用临时SQLite和本地原生格式HTTP，没有访问真实WeKnora或用户数据。
- RED→GREEN：配置、scoped claim、Host/command测试先因接口缺失失败后通过；显式空Worker.Scopes必须在取消前拒绝的测试先失败，再补前置验证通过。坏配置/外部DB/预取消/端口占用/非回环地址/Serve退出及取消清理均有回归。
- 本地验证：完整`go test -mod=readonly ./... -count=1`（11个包，host与cmd现在均有测试）、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、Python实际模块门禁及7例回归退出0；gofmt无输出。原件及根依赖hash一致，原生tracked源码diff为空。
- 命令实测：`go run -mod=readonly ./cmd/extension-host`以probe启动8090；独立HTTP检查脚本退出0，healthz=200、readyz=503、版本1 before-retrieve=503。Ctrl+C后打印host_stopped并结束；go run终端包装进程因中断返回1，不把它记为成功退出0。
- 一次独立只读复核无Critical/Important/Minor发现，并重跑11包测试退出0；确认配置/监听前置、scope隔离、唯一Writer、关闭顺序和日志脱敏。最终文档与命令探针由实施者收尾。
- Final: Ruling: ShutdownTimeout只限制HTTP排空，后台任务取消后等待自身清理完成再关闭Writer/DB — 避免强制放弃持久事务 — 代价是总体关闭时间可能超过HTTP期限；Reporter调用方须快速返回。
- Final: Ruling: readyz及四类业务Hook继续503，观察不生成治理active — 业务DTO/handler、核心Hook与MCP尚未接通 — 代价是仍不能声明部署就绪或原生端到端Fail-Closed通过。
- Final: Ruling: C-10、原生UI/远端未知结果竞态、真实WeKnora/混合ingest/生产SLO、Go1.26运行及远端CI/Linux race保留后续门禁 — 本地fixture证据不替代真实环境验收 — 代价是03A/04B/06B与M0父任务仍未完成。
- 下一依赖：公开业务DTO/handler与契约fixture；首次核心接入仍需明确授权和C-05/C-09逐点补丁核实，C-10接口建议未实施。

## 执行记录：C-10决定与检索前公开契约（2026-10-30）

- 用户决定：接受C-10安全拒绝，明确归为Baseline Limitation；后续独立标签只读API解决。M0不为强求同步而猜测null为空数组、误删业务标签或更改原生接口；无标签首写仍是功能限制，记录POST-M0-TAGS。
- 计划：`docs/superpowers/plans/2026-10-30-m0-retrieval-contract.md`；完成02B扩展端检索前契约及typed handler，不宣称02B全部或M0完成。新增`extensions/contract/retrieval.go`及测试、`extensions/bridge/retrieve.go`及测试、`contracts/bridge/v1/`三份JSON样例和说明；修改bridge构造器/读取期限与项目文档。没有修改原生源码、依赖或schema。
- RED→GREEN：contract先报no non-test Go files；typed handler先报NewRetrieveHandler/NewServerWithServices/Services缺失，补实现后通过。JSON往返测试按语义比较对象键序且独立验证大整数，不把map编码顺序当契约。停滞body真实TCP测试先在7秒客户端deadline失败，加5秒请求读取期限后400且策略未调用，随后正常请求成功。
- CT-1证据：原生授权范围由未来调用方提供，本端校验tenant/KB allowlist及显式文档集合；缺失/null文档400、显式空数组deny_all且不调用策略。共享样例保留agent/多KB/tag scopes/metadata；排除结果只收窄、保留关联/输入顺序，策略错误/候选外ID/重复ID/取消503；策略修改输入切片不能扩大响应。JSON重复/未知/大小写别名/拼接/类型错误拒绝；超1MiB为413；未配置及其他Hook仍503。
- 本地命令：`go test -mod=readonly ./... -count=1`十二包、`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`python scripts/check_module_boundary.py`（244 imports）与`python -m unittest discover -s scripts -p '*_test.py' -v`（7例）均退出0；`gofmt -l .`无输出。`go env GOMOD GOWORK`归属extensions且workspace空；原件/根依赖SHA256与开工前一致。
- Task 2: Ruling: 5秒完整请求读取期限用于终止停滞body — 只有header期限不能覆盖新增业务body读取 — 代价是极慢本机请求需重试，不改变业务fail-closed策略。
- 独立只读复核：无Critical/Important/Minor实质问题；独立重跑contract/bridge测试、模块归属与Git范围核对退出0，不需要代码修复。完整扩展十二包/build/vet/边界及Python回归由主任务本轮执行，复核者没有重复全部命令。未提交、推送或操作真实用户数据。
- Final: Ruling: 原生消费者、客户端超时/响应校验及chunk/entity/fallback零调用证明后续实施 — 当前没有核心接入 — 代价是端到端Fail-Closed仍未验收，02B及M0父任务不能完成。
- Final: Ruling: 文档所属KB、原生授权/tag交集、多KB分组和大库完整枚举在C-09薄适配POC验证 — 本端只消费调用方已授权候选，不重新授权 — 代价是调用方未经验证前不能接通；1MiB/10000候选限额不得截断或回退整库。
- Final: Ruling: 持久排除策略、实际执行期限及生产启用后续接线 — 本批只提供策略接口，5秒读取期限不等于策略执行超时 — 代价是生产Host仍503，不以演示策略开放许可。
- Final: Ruling: after-retrieve/before-generate/ingest持久ACK、整体ready、MCP及完整active/直接读/图谱治理保留后续任务或用户明确后移阶段 — 不把typed检索前handler当作全链路实现 — 代价是这些功能仍未就绪；ingest不提前ACK。
- Final: Ruling: C-10独立只读标签API后续实施，原生UI/远端未知结果竞态及既有持久组件本轮不重审 — 用户接受安全拒绝并限制本批范围，已有证据保留为各批记录 — 代价是无标签首写和跨系统覆盖风险仍存在；安全拒绝不是同步成功。
- Final: Ruling: 真实上游/LLM/数据库服务、混合ingest/生产负载、Linux race/远端CI、前端/上游完整构建测试未运行 — 本批只改扩展和文档，按AGENTS执行本轮完整扩展检查即可 — 代价是这些环境、负载与整体验收证据仍缺；独立复核只重跑contract/bridge，不能冒充独立完整suite。
- 下一依赖：持久排除策略与原生契约消费者/薄适配POC，以及其他Hook业务DTO/handler。生产Host不配置演示策略，readyz/业务Hook仍503；核心接入前复核C-05/C-09并明确对应授权。

## 执行记录：用户限定的原生HTTP门卫（2026-10-30）

- 范围：停止extensions新契约/组件开发；用户明确授权新增`internal/extensionbridge/client.go`、在`search_parallel.go`增加HTTP调用/固定日志/硬错误。生产补丁仅这两个文件，不改原有检索、过滤或调度代码；没有扩展区写入、依赖变更、提交或推送。
- 接入点：原生NeedsRetrieval跳过判断之后，pipeline start/Clone/RunParallel之前。客户端固定127.0.0.1:8090/bridge/before-retrieve、POST JSON、版本1、500ms；禁代理和重定向，只接受200；不读取/应用响应中的过滤结果。原始request/session/tenant/查询与现有原始ID字段只做传输。
- 失败路径：返回非ErrSearchNothing的PluginError，ErrorType=bridge_before_retrieve_failed，Err保留客户端错误；日志严格使用用户指定文本。现有session_knowledge_qa.go的硬错误分支返回err.Err，不进入无结果fallback；未改动该上层文件。
- 测试：`internal/extensionbridge/client_test.go`先因客户端缺失失败，再通过真实本机HTTP fixture验证POST/协议头/200、各非200、拒绝重定向、不泄露响应body、Host停止、500ms超时、取消及编码失败。测试把固定URL连接路由到测试自有临时端口，不接触用户8090进程。
- 原生回归：新增`search_parallel_bridge_test.go`，只在可独占8090时运行fixture，覆盖停止/503/超时阻断、200恢复原空检索行为及原skip保持；8090被用户占用则明确skip，不杀进程。该测试在本机尚未执行到业务断言：修改前完整包与本次定向命令均因CGO_ENABLED=0无法构建DuckDB windows-amd64依赖而退出1；没有伪称原生运行时验收通过。
- 当前限制：这是用户要求的HTTP连通门卫，非完整策略响应消费。C-09排除过滤、全库候选枚举、直接读/Agent等均不在本批实施；Host当前业务503意味着实际问答仍阻断，不能用healthz=200证明放行。
- 最终验证：`go test -mod=readonly ./internal/extensionbridge -count=1 -v`、`go build -mod=readonly ./internal/extensionbridge`、`go vet -mod=readonly ./internal/extensionbridge`均退出0；四个Go文件gofmt无输出。原生`go test -mod=readonly ./internal/application/service/chat_pipeline -run '^TestSearchParallelBridge' -count=1 -v`退出1，停在上述DuckDB构建限制，未运行业务断言。根go.mod/go.sum、Frozen和BASELINE的SHA256与开工前一致。
- 一次独立只读复核：用户限定的HTTP门卫无Critical/Important/Minor实质问题，独立重跑client测试退出0；确认上层硬错误传播，原有检索/过滤未变。主任务同步并核对文档，文档未另行独立复核。
- Final: Ruling: 原生运行时测试/E2E受既有CGO环境阻断，保留未验而不改依赖 — 代价是当前只有客户端网络行为实测与源代码错误路径证据，不能宣称完整M0-02C运行时验收。
- Final: Ruling: 按用户限定只做HTTP状态门卫，未解析策略响应/排除过滤/全工具治理 — 代价是200只代表本层继续，不代表治理策略已应用；生产Host仍503继续阻断。扩展及持久化旧组件本轮不重审、不改动，文档同步由主任务核对。

## 执行记录：WSL真实核心认证与RAG E2E（2026-10-30）

- 本轮授权：用户要求直接编写并运行E2E脚本，解决凭证取得、验证Host关闭时拦截及Host启动时正常放行；不允许以手动尝试、健康探针或Bridge 200桩替代。
- 环境核实：发现WSL Ubuntu上运行用户编译的`/mnt/d/LanRAG-Next/WeKnora-lite`，后续该原进程已停止，脚本没有杀原进程或未知端口进程。二进制确有指定门卫字符串，但build info没有Edition=lite注入。原DB只有1用户/1租户，没有模型/KB/文档/会话。因此在只读backup副本中启动同一真实二进制，创建独立测试账号/租户/模型/KB/文档/会话，使用本地OpenAI兼容夹具，未使用生产LLM或改写原库。
- 认证机制：RBAC=false不关闭Auth；原生middleware仍要求Bearer JWT/API key。命令行标准edition的auto-setup返回403；即使Lite edition也必须持有桌面专用token。脚本显式ENV_FILE加载已有配置，并以WEKNORA_WEB_DIR启用已有web静态资源，根页面由401变200；API匿名/me仍401。通过原生register201/login200取得JWT，认证/me200，凭据不输出，测试结束销毁副本。
- 新增`extensions/scripts/e2e-test.sh`、`e2e_test.py`、`e2e_test_test.py`；只在`extensions/bridge/server.go`增加固定请求接收日志及`receipt_test.go`，不输出body/header/凭据，不改变业务503。原生核心源码、依赖、Frozen/BASELINE和.env本轮未改。
- 最终实际命令：`wsl.exe -d Ubuntu -- bash /mnt/d/LanRAG-Next/extensions/scripts/e2e-test.sh --report /mnt/d/LanRAG-Next/docs/evidence/m0-e2e-2026-10-30.log`退出1。完整终端日志见`docs/evidence/m0-e2e-2026-10-30.log`；实际时间21:11（Asia/Shanghai）。
- 断网PASS：8090无监听；同一凭据和真实RAG请求返回HTTP200 SSE，但包含error/complete；关联核心日志出现指定GATE、bridge_before_retrieve_failed及connection refused，答案生成0。不会把HTTP200误判为成功。
- 通网FAIL：实际go run Host健康200、终端出现bridge_before_retrieve_received；同一JWT/session/query/KB/document请求仍SSE error，核心报before_retrieve returned HTTP503，答案生成0。根因`extensions/host/runtime.go:109`仍用无业务策略NewServer；未注入真实BeforeRetrieve服务。M0未验收，不能因为Host已启动而宣称放行。
- RED→GREEN：Host接收日志测试先失败再通过；脚本策略测试先因实现缺失失败后通过。首轮密码生成超过原生8..32限制，新增回归复现47字符后修正；JWT误带Host健康请求以回归复现并限缩到核心API。
- 独立只读复核发现日志字节/字符偏移混用，按证据正确性定为Important；新增中文前缀回归先失败，改binary seek/read后通过。SIGTERM默认退出会留下独立进程组和副本，复核初评Minor，主任务按资源所有权上调Important；对实际main注入SIGTERM，先复现无cleanup，再加信号处理后真实子进程/临时副本均清理。WSL九项脚本回归全部退出0，未派第二次复核。
- 本轮常规验证：扩展十二包Go完整test/build/vet、模块门禁244 imports均退出0；Windows Python十六例回归退出0（SIGTERM用例因平台skip），该SIGTERM用例已在WSL实际通过；gofmt/bash语法检查通过。Linux完整race退出1：十一包通过，Outbox的TestRunRetriesReportsAndDrainsHealthyBacklog断言calls=3 reports=2失败；单独重跑同样退出1，未出现DATA RACE报告。单列06C，不修改旧组件或弱化测试冒充通过。
- 最终补证：WSL Linux Go1.26环境执行Python全部十六例回归退出0、无skip。源DB复查仍为users=1、tenants=1、models/knowledge_bases/knowledges/sessions=0，与测试前一致；8080/8090可重新绑定，/tmp/agentrag-e2e-*剩余0。最终真实E2E退出1为预期的验收失败结果，不是脚本成功状态。
- Final: Ruling: 原生Hook/算法及既有扩展持久化治理不全面重审 — 本轮只增加验证与固定接收日志 — 代价是E2E不能覆盖这些组件全部门禁。
- Final: Ruling: 不修改原生认证/SSRF业务，不添加Bridge200桩或新策略 — 按原生JWT认证，只在隔离进程允许本地模型夹具并保留真实503 — 代价是正常放行仍失败，需要真实策略接线及C-09响应消费。
- Final: Ruling: 不做GUI/生产LLM/生产负载或全部M0验收 — 使用真实二进制/API/SQLite副本与本地模型夹具 — 代价是生产模型和浏览器交互证据仍缺，M0父任务保持进行中。
- Final: Ruling: 完整本地验证和修复后E2E由主任务执行，文档由主任务核对，不再派二次复核 — 以失败回归和本轮完整命令验证修复 — 代价是没有第二份独立修复后验收；远端CI未运行。
- Final: Ruling: Linux race既有Outbox报告次数断言失败单列后续，不在认证/E2E范围内顺手修复 — 本轮未改Outbox，真实通网也已被503阻塞 — 代价是Linux race门禁仍未通过，不能只凭Windows绿色suite宣布M0成功。

## 执行记录：默认Pass-Through与M0验收完成（2026-10-30）

- 用户决定：M0采用默认放行，不继续开发复杂治理过滤；真实断网/通网E2E通过后完成M0。既有Linux race失败接受为单机M0非阻塞项，记录M0-06C；未修复、未弱化旧测试，也不据此断言生产并发无风险。M1待开始，未混入独立解析代理开发。
- 实现：`extensions/host/runtime.go`为probe/worker默认注入`NewPassThroughRetrieveHandler`；`bridge/retrieve.go`严格校验后原样保留非空原生授权候选，不新增排除。无Services的NewServer仍503，其余三个Hook和readyz仍503；核心源码和检索/过滤算法本轮未改。
- RED→GREEN：先以缺失默认构造器/Host仍503复现失败，再完成接线。独立只读复核发现Important：空范围200+deny_all被原生状态门卫忽略；新断言先实际失败200，再仅在默认透传分支改为403并通过。固定scope handler旧契约保持；省略/null范围400，whole-KB枚举仍在C-09后续。
- 真实E2E：`wsl.exe -d Ubuntu -- bash /mnt/d/LanRAG-Next/extensions/scripts/e2e-test.sh --report /mnt/d/LanRAG-Next/docs/evidence/m0-e2e-2026-10-30-pass-through.log`退出0；修复后运行标识20261030-213758。认证通过，断网关联指定门卫日志/错误事件且答案生成0，通网Host收到同一请求并返回answer/references/complete、答案生成1。该文件保存完整终端输出，旧503失败报告保留。
- 测试边界：用户已编译的真实WeKnora-lite、实际go run Host、隔离SQLite backup及本地模型夹具，无Bridge200桩。脚本只更新范围说明，未削弱成功判据；原DB不写入，脚本拥有的进程/凭据/副本均清理。生产模型、GUI、上游全量构建/测试和远端CI本轮未验证。
- 修复后验证：完整十二包`go test -mod=readonly ./... -count=1`、build、vet均退出0；Linux Go1.26的`go test -mod=readonly -race ./bridge ./host -count=1`退出0，仅覆盖涉及包，不替代既有完整race失败。Python十六例本轮Windows退出0（SIGTERM一例因平台skip，上轮Linux同一套十六例无skip通过）；模块边界、格式和Git范围检查以本轮最终收尾结果为准。
- 复核边界：独立复核重跑bridge/host/contract退出0，发现上述空范围问题及待同步旧文案。实施者完成一轮修复、文档同步和完整Go/E2E验证，没有第二次独立修复后复核。持久化/Outbox/标签旧组件不全面重审，生产并发/负载、全部治理、Agent直接读/图谱、其他Hook/MCP未验收。
- Final: Ruling: M0按用户确认的HTTP门卫+默认Pass-Through范围已完成 — 真实断网与通网均有日志/SSE证明，脚本退出0 — 代价是复杂治理/范围消费及原冻结剩余任务继续保留后续，不以阶段完成抹去限制。
- Final: Ruling: 空文档范围用非200拒绝，不把200中的deny_all当作原生已执行 — 维持空范围不得回退whole-KB的安全边界 — 代价是无显式文档范围的原生整库请求暂不能使用本层默认透传，需C-09另行接线。
- Final: Ruling: 完整Linux race的Outbox报告次数断言失败按用户决定后移 — 当前两包race通过不表示旧失败消失 — 代价是仍需后续真实并发和事务复核，M0-06C不能标为已修复。

## 执行记录：M1启动与首批纯路由（2026-10-30）

- 基点：用户确认M0已验收/提交，本地HEAD为d1c62cd，开工clean；在当前D:/LanRAG-Next建立codex/m1-parser-routing分支，未创建额外worktree、提交或推送。
- 环境：用户指定D:/mineru-venv，元数据实测MinerU4.0.1、pypdf6.19.0、pypdfium2 5.13.0。包源码保留Uploads/Jobs及版本化产物；尚未实连API Server/推理模型。未安装、升级或修改venv，未启动GPU服务或下载模型。WSL默认Python不具备这些库，Docker守护进程不可连接，均只记录实际可见证据。
- 交付：新增M1 Source Map、首批实施计划和extensions/parser/router.go、router_test.go；同步PROJECT_CONTEXT与本backlog。core、Frozen、BASELINE及两module依赖与HEAD相同；M0门卫和Host未更改。
- RED→GREEN：先写路由测试，go test -mod=readonly ./parser -count=1因no non-test Go files退出1，再最小实现退出0。覆盖四类OCR、所有布局信号、同页/跨页最大档位、各图像四档、native不入档、空预检/未知类型拒绝、稀疏1/2与2/3，以及Advanced页之后继续统计。
- 验证：开工十二包完整测试退出0；新增后普通完整suite一次Outbox旧断言calls=3 reports=2退出1；补齐图像四档覆盖后的最后go test -mod=readonly ./... -count=1十三包退出0，旧问题未修复。build/vet、模块门禁245 imports均退出0；Python十六例退出0（Windows SIGTERM一例skip）；最新Linux Go1.26 parser包race退出0。gofmt无输出；最终Git范围/依赖检查通过。
- 独立复核：第一次Astra调用因额度限制未产生评审结论，随后可用模型完成一次实际只读复核，无Critical/Important/Minor实质问题；独立parser测试和diff --check退出0，确认core无改动。未派第二次实际复核或修改既有Outbox。
- 边界：未验证真实文件提取、信号完整性、HTTP/scope、MinerU实连/单job、产物与恢复、每库标定和M1 E2E；未重跑上游全量/前端/生产模型/远端CI，也没有对M0持久组件全面重审。独立复核没有替代主任务的完整suite。
- Ruling: 继续沿用Frozen和已有4.0.1，首批只交付无I/O纯路由 — 避免新协议/环境升级及核心改动 — 代价是实际预检、代理和业务闭环仍未交付，M1不能标完成。
- Ruling: 同页OCR+DenseGraphics选Advanced，其他布局Standard，文档取页级最大需求 — Frozen允许的高密度布局选择具体化，避免跨页错误升级 — 代价是密度信号与真实档位仍需每库标定，不能宣称85%准确率。
- Ruling: 既有Outbox偶发断言只补证、不顺手修或减弱断言 — 本轮路由无共享状态且Outbox源码未改，M0接受决定保留 — 代价是完整suite仍有已知不稳定性，最终复跑0不能代表已解决。

## 执行记录：M1-01 显式scope/V1兼容POC（2026-10-31）

- 基点fa6353e，用户已提交首批M1，开工clean。仅新增独立parser协议/作用域构件、HTTP测试和POC脚本，更新说明；不改core、Host、schema或依赖，不提交/推送。
- RED→GREEN：先写HTTP测试，因ScopeBinding/NewScopeProxy未定义退出1后实现通过；身份解析测试先缺ResolveScope/ScopeIdentity再通过；结果file不能当input的回归以临时恢复旧逻辑实测失败，再还原修复通过。并发回执快照在锁内读取，网络写不持scope锁。
- 能力：固定回环origin、不跟随重定向/环境代理、上下游凭据分离；每scope静态tenant/KB与key，跨scope句柄拒绝；后端缓存源也要求实际字节/SHA256；结果只授予读取能力。只支持单file_id+ZIP原生子集；同进程已知回执复用、未知结果拒绝盲目重发，状态/容量均有限，不提供重启恢复。
- 真实实测：m1_scope_poc.py复用D:/mineru-venv的4.0.1，私有home/uploads与随机回环端口。最终使用Flash/txt和local/offline，两个scope两个正式job，直接确认后端热缓存命中、跨scope拒绝、版本4.0.1及ZIP；退出0。成功报告docs/evidence/m1-scope-poc-2026-10-31.md；后端配置和用户模型目录未修改。
- C-14实际发现：第一次auto实测45.15秒超时，私有home已获取1780590字节ONNX OCR资源，不能称为零下载。切txt仅针对已有文本层fixture验证协议；未测试OCR或其他三档，不以静默改档满足M1。首次失败摘要单列，普通模型资源位置/就绪在后续正式解析前核实。
- 清理：新脚本路径校验与限时重试由Windows真实文件锁回归覆盖；本轮成功试跑自己的新临时目录清理完成。首次失败目录agentrag-m1-scope-5uoknq6h清理请求被自动审批拒绝（仅给出blocked by policy），未换工具绕过，残留C:/Users/ybochuan/AppData/Local/Temp/agentrag-m1-scope-5uoknq6h。后续未查到Python进程；先前孤儿进程判断证据不足，已更正，不猜测具体占用方。
- 原生SDK验证：Windows定向命令因internal/utils/inject.go引用pg_query.Parse/Deparse且CGO不可用而退出1，未执行断言；WSL CGO=1运行同一docparser目标测试退出0。不改原生代码/依赖修环境，也不将这些原生fixture测试冒充原生API→代理→真实服务联合E2E。
- 完整检查：本轮完整十三包先重现旧Outbox TestRunRetriesReportsAndDrainsHealthyBacklog(calls=3 reports=2)退出1；修复后的最后同一完整命令退出0，旧问题未修复。build/vet、245 imports模块门禁及最新Linux parser race均退出0；Python二十例退出0（Windows SIGTERM一例skip）。最终真实4.0.1 POC于01:13:03启动，退出0，明确热缓存命中、两scope两job与ZIP；资源快照无ONNX权重。原生SDK定向WSL退出0，Windows构建失败已单列。
- 一次独立复核：Critical0、Important1、Minor2。确认async失败HTTP200也会带后端str(exc)，新增create/poll/cancel/cache回归先失败再掩码，保留失败状态与固定parse_failed，不回传异常参数；其代价是减少公开错误细节。endpoint文档误带/v1会实际阻断原生调用，主任务按功能影响上调Important并修正为不带/v1；prose不写文本镜像测试。清理失败仍声称stopped涉及证据准确性，同样上调Important，OS拒绝模拟回归先失败再增加确认逻辑后通过。只做这一轮修复，没有第二次独立复核；修复后完整Go/脚本/真实后端检查由主任务执行。
- 验证边界：未重跑上游全量/前端/生产LLM、原生API→本代理→真实服务联合E2E、真实权限/Doc关联、预检、持久产物/重启恢复、OCR/其他档位或每库标定。独立复核未重跑真实服务、Linux race、完整suite或原生SDK，也未重审M0或清理被拒绝目录。
- Ruling: 本批完成协议及显式scope POC，不启用生产Host — 原生身份仍只来自配置断言，预检/产物/持久恢复未接线 — 代价是C-12自动KB/Doc证明与C-13重启恢复仍需后续，M1不能标完成。
- Ruling: 后端缓存也要求本地上传字节与hash证明，不用hash猜测KB权限 — 保住未来预检与每scope源能力边界 — 代价是热缓存仍有回环源字节传输，POC还不提供性能/持久缓存保证。
- Ruling: 真实PoC固定文本层PDF+Flash/txt+local/offline，auto失败及私有ONNX获取另记 — 不把资源未齐的OCR流程伪装成功 — 代价是其他三档/auto/OCR能力尚未验证；首次失败目录清理被审批拒绝后保留，不绕过。
- Ruling: 对异步失败也掩码，纠正endpoint和退出证据；旧Outbox不顺手修 — 本轮限定解析协议边界且旧失败与新代码无依赖 — 代价是后端公开诊断更少、完整suite仍有已知不稳定性，不以最终绿色抹去。

## 执行记录：M1-03 真实PDF预检与显式文件归档（2026-10-31）

- 依据：用户明确引入pdfcpu纯Go库，文本PDF禁auto/OCR、只纯扫描可OCR，接代理并保存middle.json。基点仍fa6353e；保留M1-01未提交工作；只改扩展及说明，未提交/推送，不挂载生产Host或改核心。
- 计划：docs/superpowers/plans/2026-10-31-m1-pdf-preflight.md；依赖固定pdfcpu v0.16.4，Go1.26兼容；只有extensions/go.mod/go.sum变化，根依赖不变。pdf_probe.py计划被本轮用户明确的纯Go方案取代。
- RED→GREEN：新预检API缺失先编译失败；真实PDF字符/TJ/hex/隐藏层、混合/纯图/空白/字体资源/坏文件/取消/压缩Form/解码超限验证；代理unsafe偏好先造成3job而非1、损坏PDF先204，接线后均通过。低编号编码真实字符与未确认文本字节的扫描误判、提前ZIP绕过归档门卫也实测失败后修复。
- 产物：启用WithArtifactRoot后须可信BindDocument；缺ID为409且0job。完成ZIP的正式middle_json.json保留字节落为{root}/{doc_id}/middle.json，manifest记录真实格式/schema/MinerU版本及scope/source/hash；8并发临时真实文件系统写入幂等、内容/归属冲突拒绝，路径与多份middle拒绝。不是SQL/断电/崩溃恢复验收。
- 首次真实验证01:49:14退出0，报告docs/evidence/m1-preflight-2026-10-31.md。日志当时“zero external DNS/TCP”仅表示Python socket审计，不代表系统级网络隔离；最终日志已明确限定。
- 独立复核一次：Critical0、Important1、Minor0。ActualText直接/命名属性被当纯图的Important确认；新增实际PDF/代理回归先失败，再支持可解码ActualText，结构树MCID未解析时不授予纯图许可；未知操作符误授OCR回归亦先失败后拒绝。修复后parser全包退出0；只有此一轮修复，没有第二次复核。
- 最终真实验证02:05:03：`python scripts/m1_scope_poc.py --mineru-python D:/mineru-venv/Scripts/python.exe --report ../docs/evidence/m1-preflight-2026-10-31-final.md`（extensions目录）退出0。1页/1文本页；上游收到flash/txt而非调用方auto/ocr+advanced；2scope共2正式job、真实热缓存命中；明确测试doc_id下middle.json、schema2.0/MinerU4.0.1；退出后Python受审计外部DNS/TCP尝试0、私有目录ONNX0，清理确认成功。
- Go完整命令`go test -mod=readonly ./... -count=1`：首轮退出1，仅既存Outbox TestRunRetriesReportsAndDrainsHealthyBacklog（calls=3 reports=2）；修复预检后最终相同命令十三包全部通过、退出0。旧不稳定性未修，不以绿色抹去首轮失败或扩展M0豁免为M1全量验收。
- 最终`go build -mod=readonly ./...`、`go vet -mod=readonly ./...`、`gofmt -l .`均退出0（格式无输出）。`python scripts/check_module_boundary.py`退出0，306 imports；`python -m unittest discover -s scripts -p '*_test.py' -v`退出0，21例、Windows SIGTERM一例skip。WSL/Linux CGO=1 `go test -mod=readonly -race ./parser -count=1`退出0；未声称全模块race通过。
- 范围：git diff --check退出0；internal/及根go.mod/go.sum无diff，BASELINE/Frozen与根依赖SHA256保持原值。未跑上游全量/前端/真实LLM、实际OCR/模型下载、原生上传→代理→索引联合E2E、权限/Doc自动绑定、产物SQL/崩溃/断电恢复或每库语料标定；M1总体不标完成。
- Ruling: 用户最新PDF规则优先于Frozen7.2升档 — 任何已确认文本页固定flash/txt，混合页复核，只有全纯图basic/ocr — 代价是复杂文本布局不升Standard/Advanced、混合扫描页不自动恢复。
- Ruling: 文本层按结构证据检查，不冒充完整Unicode/乱码或每库准确率；unsupported/不确定拒绝 — 代价是inline/部分Tagged等真实PDF需后续支持/复核，不能称全PDF兼容。
- Ruling: 原生未传doc_id，仅可信进程内绑定启用归档，缺ID拒绝 — 代价是生产原生身份及SQL恢复仍未接线，POC不证明原生权限。
- Final: Ruling: 复核暂不判定的同scope同file_id多doc_id，本阶段保留安全拒绝 — 防止错误复用或覆盖，不能未经用户允许扩展原生契约 — 代价是该重复内容多文档场景暂不支持，交M1-04D解决。可选归档/未挂载Host、完整Unicode/每库标定及M1验收也未由复核认定完成，按上述边界保留。

## 执行记录：M1 原生PDF薄接线（2026-10-31）

- 范围：用户明确批准三处原生生产文件及Host接收端。修改knowledge_process.go分派、mineru_converter.go可选请求级V1 client，新增parser_proxy.go与测试；原生解析结果消费、Markdown转换、分块/索引和调度算法未改。原有M1未提交改动保留；未提交/推送。BASELINE、Frozen及根go.mod/go.sum哈希保持原值。
- 传输：环境origin可指定宿主IP，客户端固定origin/path、禁redirect/环境proxy，所有上传/complete/job/poll/ZIP与后台取消都携带不可变tenant/KB/doc/version及Bearer；配置后任何错误不回退。Host单独配置后端凭据及显式scope，重复/缺失/伪造Header、错major/key/scope拒绝。每doc子scope自动绑定；同字节不同doc独立归档，原件冲突安全拒绝。
- RED→GREEN：原生薄客户端、Host接收端和配置先缺API编译失败，后通过；非PDF绕预检、源下载误报归档、尾随scope JSON先实测失败后修复；Markdown下划线转义核验先失败再增加完整句子规范化验证，未改原生文本。补401/503/不可达/跨origin、并发身份和脱离context取消测试。
- 一次独立复核：Critical0、Important1、Minor0。挂载parser继承Bridge5秒body与上游30秒bulk导致慢上传误拒绝，主任务确认。唯一修复轮次：真实分段5.2秒上传先HTTP400再204；独立metadata/bulk超时与取消回归先缺实现失败再通过；默认bulk/body1000秒，可用AGENTRAG_PARSER_BULK_TIMEOUT与核心WEKNORA_MINERU_TIMEOUT配套，M0仍5秒。修复后扩展十三包全绿；未派第二次复核。用户随后追加的真实模型脚本由主任务验证，未再独立评审。
- 原生Linux验证：Ubuntu Go1.26/GCC，CGO_ENABLED=1、GOWORK=off、sqlite_fts5、lite edition及protobuf兼容ldflags构建新二进制成功退出0，位置tmp/m1-native-build-83iqcjjt/WeKnora-lite（不覆盖用户原件）；最新完整docparser包测试退出0。Windows无CGO的旧原生问题未冒称解决；扩展Windows及Ubuntu均CGO_ENABLED=0 build退出0。
- 原生service完整包：两次退出1，当前DNS将example.com与api.e2b.app解析至受限198.18地址，引发URL/MCP/sandbox测试SSRF拒绝；错误摘要与命令见证据文档。未修改SSRF或上游测试，未将定向测试/构建的成功说成上游完整测试通过；未跑根全量/前端构建、生产负载或远端CI。
- 扩展：go test -mod=readonly ./... -count=1十三包退出0；build/vet退出0；gofmt -l无输出。Linux CGO=1 go test -mod=readonly -race ./parser ./host ./bridge -count=1退出0，未声称完整race。边界脚本306 imports退出0，GOMOD指向extensions、GOWORK空；Python25例Windows退出0/skip1，Ubuntu退出0/skip2（原M0生命周期因端口占用及Windows文件锁案例）。既存Outbox不稳定性未修，本批最后完整suite未复现。
- 原生上传实测：最终默认夹具模式退出0，实际核心/Host/Windows MinerU4.0.1；2原生分块中1条包含完整PDF正文，页数1、flash/txt、正式job1、三重身份一致、middle schema2.0，脚本私有DB清理确认。采用自有回环互操作中继，不修改WSL/防火墙/全局转发。最初端口占用、临时二进制缺失及Markdown核验失败均保留，不能反推前几次已通过。
- 真实模型：用户明确授权使用DeepSeek生成式问答和两个本地模型，并批准仅为8081/8082补--embeddings/--reranking重启。原服务能力接口先501；重启后实际向量2560维，重排返回正确排序。key仅进程环境/私有stdin和隔离DB、日志脱敏，不写仓库。--live-models通过原生API注册到新空间；最终上传单job，显式knowledge-search diagnostics.applied=true/outcome=ok；successful embedding4、rerank1、DeepSeek generation3，返回“两名审阅者”并引用该PDF。问答本身重排0次，独立检索API补验，不声称默认问答已自动重排。模型服务测试后保留运行。
- 失败证据：真实模式初次base_url缺/v1，测试中继拒绝/embeddings，导致整个原生任务重试及4次parse POST，随后归档冲突503；修正测试地址后正常流程单job。后两轮因默认问答未调用reranker被脚本判FAIL，最后用原生显式检索API分开验证后PASS。C-13记录该真实重试边界，不擅改原生调度/覆盖middle或宣称所有失败只解析一次。
- 完整脱敏终端输出、全部主要命令及退出状态汇总：docs/evidence/m1-native-integration-2026-10-31.md。Python受审计的MinerU外网尝试0、私有ONNX0，仅表示该文本夹具/进程审计；真实DeepSeek云端调用由测试授权并单独中继，不将此日志解读为全系统零外网。
- Ruling: WSL/Windows分离使用拥有的测试回环中继，核心生产只读配置origin、Host仍127.0.0.1 — 避免改全局网络或放宽监听 — 代价是本轮不证明用户的生产隧道可达。
- Final: Ruling: SQL/崩溃重启/128 scope释放属于04R/05后续 — 当前安全容量拒绝及未知结果拒绝保持 — 代价是有限试用批次及原生重试仍可能重复解析，不宣称可靠恢复。
- Final: Ruling: OCR/其他档位、Unicode质量和每库标定仍未交付 — 本批只验证真实文本PDF — 代价是不能宣布Frozen M1整体完成。
- Final: Ruling: Host信任已鉴权核心的身份Header，限定配置tenant/KB，不独立回查所有权 — 与授权薄补丁一致 — 代价是共享key持有者及所有权后续变更需单独治理。
- Final: Ruling: 已归档doc不同内容仍拒绝覆盖 — 不擅加修订状态机 — 代价是原doc重解析/修订需后续受控版本发布。
- Final: Ruling: 真实检索和生成通过只证明该合成语料的可用性 — 未以此宣称向量/FTS质量标定或全语料验收 — 代价是仍需独立生产语料与负载验证。
- Final: Ruling: 本轮不重审全部M0/预检器，也不重跑M0问答断网通网 — 保留既有验收与本轮有限回归区分 — 代价是完整M1联合门禁仍待完成。Deferred minors: none。

## 执行记录：M1持久恢复／SQL产物／标定工具（2026-10-31后续）

- 用户要求处理M1未完成项目，另确认“暂时没有”真实PDF/扫描件及人工期望标签。新增计划docs/superpowers/plans/2026-10-31-m1-recovery-calibration.md；所有原有工作保留，本轮未新增原生补丁、未提交/推送。
- 04R：物理验证hash+可信文档身份/有效策略/后端的正式任务去重；先FULL同步intent再POST，已知回执/权限持久恢复，未知结果不重发。130完整文档、12并发原生创建、两个独立SQLite写连接的12次claim唯一性、活跃job不驱逐，以及真实Host重启单job均通过。
- 05：003_parser.sql、ext_parser_artifacts原始BLOB及格式/schema/MinerU版本/正式任务与身份FK；v1/v2升级保留数据。文件发布后SQL登记，失败503，恢复核验原文件再补登记。子进程os.Exit绕过defer分别在intent、receipt和archive后退出，恢复测试通过；闭库拒绝发送、取消轮询后独立取消、旧归档无日志拒绝通过。
- 06：纯Go标定测量库/CLI及空manifest；实际读取PDF核hash，按库验证85/10/15与拒绝数，训练/验证文档族与重复内容泄漏拒绝。不是自动阈值拟合，不报告真实指标；空清单正确失败。
- RED→GREEN：恢复API/迁移v3与标定API先缺失失败后通过。一次独立复核Critical0/Important3/Minor0，单轮修复分别覆盖NORMAL路径改写、取消轮询毒化已知job/拒绝取消、旧归档缺快照被当新文档；各先复现失败后通过，随后完整suite。未二次复核。
- 最终命令：扩展build/test/vet均0，gofmt无输出，边界308 imports退出0；Python26例退出0/skip1；Ubuntu CGO=1完整go test -race ./... -count=1最后退出0。此前race两次失败均保留：新fixture初始化竞争已修；既有Outbox calls=3/reports=2未改，最后通过不等于解决其不稳定性。
- 07：真实WSL核心/生产Host/Windows MinerU4.0.1、全新隔离DB，--joint-m0最后退出0。原生上传→单job flash/txt→FS/SQL原字节/schema2.0/MinerU4.0.1/FK→分块通过；停Host核心关联拒绝/答案生成0，重启Host恢复同job且远端POST仍1；同凭证会话问答通网生成1且收到门卫。此轮模型是本地夹具，未冒称再次DeepSeek实测。
- 证据：docs/evidence/m1-recovery-calibration-2026-10-31.md，含完整最终E2E输出、命令及历次故障。根全量测试/前端/物理断电/真实标定未执行。只复用此前真实CGO核心二进制；本轮扩展Windows及Linux构建不需CGO。
- Ruling: 未知远端结果及旧归档无日志时拒绝，不推断job归属或自动补发 — 防止重复正式解析/覆盖原件 — 代价是需人工恢复，暂不承诺exactly-once。
- Ruling: 真实标定、图片/复杂预检及物理断电继续保持未验收，不以合成夹具替代 — 缺语料/资源及部署存储依据 — 代价是M1不能整体结项。Deferred minors: none。

## 执行记录：M1归档发布屏障与故障窗口（2026-10-31继续）

- 范围：用户要求继续M1；先推进05P无需真实语料的可实施部分。新增计划2026-10-31-m1-artifact-publication.md；仅修改extensions/parser/artifacts.go、新增两平台同步helper与两测试文件，更新文档。没有新增原生补丁、依赖或SQL迁移，既有改动保留，未提交/推送。
- 顺序：原有两个文件Sync后，非Windows额外Sync暂存目录，Rename整个目录，再Sync产物根。任一步错误均先于SQL登记/ZIP ACK返回；已有相同归档先核验字节，再Sync文档目录及根，补上上次失败屏障。Windows保留原行为，不能冒称等同Linux目录同步。
- RED→GREEN：新增屏障顺序/失败/重试测试先因缺少syncDirectory字段编译失败，补最小实现后通过。原生接口的stage/root注入失败返回503且SQL为0，修复后返回200且正式job始终1；测试未改变业务路由。
- 崩溃：直接退出子进程分别落在stage已同步、Rename后根未同步、根同步后SQL前、SQL提交后ACK前；检查前三窗口SQL0、最后窗口SQL1，恢复后同job/SQL1/文件原字节/FK，跨doc403，旧.pending数据保留。既有未知结果/旧归档无日志拒绝规则保持。
- 验证：Windows扩展build/test/vet退出0，gofmt无输出，边界308imports与独立go list检查0；Python26例0/skip1。Linux完整race命令本次退出1，仅既有Outbox calls=3 reports=2断言；parser等其他包通过，无新data-race报告，未改Outbox或重跑到绿掩盖失败。
- 存储实测：WSL /tmp实测为tmpfs，不能作为磁盘证据；额外将TMPDIR定在仓库tmp下自有隔离目录（/mnt/d实测v9fs），同样同步与退出窗口测试退出0，清理仅限该自有目录。v9fs调用成功不是底层设备断电证明。
- 真实联合E2E退出0：复用此前未变的WSL CGO核心，新构建Host及Windows MinerU4.0.1，单job flash/txt、SQL原字节/版本/FK、分块、Host重启恢复、M0断网生成0/通网生成1均通过。使用本地模型夹具，本轮没有再调用DeepSeek。
- 一次独立审查Critical0/Important0/Minor0，复核者定向测试及diff-check退出0；无修复轮次、无二次审查。完整命令和E2E终端输出见docs/evidence/m1-artifact-publication-2026-10-31.md。根全量/前端/物理断电未跑，M1整体未结项。
- Ruling: Windows保持原有文件Sync/rename，物理断电和上层目录创建继续待验 — 不以不可移植目录句柄刷新破坏现有行为或伪造保证 — 代价是Windows目录元数据/设备掉电持久性未承诺，M1-05P不能标成全部完成。Deferred minors: none。

## 新任务占位（待填充）

- ID／状态：待填充
- 期望结果：待填充（描述可观察的交付及验收条件）
- 依据：待填充（用户请求、架构章节或具体源码／问题证据）
- 何时重新审视：待填充（时间、前置里程碑或可观察触发条件）
- 验收证据／完成日期：实施后填写

## M2 内核任务（2026-10-31）

2026-11-01当前增量（不覆盖下方历史批次结论）：

| 任务／状态 | 期望结果与涉及路径 | 依据与验证 | 何时重新审视 |
|---|---|---|---|
| M2-SOURCE-GATE／已实现并验收指定链路 | RAG摘要、最终上下文、Agent search/read/list/schema/analysis及MCP文档读取服从active；`internal/extensionbridge/documents.go`和对应薄Hook。 | 用户漏洞修复授权；六包定向/race、真实上传→Observer active→日期扫描stale→同会话/已知ID→断Host E2E退出0；模型所有输入和重排输入均检查。 | 新工具、DTO、模型上下文或上游版本变化时。 |
| M2-UNKNOWN-SOURCE／M2安全拒绝已实施 | 历史/压缩/恢复、Wiki/图谱、页面快照、旧答案亲和标题、SQL/会话检索、通用操作和不透明外部MCP结果暂拒绝；保留存储。 | 用户明确批准；最早读取入口的负向测试、RAG/Agent同会话旧答案标记及独立复审。 | 有完整逐文档来源链、许可重新验证和撤销测试后；禁止仅移除拒绝恢复功能。 |
| M2-COPY-LINEAGE／**Blocked by Security/Infrastructure**（2026-11-16 用户决定） | 用户批准的同步来源账本及离线事务/许可决策位于`extensions/provenance/`、schema6；Host契约已挂载（`/provenance/copies/*` 实测 fail-closed），原生读取原语 `ResolveSourceCopy`/`CheckSourceCopy` 已实现但无调用点。 | 副本只能由 producer 提交产生，而 producer 依赖写沙箱；生产四张副本表全为 0。并发、故障、进程退出及完整扩展/race见`docs/evidence/copy-provenance-ledger-2026-11-01.md`。**因单机环境不宜暴露 Docker Socket 权限，且本地模型 Function Calling 能力不足，决定不接入沙箱。保留代码骨架与测试，门禁保持下线。** | 前置（沙箱 producer）已永久取消，除非部署形态改变。 |
| M2-STREAM-REVOKE／用户决定不做（2026-11-17） | 保持入口快照 + 最终拼接许可，不承诺生成中撤销。 | 设计文档明确无已验收 SLA；依赖完整来源集（副本链已 Blocked），且原生 ctx 取消会 flush 已缓冲文本无法撤回。用户决定维持现状，Frozen guidance fail-open 不变。 | 除非用户给出明确 SLA 并改变副本链决定，不再追踪。 |
| M2-BASELINE-CHECKS／本轮相关8包已通过 | 原49项环境/夹具失败已清除；追加4项换行/DNS/MCP治理期望兼容，保留业务/协议/RBAC断言。 | 最终完整8包命令退出0；WSL补齐venv，精确测试fixture不关闭生产保护；见`docs/evidence/m3-trusted-sources-2026-11-01.md`。 | OS/Python/DNS/原生协议变化或上游全仓发布验收前；不等于全仓Go测试通过。 |
| M2-FRONTEND-GATES／已完成（2026-11-01） | 清除8项前端测试环境基线失败；六个原测试与 `frontend/src/test-utils/posixShell{,.test}.ts`，业务断言保留。 | 完整2369项中2368通过/0失败/1既有skip；type-check/build退出0；三种损坏行为仍被原测试拒绝；独立34项复核通过，见 `docs/evidence/m2-frontend-gates-2026-11-01.md`。 | 操作系统、Git安装、换行策略、构建工具或对应业务行为变化时；原生后端全量门禁仍独立待排查。 |
| M2-LOCAL-DEPLOY／本机验收完成 | 已备份并安装候选Core，启动Core/worker Host；Windows访问端口18880，Bridge仍为WSL回环8090。 | C-26：Windows保留7991–8090，获准重启WSL后仍保留；调整Core端口与Host Core URL后，Windows UI/健康/原账号登录/知识库API均200。 | Windows保留范围、WSL网络、部署配置或重新编译时；不要硬删系统端口保留。 |

证据、冲突点及准确命令：`docs/design/M2-Governance-Leak-Closure-2026-11-01.md`。本增量不将M2整体、UI、生产云模型或MinerU联合验收标记完成。

| ID／状态 | 期望结果＋文件 | 依据／验证方法 | 何时重新审视 |
|---|---|---|---|
| M2-CORE／已交付（组件范围） | `extensions/lifecycle/{machine,rules,stale}.go`及测试、`store.go`同事务guard、`store/migrations/004_lifecycle_policy.sql`；标注日期驱动、每库规则、并发fence、不可变决策回执。 | 用户默认矩阵；五处SQL故障全回滚、真实子进程中途/提交后退出、24迁移及24标注并发各单赢家、ABA/跨scope/FK/幂等；详见M2设计及证据。 | 自动接线、有效期或分类体系变化时。 |
| M2-INGEST／已接线（公共API对账观察） | `extensions/ingest/lifecycle.go`适配持久Observer，Host worker启用；completed后pending→active/scheduled/stale，重复观察恢复未完成决策。 | 事务内重查最新完成观察；旧completed不能盖过failed，重复不增事件，业务决策故障后同观察可恢复；真实Host/SQLite跨进程通过，未伪造原生中间历史。 | 原生公开列表字段、事件身份或解析重试行为变化时；直接原生事件Hook仍后续。 |
| M2-TIMER／已接线（24h扫描） | `extensions/lifecycle/automation.go`及Host启动补扫/24h循环；pending/scheduled/active过期直接stale，scheduled到期可active。 | CAS/幂等事实保证重扫，scope限制；scheduled激活同事务要求最新completed，failed/processing/缺失拒绝；到期边界、启动catch-up和正常取消已测。 | 需要精确到秒/指定时区日历cron、扫描容量或解析来源变化时；默认最多24h迁移延迟。 |
| M2-REVIEW／已完成（本地告警范围，2026-10-31） | `extensions/review/`、schema5、Host显式分流/24h扫描、`cmd/review-alerts`只读CLI；review_due只告警不改状态。 | 重复/257页扫描、24并发检查与投递、日期往返、故障回滚、dead/人工重试、三类真实退出恢复、Host无标签调用；全扩展checks/Linux race通过，独立复核无问题。 | 外部渠道、UI/鉴权、扫描频率或通知负载变化时；本地日志至少一次，不承诺外部exactly-once。 |
| M2-CONFIG／已交付（2026-11-01） | `extensions/management/`、Host管理认证、原生JWT薄转发及配置UI；日期快照保留标签，规则正文/本库版本同事务读取。 | 真实8并发写单赢家；scope/凭证/只读/跨库拒绝；不支持的生效日期改动同CAS事务拒绝；默认规则不追溯。 | 状态矩阵、来源权限、批量编辑或管理API面向机器调用时。 |
| M2-UI-DATE／Baseline Limitation | 保留冻结矩阵：拒绝active未来effective_from，拒绝scheduled清空effective_from；不改变revision、状态，不复活失效态。 | 审查发现Timer缺少active→scheduled；新增扩展同写事务守卫及回归，防止保存成功却仍放行。 | 需要重新排期或重新生效时，先明确迁移矩阵和来源完整性规则。 |
| M2-SUPPLEMENT／T3已交付并验收（2026-11-01） | 同库显式父关系、schema9、版本绑定、Critical Edge/声明/audit原子提交、父失效/复核联动、原生JWT管理薄接口和详情UI已接入；见`docs/evidence/m2-supplements-2026-11-01.md`。 | 16并发1赢家、6 SQL故障点与进程崩溃/幂等、scope/CAS/环/共享祖先深度/并发改边拒绝；真实上传/RAG/Agent正反E2E、全扩展/race/8原生包/前端验证通过。真实组件的合成接口浏览器点击通过，完整原生App/真实用户库浏览器验收及生产替换未执行；M2仍待T4/T5。 | 完整run封存/副本门卫/持续撤销接入，或跨库、来源和业务矩阵变化时。 |

M2边界：本批没有新增原生补丁，没有接入active检索过滤，也没有完成Observer/定时/告警全链路。M1未验收项目保留；物理断电、生产负载、上游/前端全量检查和远端CI本批未验证。

## M2原生消费与策略接管（2026-10-31）

本轮用户明确授权原生薄补丁，补全过期规则并要求DB真实策略。M0默认透传记录保留为历史；当前Host probe对业务返回503，worker以FULL持久DB和显式tenant/KB配置接管。无生命周期事实也排除，部署需先对账；不回退透传或whole-KB。

新增extensions/lifecycle/automation.go、ingest/lifecycle.go、retrieval/policy.go及Host接线；原生新增internal/extensionbridge/response.go，client返回Decision，search_parallel在原合并结果处执行允许集/排除集过滤。RRF、检索算法、Agent、分块及原生DB未重构。

验收细分：Observer/每日扫描/DB策略/普通RAG消费已通过组件及真实Host/SQLite→原生PluginSearchParallel跨进程验证，底层源列表和检索结果为夹具。Lite新二进制CGO编译成功。未运行生产数据库迁移、真实上传/LLM问答、前端或全部Agent入口验收；M1缺口及M2配置UI/复核告警/补充通知权威血缘仍保留。

独立复核发现Important1：scheduled在failed/processing/缺失最新观察时会被Timer激活。三例先RED再修复，事务内要求completed；修复后全suite/race补证，不派二次复核。普通文档命中还必须位于返回允许集，避免原生目标范围较宽时混入未判定文档；WebSearch类型保留，排除优先。

后续待办：适配历史M0/M1完整上传/问答E2E的worker凭证与DB配置；当前新增extensions/scripts/m2-policy-e2e.sh专门验证本批跨模块策略链路。Agent直接读/旧handle/独立图谱/生成中停用、C-10标签null拒绝限制、whole-KB授权文档枚举不因本批接线消失。

## 检索缺陷：knowledge-chat 检索为空（2026-11-16 修复）

| 任务／状态 | 期望结果＋文件 | 依据 | 验证及何时重新审视 |
|---|---|---|---|
| BUG-KB-CHAT-EMPTY／已修复并生产验证 | 整库聊天在 `before_retrieve` 前枚举原生授权文档；`guardPromptResults` 把空 `KnowledgeIDs` 视为无文档级限制。文件：`internal/application/service/chat_pipeline/{search_parallel,governance}.go`。 | 用户报告 `hybrid-search` 返回 50 条而 `chunk_search_parallel` 返回 `search_nothing`，要求排查阈值、改写与原始召回。 | 实测原始召回 30 条、策略放行 64/75、合并 14、进入提示词 13，回答带原生 kb 引用。阈值与改写均非原因；`rerank_threshold` 未参与。证据见[`docs/evidence/knowledge-chat-search-nothing-2026-11-16.md`](docs/evidence/knowledge-chat-search-nothing-2026-11-16.md)。枚举上限 200，超限与标签范围继续 fail-closed。 |
## 全库纳管与接管窗口（2026-12-06）

依据用户 2026-12-06 指令：新增默认关闭的「纳管本租户全部有治理写权限的文档库」开关，Host 运行期轮询、去抖，范围变化才串行重绑并只重启 Host 子进程；补齐「建库后立即导入」的接管窗口；先在夹具与隔离环境验证再上日用 Windows Lite。本轮不修改 `internal/`，不提交、不推送。

| 任务／状态 | 期望结果＋文件 | 依据／验证 | 何时重新审视 |
|---|---|---|---|
| ALL-KB-TAKEOVER／已实现并实机通过 | `cmd/desktop/agentrag/host.go`、`core.go`、`scope_test.go`：`AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS=1` 时纳管本租户全部可治理（创建者或租户 owner/admin）文档库，默认关闭时沿用原白名单行为；`AGENTRAG_HOST_POLL_INTERVAL` 可调轮询间隔（默认 2s）。连续 2 次一致快照才动作；范围变化才串行重绑：签新密钥并原子持久化 → 停旧 Host → 换范围 → 撤销旧密钥 → 重启子进程；重绑失败：纯扩容只退避并保留旧范围与旧密钥；撤权或范围收缩则停旧子进程、撤销旧密钥并退避重试（`agentrag_scope_suspended`／`agentrag_scope_resumed`）；范围为空停子进程；查询失败不改不撤。新增报告码 `agentrag_scope_changed`（含 `elapsed_ms`/`host_down_ms`）、`agentrag_scope_rebind_failed`、`agentrag_scope_suspended`、`agentrag_scope_resumed`、`agentrag_scope_empty`、`agentrag_scope_query_failed`、`agentrag_parser_scopes_empty`。 | 门禁：`gofmt -l cmd/desktop/agentrag` 无输出，`go build -mod=readonly ./cmd/desktop/agentrag`、`go vet -mod=readonly ./cmd/desktop/agentrag`、`go test -mod=readonly ./cmd/desktop/agentrag/... -count=1` 均退出 0（18 例）。实机：0.04s 内连续建 3 个文档库只触发一次重绑（`elapsed_ms=2016`、`host_down_ms=11`）；FAQ 库触发重绑但不建治理目录（标签 0），3 个文档库各得 8 个 gov 标签；删 4 个夹具库后一次重绑（`host_down_ms=9`），列表只剩主库且主库 13 篇、附件缺标签 0。 | Core 建库通知、租户角色或 API Key 能力矩阵变化时；当前依赖 2s 轮询，接管延迟随轮询与去抖变化。 |
| TAKEOVER-WINDOW／已实机通过（时序相关） | `extensions/host/native_tags.go`、`extensions/host/application.go`、`extensions/taggov/attachment_backfill.go`、`extensions/weknora/attachment_ownership.go`、`extensions/parser/native.go`：纳管后按已确认归属幂等补 `gov:family:attachment`（只认 `metadata.is_attachment=true`、父文档在库内且身份字段合法；未确认只计数、不写不排队），失败写 `ext_attachment_tag_tasks` 待办并可在任务中心重试/忽略；解析范围为空改为 deny-all，不再导致 Host 启动失败。 | 实机 2026-12-06 20:35：建库后 0.02s 立即上传 `annex-04.docx`，4.17s 完成接管（`agentrag_scope_changed elapsed_ms=2015 host_down_ms=9`），文档 12.2s 解析 completed，主件 `gov:state:active`，其图片附件带 `gov:family:attachment` + `gov:state:active`，outbox 8 done、待办 0、mapping 8，未点手动重试；接管后再导入 6.0s 落齐。清理测试库期间出现一次 `reconciliation_failed code=upstream_http_error consecutive=1`（删除竞态），重绑后未再出现。 | 解析队列、附件抽取或轮询间隔变化时；首批导入是否落空取决于接管耗时与解析启动的相对顺序，本轮通过不构成时序保证。 |
| TAKEOVER-TIMING／受控时序已通过（2026-12-06） | `extensions/taggov/attachment_backfill.go`：补标成功后把纳管前遗留的 `ext_attachment_tag_tasks(pending)` 置 `applied`，任务中心不再残留待办。 | `tmp/takeover-timing.py` 受控时序：开关 0 时解析完成（12.1 s）并建立父件与图片附件归属，库内治理标签 0、mapping 0、outbox pending 2、待办 pending 1；开关 1 重启后 3.2 s 补齐 8 个治理标签、附件标签 1/1、父件 `gov:state:active` + 人工标签、outbox done 4、待办 applied 1、文档 ID 未变；再重启幂等（关系 4→4、重复 0、人工标签保留）。证据见 `docs/evidence/attachment-takeover-window-2026-12-06.md`。 | 补标范围、任务表结构或接管初始化顺序变化时。 |
| DEAUTH-SCOPE／夹具已覆盖（2026-12-06，失败即停） | `cmd/desktop/agentrag/host.go`（`narrowed`／`resumeNarrowed`）、`scope_test.go`：`TestDeauthorizedLibraryLeavesGovernedScope`、`TestDeauthorizationRebindFailureSuspendsOldHost`。现有 API Key 检查不按角色重判（`internal/middleware/api_key_gate.go:14-37`、`internal/router/rbac.go:568-580`），因此撤权或范围收缩且签新密钥失败时改为失败即停：停旧子进程、撤销旧密钥、报 `agentrag_scope_suspended`，退避重试重绑，成功报 `agentrag_scope_resumed` 并重启子进程；纯扩容失败仍保留旧子进程与旧密钥。 | 库仍存在但创建者转走 → 一次重绑后 `spec.ids` 保留该库，`tagScope`／`parserIDs` 与子进程环境移除它；签密钥失败 → `stop:1`＋`revoke:1`＋`agentrag_scope_suspended`，放开后 `create:2`＋`agentrag_scope_resumed`＋`start:2`，仍在授权内的库继续工作（解析范围保留）。实机撤权仍待第二账号。 | 角色判定（`mayGovern`）或 API Key 能力矩阵变化时。 |
| KEY-REVOKE-RETRY／已实现并夹具通过（2026-12-06） | `cmd/desktop/agentrag/state.go`、`core.go`、`host.go`、`scope_test.go`：旧密钥撤销失败时把 `{tenant_id, api_key_id}` 持久化到 `agentrag-desktop.json` 的 `pending_revoke_keys`（不存密钥明文），按轮询间隔指数退避重试（上限 30 s），桌面端重启后继续；只有 Core 确认撤销（2xx）或密钥已不存在（404）才清除记录。运行期在 `awaitChange` 的轮询 tick 与 `run` 的每轮快照后重试；范围收缩时旧 Host 不会被重新拉起。 | 定向测试 24 例全通过（`go test -mod=readonly ./cmd/desktop/agentrag/... -count=1`），新增 6 例覆盖删库触发暂停、白名单重启收缩、空范围撤销失败后重启恢复、子进程存活期间重试、收缩撤销失败后重启恢复、404 视为已撤销；`gofmt -l` 无输出，`go build`／`go vet` 退出 0；纯扩容可用性沿用 `TestRebindFailureKeepsChildAndOldKey`。证据见 [桌面端旧密钥撤销失败](docs/evidence/desktop-key-revoke-retry-2026-12-06.md)。 | 密钥撤销语义（404 判定）、轮询间隔或状态文件结构变化时。 |

未通过／未验证：

- 「撤权但库仍存在」的真实机用例未做：单 owner 账号无法自我降权，单用户 Lite 不适用，多人部署时补验。夹具已补两条（撤权后从治理／解析范围移除且密钥范围保留、撤权且签密钥失败时先停旧 Host 并撤销旧密钥再重试），另有删库收缩实测。
- Lite 独立检查（不需要第二账号）已通过（2026-12-06）：删库、缩小白名单、删到空范围后旧 Host 停止、旧密钥失效；撤销失败改为持久化待撤销密钥并在退避后重试，桌面端重启后继续，确认 2xx 或 404 才清除。证据见 [桌面端旧密钥撤销失败](docs/evidence/desktop-key-revoke-retry-2026-12-06.md)；`PENDING-KEY-REVOKE-RETRY` 关闭。
- 失败即停已于 2026-12-06 21:09 部署到日用机：候选 `LanRAG Desktop.exe`（456,754,046 B，sha256 `E80B178229640BB5A88B559F7DA77DE9818E9D4E4E222CCD27ED424E846F25A9`）经 `LanRAG Lite.exe` 启动器重启后安装哈希一致，Core `/health` 200、bridge `ok`、`/readyz` ready，`agentrag_mcp_ready` 已出现；旧版备份 `LanRAG Desktop.exe.bak-20261206-210905`；本地模型未启动（由用户自行启动）。实机撤权仍未验。
- 「原有人工标签保留」有两份证据：主库 10 个附件（`上门服务`／`公司业务` 与 `gov:family:attachment`、`gov:state:active` 共存）、受控时序测试库（人工标签 `manual-keep-*` 在接管后与 `gov:state:active` 共存，重启后仍在）。
- PENDING-PARSE-RECOVERY（待办，2026-12-06）：解析失败不会自动恢复——旧测试库 4 篇因本地 embedding 未启动而失败（`embedding: send request: Post "http://127.0.0.1:8081/v1/embeddings" ...`），模型恢复后仍为 `failed`。恢复服务后可以在原生知识库对原文档重解析，无需重传。Lite 工作台单篇入口已接入：同库原生失败状态经核对且有写权限时，确认后沿用原解析配置提交；不自动重跑。安装版与真实解析管线待验。
- 观察项：清理测试库期间出现过一次 `reconciliation_failed code=upstream_http_error consecutive=1`（删除竞态），重绑后未再出现；持续出现再单独定位。
- 未运行 `go test -race` 与真实 2s 节奏压测；未在干净 Windows/VM 上做首装与覆盖升级验收。

回滚点：

- 程序：`LanRAG Desktop.exe.bak-20261206-195201`（456,686,959 B，基线 `145a93dab`）、`extension-host.exe.bak-20261206-200725`（28,557,312 B）、`extension-host.exe.bak-20261206-204817`（28,612,608 B，最新）、`resources\web.bak-20261206-183510`，均在安装目录 `C:\Users\ybochuan\AppData\Local\Programs\LanRAG Lite`。
- 配置：`C:\Users\ybochuan\AppData\Local\LanRAG Lite\.env.lite.bak-20261206-163533`（407 B）；当前 `.env.lite` 含 `AGENTRAG_NATIVE_TAG_GOVERNANCE=1`、`AGENTRAG_NATIVE_TAG_KB_IDS=bf97d19f-1043-40c4-a74f-7b004e8c8f1b`、`AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS=1`。
- 数据：`C:\Users\ybochuan\AppData\Local\LanRAG Lite.bak-20261206-204817`（434 文件，93,099,028 B，最新）、`.bak-20261206-200725`（418 文件，82,568,063 B）。
- 关闭开关即回到白名单模式：把 `AGENTRAG_NATIVE_TAG_ALL_DOCUMENT_KBS` 改为 `0` 或删除该行，经 `LanRAG Lite.exe` 重启一次桌面端。

部署注意：把前端构建产物覆盖到安装目录 `resources\web` 后，必须重新向 `resources\web\config.js` 追加 `window.__RUNTIME_CONFIG__ = { ...window.__RUNTIME_CONFIG__, LANRAG_LITE_PRODUCT: true };`（等价于 `scripts/build-windows-lite.ps1` 的步骤），否则「模型进程管理」会退回需要本机访问令牌的浏览器模式。
