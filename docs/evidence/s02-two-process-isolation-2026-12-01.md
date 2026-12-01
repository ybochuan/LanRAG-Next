# S-02 真实两进程权限与模型输入隔离验收（2026-12-01）

## 背景

S-02 的剩余门槛是「真实两进程配本地模型夹具」：在真实 patched Core 与真实 worker Host 同时运行时，验证 active 来源进入检索与模型请求、stale 来源不进入问答或 Agent 模型请求，以及停 Host 后生成次数为 0。工具体系必须全程使用隔离数据库与本地模型夹具，不读写用户真实文档。

## 环境

- 执行环境：WSL2 Linux；工作目录 `/mnt/d/LanRAG-Next`。
- Core：patched Lite 二进制 `tmp/governance-WeKnora-lite-e3`，363,898,704 字节，SHA256 `4003d43c68dc9c40aff199c84dbb0b06f2befbfd3238bb8ee5f0b0cdbb0e0c8b`。
- Host：由 `extensions/cmd/extension-host` 以 `CGO_ENABLED=0`、`GOWORK=off` 从当前工作树构建；Host 以 `AGENTRAG_MODE=worker` 运行，`AGENTRAG_RECONCILE_INTERVAL=250ms`。
- 数据库：临时目录内的隔离 SQLite `core.db` 与 `ext.db`（`AGENTRAG_E2E_TMPDIR=/mnt/d/LanRAG-Next/tmp/s02-scratch`），不使用用户真实 profile。
- 模型夹具：脚本内置的本地 HTTP 模型服务，提供 KnowledgeQA、Embedding、Rerank 与 Agent 工具调用所需响应；不访问云模型。
- 测试账号、知识库、API key 均由脚本在隔离 Core 内新建，不写入用户凭据或真实业务数据。

## 方法

1. 启动真实 patched Core，等待 `/health`；通过 Core API 注册隔离账号、创建模型条目、知识库与只具 `retrieve/ingest/manage_kbs` 能力的 API key。
2. 启动真实 worker Host，注入上述 Core URL、API key、租户与知识库 ID；Host 使用独立扩展账本 `ext.db`。
3. 上传夹具文档，正文、描述与旧答案分别使用互不相同的随机 canary；同一会话先以 active 状态验证正文 canary 进入实际生成 prompt，再通过真实 startup sweep 将文档迁为 stale。
4. 同一会话/已知 ID 重放 RAG、空检索 fallback、Agent search/read/list，逐项检查所有模型请求与重排输入都不含正文、描述或旧答案 canary。
5. 停止 Host 后再次执行 RAG 与 Agent search，断言 `answer_generation_calls=0` 且 query-understanding 请求不含受控内容；RAG 路径同时检查 Core 私有日志中的原生 fail-closed Bridge 标记。
6. 所有输出写入 `tmp/s02-governance-e2e.log`；脚本退出码必须为 0。

执行的命令：

```
PATH=/usr/local/go/bin:$PATH \
CORE_BINARY=/mnt/d/LanRAG-Next/tmp/governance-WeKnora-lite-e3 \
AGENTRAG_GOVERNANCE_REPORT=/mnt/d/LanRAG-Next/tmp/s02-governance-e2e.log \
AGENTRAG_E2E_TMPDIR=/mnt/d/LanRAG-Next/tmp/s02-scratch \
python3 extensions/scripts/governance_e2e.py
```

## 结果

脚本共输出 20 行，退出码 0；`[RESULT] Governance leak E2E PASS; exit=0; local fixtures only, no cloud model claim`。逐项结果如下：

