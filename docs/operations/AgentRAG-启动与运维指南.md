# AgentRAG 本机启动与运维指南

## 入口与范围

当前正式入口有三条：

- **Windows Lite 安装包**：桌面端随包启动 Core、Extension Host 和模型进程管理器。构建、安装、验收、数据目录与升级/回滚要求见 [Windows Lite 构建与运维](Windows-Lite-Desktop.md)。
- **可选 Docker 部署**：根目录 `docker-compose.yml`，`docker compose up -d` 拉起 `frontend`、`app`、`docreader` 等容器。外部解析服务的部署见 [Windows Lite 外部服务部署](Windows-Lite-外部服务部署.md)。
- **手工启动**：本文第 2 节起记录 Windows 侧解析与模型服务的手工命令、模型进程管理器的接口与诊断、健康检查、数据库与常见错误，用于排障、临时替换参数，以及没有安装包的机器。

旧的 WSL／Docker 双环境一键链已从本分支移出、仅在本机保留：`start.cmd`、`scripts/onekey.ps1`、`docker-compose.dev.yml`、`scripts/dev.sh`、`scripts/quick-dev.sh` 以及 `make dev-*` 目标。其历史验收证据仍保留在 `docs/evidence/`。仓库内的 `start-all.sh` 启动器与 `extensions/scripts/launcher_config.py` 仍在，供 `extensions/scripts/startup_e2e.py` 等隔离自测、停写备份与回滚流程使用，但不再是日常启动入口。

适用目录：Windows `D:\LanRAG-Next`，对应 WSL `/mnt/d/LanRAG-Next`。

## 1. 服务分工和端口

| 服务 | 运行位置 | 默认地址 | 用途 / 启动方式 |
|---|---|---|---|
| WeKnora Core | Windows 安装版或容器 | `http://127.0.0.1:8080`（本机历史配置为 18880） | 原生 UI/API、认证、分块、索引、问答；安装版由桌面端启动，Docker 部署为 `app` 容器 |
| Extension Host | 与 Core 相同的网络空间 | `http://127.0.0.1:8090` | 生命周期、检索策略、解析代理；安装版随桌面端启用，手工为 `go run ./cmd/extension-host` |
| MinerU 4.0.1 | Windows | `http://<Core 可达地址>:8000` | PDF 解析；手工启动见 2.1 |
| Embedding | Windows | `http://127.0.0.1:8081/v1` | 本地 Qwen3 向量服务；模型进程管理器或手工 `llama-server` |
| Reranker | Windows | `http://127.0.0.1:8082` | 本地 Qwen3 重排服务；同上 |
| docreader | Docker | `127.0.0.1:50051`（gRPC） | 复杂格式解析（docx/pdf/xlsx/pptx/图片等）；容器名 `WeKnora-docreader`，见 2.5 |
| 生成模型 | DeepSeek 云端 | `https://api.deepseek.com/v1` | 在原生模型管理中配置账户可用模型和 API Key |

Lite 使用 SQLite、内存任务/流管理器，不需要为这套本机配置额外启动 PostgreSQL、Redis、Neo4j。纯文本可由原生 Go 解析器处理；PDF 和向量检索分别需要对应的后端服务。

Host 必须与 Core 在同一网络空间。原生 Bridge 固定访问 `127.0.0.1:8090`，不能把 Host 放在另一台机器或隔离网络里再期待它们共享回环地址。Host 始终只绑定 IPv4 回环。Docker 部署时 `app` 与 Host 需在同一容器网络内，端口仍只发布到回环。

## 2. Windows 侧解析与模型服务

安装版由桌面端和模型进程管理器负责拉起与检测；下面的手工命令用于排障、临时替换参数，或在没有安装包的机器上复现同一套服务。手工启动时要注意：supervisor 必须跑在 Windows 侧，模型地址要与 Core 实际可达的地址一致。

### 2.1 MinerU

手工启动等价于在 **Windows PowerShell** 执行：

```powershell
& 'D:\mineru-venv\Scripts\mineru-api.exe' --host 127.0.0.1 --port 8000
```

先检查 Windows 本地服务：

```powershell
curl.exe --fail http://127.0.0.1:8000/v1/health
```

Core 不在同一台 Windows 上（例如 Docker 部署）时，需要把 MinerU 的 `--host` 改成 Core 可达的地址，或在该地址上做受限转发，并相应配置 `MINERU_ENDPOINT`；不要在不可信网络上直接使用 `0.0.0.0`。这不涉及改变 Host 的 `127.0.0.1:8090` 绑定。

MinerU 后端如配置了鉴权，通过 `AGENTRAG_PARSER_UPSTREAM_KEY` 提供密钥。Host 与 Core 的代理共享密钥是另一项 `AGENTRAG_PARSER_PROXY_KEY`，由部署方生成并保存，二者不要混用。

### 2.2 Qwen3 Embedding

模型进程管理器会拉起它并校验真实输出维度（见 2.6）。手工启动等价于在 Windows PowerShell：

```powershell
& 'D:\LanRAG-Next\data\bin\llama-server.exe' `
  --model 'D:\LanRAG-Next\data\models\Qwen3-Embedding-4B-Q6_K.gguf' `
  -a Qwen3-Embedding-4B-Q6_K `
  --host 127.0.0.1 --port 8081 --embeddings
```

原生模型类型选择 Embedding，接口使用 OpenAI 兼容格式，base URL 为 `http://<Core 可达地址>:8081/v1`。本项目此前测试的输出维度为 **2560**；模型文件或服务参数改变后，应重新核对实际 `/v1/embeddings` 输出，不能只改知识库里的维度数字。

### 2.3 Qwen3 Reranker

手工启动等价于在 Windows PowerShell：

```powershell
& 'D:\LanRAG-Next\data\bin\llama-server.exe' `
  --model 'D:\LanRAG-Next\data\models\qwen3-reranker-0.6b-q8_0.gguf' `
  -a qwen3-reranker-0.6b-q8_0 `
  --host 127.0.0.1 --port 8082 --reranking
```

原生模型类型选择 Rerank，base URL 为 `http://<Core 可达地址>:8082`。打开模型健康接口只证明 HTTP 服务可达；必须启用 `--embeddings` / `--reranking` 才能提供所需能力。重排模型也需要在原生检索配置中启用。

### 2.4 DeepSeek 生成模型

在原生模型管理中配置 KnowledgeQA / 生成模型，使用 OpenAI 兼容接口，base URL `https://api.deepseek.com/v1`；模型名使用该账户实际可用的标识。API Key 仅在私有配置/原生模型设置中输入，不写进本指引、启动脚本或终端日志。该 Key 与 Host 调用 WeKnora 的机器 API Key 无关。

### 2.5 docreader（Docker）与前端开发服务

TXT 等内置 Go 解析，以及已接线的 PDF→Host→MinerU 路径，不需要额外 docreader。原生其他解析引擎/格式若配置为 docreader，则需要可达的 gRPC 后端。仓库 Compose 中的 docreader 默认只向容器网络 `expose` 50051，不向宿主发布端口；直接 `docker compose up -d docreader` 不能保证宿主上或 Windows Lite 的 Core 可访问，也不能直接使用只有 Compose 内可解析的 `docreader:50051`。

`docker-compose.docreader-host.yml` 正是为此准备的 override，Windows Lite 外部服务部署与手工启动都用它：

```bash
docker compose -f docker-compose.yml -f docker-compose.docreader-host.yml up -d --wait --no-build docreader
```

它把 50051 发布到 `127.0.0.1:50051`，镜像可用 `AGENTRAG_DOCREADER_IMAGE` 固定（默认 `wechatopenai/weknora-docreader:latest`）。

Core 侧需要两个环境变量：

```
DOCREADER_ADDR=127.0.0.1:50051
DOCREADER_TRANSPORT=grpc
```

地址在 Core 启动时读入：容器没起来时不要写这两个值（原生设置页因此显示「未连接」，而不是假装连上后让每次上传都失败）；容器起来后再启动一次 Core 才会生效。地址生效后，原生「解析引擎」页会显示 `已连接 gRPC`，并列出远端引擎。

选引擎：进入知识库设置 → 解析引擎，选择 DocReader 提供的引擎（本机 v0.8.0 镜像实测提供 `builtin`/`markitdown`/`opendataloader`）。`builtin` 覆盖 docx/doc/pdf/md/xlsx/pptx/epub/html/图片/音频等 21 类。**引擎是每个知识库的配置，改完只影响之后入库的文档。**

本机 2026-11-05 实测：`docreader:v0.8.0`（华为 SWR 镜像）与 v0.9.0 Core 的 gRPC 协议兼容——`ListEngines` 返回三个引擎且全部 `available=true`；容器 healthy，`127.0.0.1:50051` 从宿主可达。

拉不到 Docker Hub 时（本机就是这种网络）：先确认本地已有镜像，再用 `AGENTRAG_DOCREADER_IMAGE` 固定，例如

```bash
AGENTRAG_DOCREADER_IMAGE='swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/wechatopenai/weknora-docreader:v0.8.0' \
  docker compose -f docker-compose.yml -f docker-compose.docreader-host.yml up -d --wait --no-build docreader
```

没有 Docker 的机器直接跳过这一项，Core/Host 不受影响：纯文本与内置解析仍可用，只是复杂格式无法解析。

开发前端时在单独终端运行：