| 检查 | 结果 |
| --- | --- |
| `[SCOPE]` | 真实 patched Core + 真实 worker Host；隔离 SQLite；本地模型夹具；原用户文档未触碰 |
| `[RAG-ACTIVE]` | PASS：active 文档正文进入实际生成 prompt |
| `[PROVENANCE-RAG]` | PASS：原生身份与实际模型调用由真实 worker Host 持久化 |
| `[RAG-FALLBACK-ACTIVE]` | PASS：独立描述 canary 进入实际空检索 fallback prompt |
| `[AGENT-SEARCH-ACTIVE]` | PASS：真实工具运行，允许来源进入后续 prompt |
| `[AGENT-READ-ACTIVE]` | PASS：真实工具运行，允许来源进入后续 prompt |
| `[AGENT-LIST-ACTIVE]` | PASS：真实工具运行，允许来源进入后续 prompt |
| `[PROVENANCE-AGENT]` | PASS：实际原生执行已封存；真实字段与原生来源快照一致；未支持组合保持未归因；FK 检查干净 |
| `[LIFECYCLE]` | PASS：真实 startup sweep 按注解输入把 active 迁移为 stale |
| `[RAG-STALE]` | PASS：同一会话/已知 ID；任何模型请求均无正文、描述或旧答案 canary |
| `[RAG-FALLBACK-STALE]` | PASS：同一会话/已知 ID；任何模型请求均无正文、描述或旧答案 canary |
| `[AGENT-SEARCH-STALE]` | PASS：同一会话/已知 ID；任何模型请求均无正文、描述或旧答案 canary |
| `[AGENT-READ-STALE]` | PASS：同一会话/已知 ID；任何模型请求均无正文、描述或旧答案 canary |
| `[AGENT-LIST-STALE]` | PASS：同一会话/已知 ID；任何模型请求均无正文、描述或旧答案 canary |
| `[PROVENANCE-TERMINAL]` | PASS：完成的请求不留下未关闭的运行 |
| `[GOVERNANCE-LIST]` | PASS：已鉴权 Core API 将标题与状态转发给只读 join |
| `[AGENT-ARCHIVE]` | PASS：原生发现与 MCP 调用只交付已授权的 stale 摘要及警告 |
| `[RAG-OFFLINE]` | PASS：Host 不可用；`answer_generation_calls=0`；query-understanding 请求无受控来源内容 |
| `[AGENT-SEARCH-OFFLINE]` | PASS：Host 不可用；`answer_generation_calls=0`；query-understanding 请求无受控来源内容 |
| `[RESULT]` | PASS：Governance leak E2E；exit=0；仅本地夹具，无云模型声明 |

三项验收门槛对应关系：

- **active 来源进入检索**：`[RAG-ACTIVE]`、`[RAG-FALLBACK-ACTIVE]`、`[AGENT-SEARCH-ACTIVE]`、`[AGENT-READ-ACTIVE]`、`[AGENT-LIST-ACTIVE]` 均 PASS。
- **stale 来源未进入问答或 Agent 模型请求**：`[RAG-STALE]`、`[RAG-FALLBACK-STALE]`、`[AGENT-SEARCH-STALE]`、`[AGENT-READ-STALE]`、`[AGENT-LIST-STALE]` 均 PASS；脚本把 canary 检查扩展到全部捕获的 prompt 与重排输入，不只是最终答案。
- **停 Host 后生成次数为 0**：`[RAG-OFFLINE]` 与 `[AGENT-SEARCH-OFFLINE]` 均 PASS，且 RAG 路径同时验证原生 fail-closed Bridge 日志。

配套定向回归（同一工作树，WSL）：

```
PATH=/usr/local/go/bin:$PATH GOWORK=off go test -mod=readonly \
  ./retrieval ./provenance ./store ./taggov ./dependencies ./management -count=1
```

| 包 | 耗时 | 结果 |
| --- | --- | --- |
| `retrieval` | 1.927s | ok |
| `provenance` | 4.847s | ok |
| `store` | 5.285s | ok |
| `taggov` | 1.913s | ok |
| `dependencies` | 0.610s | ok |
| `management` | 2.610s | ok |

命令退出 0。该组测试覆盖 `policy_test.go`、`attachment_test.go`、`retrieval_scope_test.go`、`dependencies_test.go` 与 `read_test.go` 中的访客/拥有者/共享授权/API key、有效期、退休附件、证据失效、旧会话、人工标签 OR、跨库父件拒绝等边界。

## 证据文件

- `tmp/s02-governance-e2e.log`：20 行、2,084 字节、SHA256 `e81dad355c689201a51303dee2154db39d14bef47276b8018577316c372b895e`。
- Core 二进制：`tmp/governance-WeKnora-lite-e3`，363,898,704 字节，SHA256 `4003d43c68dc9c40aff199c84dbb0b06f2befbfd3238bb8ee5f0b0cdbb0e0c8b`。

## 限制

- 模型回复来自本地确定性夹具，只验证权限与模型输入边界，不评价真实模型的质量、时延或召回。
- 本轮 E2E 使用一个租户、一个知识库和一份夹具文档；角色/共享授权组合由上述定向单元测试覆盖，未在 runtime 逐一走完所有 persona。
- 本轮未运行 `-race`；并发正确性仍以各包现有测试和后续全量 race 为准。
- 使用 patched Core 二进制与工作树构建的 worker Host，不是安装版桌面进程；安装版监督器与运行时已在 M-01/R-01 单独复验。