```bash
cd D:/LanRAG-Next/frontend
npm run dev
```

默认开发端口为 5173；依赖尚未安装时才先执行 `npm ci --no-audit --no-fund`。Core 和 Host 仍须单独运行。开发服务不会自动更新根目录 `web/`；正式前端构建与嵌入按 Windows Lite 文档执行。

### 2.6 模型进程管理器（model-supervisor）

2.2 与 2.3 也可以交给 `model-supervisor` 托管：它负责拉起 `llama-server.exe`、挂 Job Object 防孤儿、按需探活并给出**两侧可达性**结论。它不参与任何治理决策，故障不影响 fail-closed 判定。

**它必须运行在 Windows 侧**：`data/bin/llama-server.exe` 是 Windows 程序，孤儿清理也依赖 Windows Job Object。在 WSL 里运行 supervisor 会通过 WSL 互操作把 `/mnt/d/...` 路径原样交给 Windows 子进程，llama-server 只能报 `failed to open GGUF file (No such file or directory)`——看起来像模型缺失，其实模型一直在。现在 supervisor 会直接拒绝这种跨 OS 启动并提示改到 Windows 侧，不再让它以「加载模型失败」的形式出现。

安装版不需要手工启动：桌面端在打开窗口时启动管理器，窗口通过内部代理访问，用户无需输入访问令牌（见 [Windows Lite 构建与运维](Windows-Lite-Desktop.md)）。下面的命令只在单独调试或首次编译时使用。

构建 Windows 二进制（纯 Go，不需要 CGO；可在任意带 Go 的环境交叉编译）：

```bash
cd /d/LanRAG-Next/extensions
GOOS=windows GOARCH=amd64 go build -mod=readonly -o ../data/bin/model-supervisor.exe ./cmd/model-supervisor
```

在 **Windows PowerShell** 里手工启动（不要用 WSL bash 起它）。令牌自行生成，只放在环境变量里，不要写进命令行历史：

```powershell
cd D:\LanRAG-Next
$env:MODEL_SUPERVISOR_TOKEN = '<至少 32 字节的随机值>'
.\data\bin\model-supervisor.exe
```

| 变量 | 默认 | 说明 |
|---|---|---|
| `MODEL_SUPERVISOR_ADDR` | `127.0.0.1:8092` | 只允许回环，非回环地址直接拒绝启动 |
| `MODEL_SUPERVISOR_TOKEN` | 无 | 必填；缺失则拒绝启动，`/healthz` 之外全部要鉴权 |
| `MODEL_SUPERVISOR_BIN_DIR` | `data/bin` | `llama-server.exe` 与 DLL |
| `MODEL_SUPERVISOR_MODEL_DIR` | `data/models` | `.gguf` |
| `MODEL_SUPERVISOR_STATE` | `data/model-supervisor-state.json` | 已配置实例快照 |
| `MODEL_SUPERVISOR_WSL_DISTRO` | `Ubuntu` | 仅旧 WSL 双环境需要跨 OS 探测时使用；Windows 安装版用本机回环探测，不需要设置 |
| `MODEL_SUPERVISOR_LLAMA_API_KEY` | 空 | 传给 `llama-server --api-key`；为空则该端口对任何本机进程开放 |
| `MODEL_SUPERVISOR_ALLOWED_ORIGINS` | `http://127.0.0.1:18880,http://localhost:18880` | 控制台页面的跨源允许列表；逗号分隔，只接受 `http(s)://host[:port]`，不接受通配与路径。留空即关闭 CORS（无头部署的安全默认） |

鉴权头用 `X-API-Key` 或 `Authorization: Bearer` 均可，并需带 `X-AgentRAG-Model-Supervisor-Version: 1`（不匹配返回 400）。

**控制台页面**：安装版从侧栏「模型进程管理」直接打开自建页面，无需令牌。手工启动 supervisor 并用浏览器直连时，页面会先要一次访问令牌——它和 Core 的登录态是两套，填 `MODEL_SUPERVISOR_TOKEN` 的值；浏览器把它存在 localStorage，输一次长期有效。supervisor 换了令牌重启后旧令牌会失效：页面收到 401 时自动清掉浏览器里那个失效值并重新显示输入框，右上角「令牌」按钮也可以随时更换。卡片上的「可达性」是每次刷新时**现调** `GET /extensions/models/{id}/probe` 得到的，不是启动时的快照；`loopback` 表示 Core 与浏览器两侧都能连上该地址。显存读数来自 `nvidia-smi`，取不到时显示 `unverified` 并说明容量检查已跳过。

```bash
H='-H Content-Type:application/json -H X-API-Key:'"$MODEL_SUPERVISOR_TOKEN"
# 拉起 embedding（默认端口 8081，与 Core 现有 base_url 一致）
curl.exe -s $H -X POST -d '{"id":"embedding","model":"Qwen3-Embedding-4B-Q6_K.gguf","task_type":"embedding","port":8081}' http://127.0.0.1:8092/extensions/models/start
# 看它到底从哪一侧可达、真实向量维度
curl.exe -s -H "X-API-Key: $MODEL_SUPERVISOR_TOKEN" http://127.0.0.1:8092/extensions/models/probe
# 显存不够时的 428 会带估算值；确认无碍再 force
curl.exe -s $H -X POST -d '{"id":"embedding","model":"Qwen3-Embedding-4B-Q6_K.gguf","task_type":"embedding","port":8081,"force":true}' http://127.0.0.1:8092/extensions/models/start
curl.exe -s $H -X POST -d '{"id":"embedding"}' http://127.0.0.1:8092/extensions/models/stop
```

判据：`/extensions/models/probe` 返回 `reachability: "loopback"` 与 `embedding_dim: 2560` 才算真正可用；`unverified` 说明探测没跑成，此时地址只在 Windows 侧有效。

`use_gpu` 不写就是**开启** GPU（`-ngl 99`）；要强制 CPU 才写 `"use_gpu": false`。这一点不能反：默认 CPU 会让服务照样 200、照样出向量，只是慢一个数量级，而容量防呆查的还是显存。
显存防呆只对**开启 GPU** 的实例生效：`use_gpu: false` 的实例不碰显卡，不会被 428 拦下。

**退出即清理**：supervisor 被强杀时，Job Object 会连带结束它拉起的 `llama-server.exe`（已实测）。所以不要再让 supervisor 与手工启动的实例共用同一端口。

### 2.7 三种任务类型与模型目录

supervisor 托管三类任务。默认端口与 Core 数据库里已存的地址对齐，不要随意改：

| 任务 `task_type` | llama-server 开关 | 默认端口 | 探测路径 |
|---|---|---|---|
| `embedding` | `--embedding` | 8081 | `/v1/embeddings` |
| `rerank` | `--rerank` | 8082 | `/v1/rerank` |
| `chat` | **不带**模式开关（llama-server 默认模式） | 8083 | `/v1/chat/completions` |

`chat` 会自动追加 `--jinja`，让 llama-server 使用 GGUF 自带的对话模板；去掉它会退回 llama.cpp 内置默认模板，角色与工具调用格式可能被静默改写。注意 `chat` 不传模式开关：给 llama-server 传它不认识的 flag，进程会在启动阶段直接退出。

```bash
# 列出 data/models/ 下可用的 .gguf（控制台的下拉框读的就是这个）
curl.exe -s -H "X-API-Key: $MODEL_SUPERVISOR_TOKEN" http://127.0.0.1:8092/extensions/models/catalog
# 起一个 CPU 上的对话实例（不占显存，速度慢）
curl.exe -s $H -X POST -d '{"id":"chat","model":"Qwen3.5-9B-Q4_K_M-imatrix.gguf","task_type":"chat","port":8083,"use_gpu":false}' http://127.0.0.1:8092/extensions/models/start
# 单实例探测：控制台卡片每次刷新都调这个，不看 /list 里的陈旧 reachability
curl.exe -s -H "X-API-Key: $MODEL_SUPERVISOR_TOKEN" http://127.0.0.1:8092/extensions/models/chat/probe
# 停止要带 body；POST /extensions/models/chat/stop 是 404
curl.exe -s $H -X POST -d '{"id":"chat"}' http://127.0.0.1:8092/extensions/models/stop
```

`chat` 在 CPU 上仅 prompt 处理就可能超过 2 秒，所以它的探测超时是 45 秒，其余任务 3 秒。全集探测 `/extensions/models/probe` 与单实例探测 `/extensions/models/{id}/probe` 用同一套判定：`unverified` 只表示"探测没跑成"，不代表服务坏了，但**绝不能**把 `unverified` 的地址填进 Core 的模型配置。

模型目录不存在**不是错误**：`/catalog` 会返回空列表加一条 `note`，新装机器本来就可能没有模型文件。`binary_ready: false` 才说明 `data/bin/` 里缺 `llama-server.exe`，这种情况下任何 `start` 都会失败。

**GPU 层数（`gpu_layers`）**：直接对应 llama-server 的 `-ngl`，决定有多少层模型放进显存。

| 取值 | 含义 | 实际命令行 |
|---|---|---|
| 省略 | 全部卸载（默认） | `-ngl 99` |
| `"gpu_layers": N` | 部分卸载，其余层留在内存 | `-ngl N` |
| `"use_gpu": false` | 纯 CPU | `-ngl 0` |

显存装不下整个模型时用部分卸载：比纯 CPU 快，又不必换更小的量化。显存够就省略。`use_gpu` 只是它的简化开关，两者同时写会互相矛盾——`use_gpu:false` 配 `gpu_layers > 0` 会被直接拒绝（`invalid gpu_layers: conflicts with use_gpu:false`），避免 `-ngl` 的取值取决于字段求值顺序。

`-ngl` 属于受保护参数，写在 `extra_args` 里会被拒绝：这类参数必须走结构化字段，否则表单显示的和实际生效的会不一致。`/list` 回传的 `gpu_layers` 是**解析后**的真实值（99 / N / 0），不是原始输入。

### 2.8 运行期行为与故障诊断

**受保护参数**：管理器代为设置的参数一律不允许从 `extra_args` 再写一遍，包括 `--host`、`--port`、`--model`、`--alias`、`--api-key(-file)`、`--embedding(s)`、`--rerank(ing)`、`--jinja`、`--no-webui/--no-ui`、`-c/--ctx-size`、`-t/--threads`、`-ngl/--gpu-layers/--n-gpu-layers`。命中即 `400 invalid_request`（`extra_args must not set a supervisor-owned flag`）。规则是「我们代管的全部参数都受保护」，不是「记几个算几个」。

**端口冲突在启动前拦下**：`POST /extensions/models/start` 先做一次 `127.0.0.1:<port>` 绑定探测，端口被占直接 `409`（`{"code":"port_in_use"}`），不会先返回 `202` 再变成 `failed`。探测与真正监听之间仍有时间窗（TOCTOU），但把「换个端口重来」这件事提前到了提交时，实例也不会以半成品状态残留在列表里。

**启动失败要看得到原因**：进程退出后 `last_error` 会附上 stderr 的最后三行（每行截断到 400 字符），例如：

```
process exited with code 3: llama_model_load: error loading model: failed to load model | llama_init_from_gpt_params: failed to load model
```

只有退出码时无从下手——模型文件损坏、显存不足、参数拼错都在 stderr 里。控制台卡片会直接显示这一行。

**`/list` 里的健康是测量值，不是猜测**：`endpoint` 只给地址（`http://127.0.0.1:<port>/v1`），可达性在 `health` 里，带 `checked_at` 时间戳。后台每 30 秒巡检一次所有 `running` 实例，写入 `health`；实例还没被测量过时该字段**不存在**，而不是填一个 `unverified` 冒充结论。巡检只汇报健康，不改变实例状态——进程活着就是 `running`，能不能服务由 `health` 说。间隔用 `MODEL_SUPERVISOR_SWEEP_INTERVAL` 调整（默认 `30s`，`0` 关闭）。

**探测超时按任务区分**：

| 任务 | 预算 | 理由 |
|---|---|---|
| chat | 45s | CPU 上 prompt 处理就要数秒 |
| embedding | 20s | 首次请求要付一次图编译/预热成本 |
| rerank | 3s | 正常毫秒级，超时即视为卡死 |

embedding 的 20s 是实测出来的：本机模型加载完成后第一次 `/v1/embeddings` 用 **12.3s**，第二次 **5.0s**，第三次 **0.10s**。原先统一 3s 会把一个已经加载好的健康服务报成不可达——**冷启动慢不等于服务坏了**。

## 3. 健康检查和日志

逐项探针：

```bash
curl --fail http://127.0.0.1:8090/bridge/healthz
curl --fail http://127.0.0.1:8090/health
curl --fail http://127.0.0.1:8090/readyz
curl --fail http://127.0.0.1:8080/health      # Core 端口按实际部署填写，本机历史配置为 18880
curl --fail http://127.0.0.1:8092/healthz     # 模型 supervisor
```

`MinerU/embedding/rerank` 必须从 **Core 所在的网络位置**探测，那才等于 Core 实际使用的路径；在 Windows 上能打开不代表容器或另一侧能打开。

| 探针 | 成功含义 |
|---|---|
| `/bridge/healthz`、`/healthz` | Host HTTP 存活，返回 `status=ok`；不证明业务就绪 |
| Host `/health`、`/readyz` | worker 本地数据库、服务和首次扫描已初始化，返回 `status=ready, scope=local` |
| Core `/health` | 原生 HTTP 服务已响应；不证明模型、解析、权限或 RAG 已成功 |

probe 模式没有业务数据库，就绪返回 503，`before_retrieve` 同样 503。当前 worker 使用真实持久策略，只有 active 文档可进入原生检索；未知、stale、archived、superseded、failed 等状态排除。其他尚未接入的业务 Hook 仍可能返回 503。

日志：安装版的 `core.log`、`extension-host.log` 位于用户数据目录 `%LOCALAPPDATA%\LanRAG Lite`；Docker 部署用 `docker compose logs <服务>`；旧 WSL 启动器运行目录下的 `host.log`、`core.log` 仍可用于历史排障。Core 日志可能含用户问题/文档元数据，分享前脱敏。`private.env`、私有 JSON 和旧脚本备份不能作为公开诊断日志。

## 4. 数据库与数据恢复

### 数据库操作

**两个库必须分离：** `weknora.db` 保存原生业务，`agentrag_ext.db` 保存扩展事实。当前源库曾手动混入扩展表，旧表保留；Host 不会继续接管混合库，也不会从中自动搬运生命周期事实。Windows 安装版默认使用用户数据目录下的 `weknora.db`（合库后为 `shared-storage\weknora.db`），见 [Windows Lite 构建与运维](Windows-Lite-Desktop.md)。旧 WSL 双环境部署把两库放在 `$HOME/.local/share/agentrag/`，由 `data/agentrag-launcher.json` 的 `DB_PATH`/`AGENTRAG_EXT_DB` 指向。

新建独立扩展库后，Observer 通过官方 API 对账已完成文档，按日期初始化状态；无法凭此恢复旧库中未迁移的治理决定或中间历史。如混合库已存在必须保留的治理事实，应先专项审核，不可把新库当作历史迁移完成。

独立扩展库如果手动执行过发布的 SQL、但缺少 `ext_schema_migrations`：迁移器只在 DDL 与某个完整已知迁移前缀严格一致、外键检查通过时，同事务补齐历史并继续升级。已存在但结构不一致、部分 SQL 执行失败、未知扩展表等情况会拒绝自动认领；不会简单跳过 `already exists`。

不要手动删除迁移记录，不要对原生库执行 reset，不要在运行中移动 `.db` 或单独删除 `-wal` / `-shm`。

若仅需另建一个本地测试扩展库，并且明确接受不加载旧扩展事实，把 `AGENTRAG_EXT_DB` 指向新的文件名即可（`extensions/README.md` 列出的 worker 变量仍须齐备）；这只是新建测试库，不是数据修复或迁移，对真实治理状态不使用该方法替代恢复。

SQLite 接受相对路径，Host 会规范化绝对路径。历史实测（2026-11-07，同一 190MB 原生库）：`/mnt/d` 9p 挂载下简单 SQL 约 200–700ms、知识库列表约 4.0s；迁到 WSL ext4 后知识库列表 P50=4.2ms、文档列表 P50=9.2ms、Host Overview P50=7.8ms。迁移必须停机、用 SQLite backup API 做一致备份，核对 `PRAGMA integrity_check`、`foreign_key_check` 和关键表计数后再改配置，原库保留不得删除。扩展仍使用 WAL、`busy_timeout=5000`、单写者；挂载模式、其他工具或跨系统同时写入仍可能引发锁问题。不要让 Windows SQLite 工具与运行中的 Host 同时写同一个扩展库。

### 备份与恢复

停写后按 SQLite backup API 分别备份原生库与扩展库，检查 `PRAGMA integrity_check`（扩展库再加 `foreign_key_check`），并成套保存原件与附件目录、旧产物和私有配置。恢复时用同一恢复点的整套材料，先起 Host 再起 Core；数据库快照不包含原件，禁止用真实文档演练删除。完整流程与回滚判据见 [REL-04 发布与回滚](REL-04-发布与回滚.md)。

### 初始化后发布

在发布提交上用 `scripts/build-agentrag-release.sh <输出目录> HEAD` 生成 Linux 侧 Core、Host 与网页候选（脚本读取指定提交的快照，输出目录须尚不存在），再执行 `sha256sum -c SHA256SUMS`。Windows 候选按 [Windows Lite 构建与运维](Windows-Lite-Desktop.md) 用 `scripts/build-windows-lite.ps1` 构建；两者不要混用同一份产物。

清空全部知识库后按 Windows Lite 文档的首次运行流程重新建库；若保留了其他活动知识库，已配置的旧 ID 必须显式改为希望启用的范围。

## 5. 常见错误

| 现象 | 处理 |
|---|---|
| 浏览器 API 报 `401 missing authentication` | 原生仍需 JWT 或机器 API Key；`WEKNORA_TENANT_ENABLE_RBAC=false` 不关闭认证。页面登录后使用；脚本只为 Host 获取机器凭证，不替浏览器保存登录态 |
| `/auth/auto-setup` 返回 401 | 该能力由桌面宿主注入私有 token，普通 `cmd/server` Lite 不会自动注入。使用官方登录/API Key 流程，不硬造桌面 token |
| `native/mixed database refused` | 检查 `AGENTRAG_EXT_DB`；使用独立扩展库，保留原生库 |
| `untracked schema ... differs` | 已有 DDL 无法严格匹配迁移，拒绝自动认领；保留库和日志再核对，不删表硬凑 |
| `SQLite is busy` | 停止其他写者，确认进程退出，再重试；持续失败时评估 Linux 文件系统路径 |
| Host 存活、就绪 503 | 可能是 probe 模式，或初始化未完成；检查 worker 配置和 Host 日志 |
| `reconciliation_waiting_for_core` | 正常启动等待状态：Host 已启动而 Core 尚未就绪；Host 会保持运行并按 5→10→20→40→60 秒退避重试，不需要人工处理 |
| `reconciliation_failed` | Core 已通过 readiness 后实际扫描/对账失败；查看机器凭证、KB 范围、Core 状态和错误码，持续出现需处理 |
| `[Bridge] before_retrieve failed, blocking search to prevent policy bypass` | 正常 fail-closed 证据；检查与 Core 同网络空间的 Host 就绪、8090 监听和响应协议，不能绕过门卫 |
| 文档解析完成但暂时搜不到 | Observer 周期对账后才有生命周期记录；未知文档仍被排除 |
| 文档 stale 后仍有普通生成回复 | 原生允许无知识结果的生成回退；验收检查过期引用和实际模型上下文，不把“调用 LLM”直接认定为检索泄漏 |
| 原生模型新增/调用失败 | 从 Core 所在位置检查 URL、服务监听、能力参数、维度；SSRF 开关不解决网络不可达 |
| PDF 长时间等待/下载 OCR 模型 | 先查预检/路由和 MinerU 实际档位；文本层 PDF 应走 txt/flash，扫描件才允许需要 OCR 的档位 |
| 标签投影重试 | C-10 Baseline Limitation：原生标签未知时安全拒绝替换；生命周期 truth 不因此回滚，不能为同步误删用户标签 |
| 模型控制台报 `missing or invalid credential` | 浏览器存的令牌与当前 supervisor 不一致。页面收到 401 会自动清空并要求重填；手工启动时填当前 `MODEL_SUPERVISOR_TOKEN`，安装版由桌面代理认证、无需令牌 |
| `runtime ... is a Windows executable but this supervisor is a linux build` | supervisor 跑在 WSL 里了。按 2.6 在 Windows 侧运行 |
| 解析引擎页显示「未连接 gRPC」 | docreader 容器没起，或 Core 启动时 `DOCREADER_ADDR` 为空。`docker ps --filter name=WeKnora-docreader` 看容器；容器起来后需要重启一次 Core 地址才生效 |
| 端口占用：`Port 8080/8090 already in use` | 已有实例占着端口。确认是旧实例后从其管理入口停止，不要直接杀未知进程 |

## 6. 自动化自测与当前证据

### M2 来源治理增量（2026-11-01）

指定链路自动验证（真实 Core/Host/上传/索引，模型为本地输入捕获夹具）：

```bash
unshare -Urn bash -lc 'ip link set lo up; export PATH=/usr/local/go/bin:$PATH; cd /mnt/d/LanRAG-Next && python3 extensions/scripts/governance_e2e.py'
```

需要 Linux 网络命名空间，8090 须空闲；脚本自身只运行隔离服务，不停用户实例。普通 RAG 的摘要/描述、Agent search/read/list 等现在需要 Host 当前 active 许可。M2 暂时关闭历史重放/暂停恢复、Wiki/图谱混合读取、页面 read/fill/select、旧答案亲和记忆背景、任意 SQL/会话检索/通用操作及不透明外部 MCP 执行。遇到 `complete source provenance unavailable` 属于安全拒绝，原有历史/文档未删除。不要用测试放行夹具或恢复 M0 Pass-Through 来解决。验收范围/冲突/测试限制见[来源治理报告](../design/M2-Governance-Leak-Closure-2026-11-01.md)，完整输出见[来源治理 E2E 日志](../evidence/m2-governance-leak-e2e-2026-11-01.log)。

启动链路 E2E（驱动仓库内 `start-all.sh`，在没有其他 Host 占用 8090 时运行）：

```bash
cd /mnt/d/LanRAG-Next
python3 extensions/scripts/startup_e2e.py
```

该脚本真实执行：隔离原生账户和 KB 准备 → 停止准备进程 → 启动器 Host 先就绪 → Core → 官方登录签发机器凭证 → 原生 multipart TXT 上传 → 原生分块/索引 → Observer active → 正常 RAG → Ctrl+C 清理 → 测试输入有效期设为过去 → 重启 → 生产扫描 active→stale → 原生 RAG 引用和实际 LLM 上下文不含过期文档。

有效期仅在隔离库内作为测试输入写入，脚本不直接改 lifecycle current/event。原生用户数据库只核对校验值，保持不变；本地模型夹具用于稳定验证门禁，不调用 DeepSeek，不代表真实 MinerU/PDF 或生产模型联合验收。

2026-10-31 实际执行退出 0，完整脱敏终端记录见 [M2 启动 E2E 日志](../evidence/m2-startup-e2e-2026-10-31.log)。本轮没有重跑真实 Windows MinerU 或云端模型，也没有完成 M2 全部 UI/配置验收。

补充取消测试已在独立 Linux 网络命名空间实际通过，避免占用当前正在运行实例的 8090。命令和完整检查范围见 [启动修复验证记录](../evidence/m2-startup-validation-2026-10-31.md)。

## 7. M2 生命周期界面

启动 Core 与 Host（安装版桌面端或第 2 节的手工方式），保持 Host 先 ready 后 Core 的顺序。登录后侧栏进入“生命周期”，或访问 `http://<Core 地址>/platform/lifecycle`（本机历史配置为 `http://localhost:18880`）。

安装版由桌面端生成并同时传给 Core 与 Host 至少 32 字节的随机 `AGENTRAG_MANAGEMENT_KEY`；手工部署时两进程必须设置相同值。不要放入 VITE 变量、URL、日志或提交文件。旧进程需重启以装载配置。Host 离线或凭据缺失时页面显示不可用，业务检索继续 Fail-Closed。

`correction-sources` 与 `before-generate` 分别使用 `AGENTRAG_CORRECTION_SOURCES_KEY` 与 `AGENTRAG_BEFORE_GENERATE_KEY`。手工启动时请同时为 Core 和 Host 配置这两个值，每个至少 32 字节，三项 Key 必须互不相同。手工部署同时省略两个 Hook Key 时进入旧版兼容模式，Host 记录 `host_hook_credentials_legacy`。`correction-sources` 每个 Host 每秒窗口最多接纳 32 次请求，最多 4 个在途。限流返回 `429` 和 `Retry-After: 1`，每个窗口最多记录一条无请求数据的限流日志。Core 继续使用已授权的检索结果。

管理入口沿用原生 JWT 和 KB 权限。Viewer 只读；同租户 Contributor 须为 KB 创建者才能编辑；管理员/Owner 及原生认可的跨库 Editor 按权限编辑。API Key 不能调用管理入口。worker 仅管理配置的 tenant/KB，不自动纳管其他知识库。

勘误工作台通过 `GET /api/v1/knowledge-bases/:id/lifecycle/business/correction_markdown` 重新校验 JWT、知识库权限和源文档归属。默认 `state=active`，有原生读权限即可下载。显式下载 `inactive`、`withdrawn`、`superseded` 或 `all` 须有治理写权限。请求须带 `document_id` 和 `version_id`。历史审核定稿沿用现行保留政策，另行确定归档期限前继续保留。

同一路径下的 `correction_history` 导出仅对有治理写权限的调用方开放。传入 `document_id`、`version_id` 和勘误 `id`，可用 `page` 与 `page_size` 分页。响应包含读取时的派生状态、UTC 观测时间和按序号排列的治理审计事件。历史迁移记录可能无可导出的事件。时间状态取决于当前来源和治理事实，审计事件可用于复核已记录的动作，任意历史时点的 `active` 状态需要相应时点的完整事实快照。

文档页提供状态过滤、分页、日期和最近 100 条事件。日期按本机时区显示，提交 UTC；保留原标签和未编辑日期精度。旧 revision 返回 409，需重新载入；网络中断后先载入确认实际结果，不盲目重试。日期保存后独立重评估状态，暂未完成时明确提示待扫描。过期即失效，清空日期不会复活失效态。

**冲突点／Baseline Limitation**：矩阵不含 active→scheduled，因此已生效文档不能改为未来生效，scheduled 不能清空生效时间。服务器在同一 CAS 事务拒绝，日期/revision/状态不变。重新排期须先定义迁移规则。

默认规则为 0–36500 整数天；0 不设对应默认日期，未设失效日期即永久有效。库规则覆盖租户默认值，仅影响后续初始化。待复核只告警不改状态，由扫描更新提醒；列表最多 1000 条并提示截断。界面不提供归档审批、谱系和 Revision Publish。

隔离自测：`python3 extensions/scripts/lifecycle_ui_e2e.py`（Linux，8090 须空闲，亦可放入独立网络命名空间）。脚本只创建临时账号、Core/Host 数据库、上传 TXT 和本地模型夹具，不修改真实文档；不代表云模型/MinerU 联合验收。结果见 [M2 界面验证记录](../evidence/m2-lifecycle-ui-validation-2026-11-01.md) 及 [完整脱敏 E2E 日志](../evidence/m2-lifecycle-ui-e2e-2026-11-01.log)。
