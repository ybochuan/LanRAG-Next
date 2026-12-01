# M-01 安装版模型监督器与 Windows Job 复验（2026-12-01）

## 背景

联合路线图 M-01 的剩余门槛是「安装版监督器与 Windows Job 待复验」。源码侧此前已有 Windows 子进程、停止超时与定向 `-race` 证据，但没有在正式安装产物上验证：

- 监督器是否由桌面进程拉起、只监听回环；
- 每个模型进程是否真的在 Job Object 内，监督器异常退出时能否连带回收；
- 安装版二进制上的容量预留与鉴权是否仍按契约工作。

## 环境

- 安装版：`D:\LanRAG Lite`，`resources/REVISION` = `b6a81da6e27136b97460aff9e986cea848d4d4d1`；四个二进制哈希与 R-01 候选一致（`docs/evidence/r01-release-candidate-2026-12-01.md` §5.2）。
- GPU：NVIDIA GeForce RTX 4060 Laptop GPU，8,188 MB 总显存，采样时空闲 7,439 MB。
- 安装态进程：`LanRAG Lite.exe` 19828、`LanRAG Desktop.exe` 16300、`extension-host.exe` 628、`model-supervisor.exe` 9620。

## 方法

1. **安装态结构**：`Get-CimInstance Win32_Process` 显示 `model-supervisor.exe` 的 `ParentProcessId` = 16300（Desktop），`Get-NetTCPConnection` 显示它只监听 `127.0.0.1:57242`。
2. **同一安装二进制独立启动**：用 `D:\LanRAG Lite\model-supervisor.exe`（不是源码构建）配合独立 profile：

   ```
   MODEL_SUPERVISOR_ADDR=127.0.0.1:18092
   MODEL_SUPERVISOR_TOKEN=<本轮临时令牌>
   MODEL_SUPERVISOR_STATE=tmp/m01/state.json
   MODEL_SUPERVISOR_BIN_DIR=D:\LanRAG Lite\resources\llama-runtime
   MODEL_SUPERVISOR_MODEL_DIR=D:\LanRAG-Next\data\models
   MODEL_SUPERVISOR_LOCAL_CORE=1
   MODEL_SUPERVISOR_SWEEP_INTERVAL=0s
   ```

   启动后日志确认 `model supervisor listening on http://127.0.0.1:18092`，`netstat` 只有回环监听。
3. **HTTP 契约**：`tmp/m01/probe.py` 按表驱动调用并断言状态码与字段。
4. **Job Object 证明**：启动 `asr` 实例，等 `18084` 进入 LISTENING，再用 `taskkill /F` 强杀监督器，5 秒后检查子进程与端口。
5. **重启持久化**：强杀后重新启动监督器，读取 `/extensions/models/list`。

## 结果

| 检查 | 结果 |
| --- | --- |
| `GET /healthz`（不带令牌） | 200，`{"status":"ok","version":"1"}` |
| `GET /extensions/models/list`（不带令牌） | 401，`code=unauthorized` |
| `GET /extensions/models/list`（带令牌） | 200，实例按 state 文件恢复 |
| `GET /extensions/models/host-resources` | 200，`state=ok`、`free_gb=7.26`、`reserve_gb=1.5`、GPU 0 RTX 4060 |
| `GET /extensions/models/catalog` | 200，5 个模型文件、`binary_ready` 为真 |
| `POST /extensions/models/start`（asr，CPU） | 202，0.07 s 返回，`pid=20868`，状态 `running` |
| `POST /extensions/models/stop` | 200，0.01 s，状态 `stopped` |
| 容量预留（chat 9B，`use_gpu=true`） | 428，`code=capacity_exceeded`，`estimated_gb=6.09` > `budget 5.76`（`free 7.26` − `reserve 1.50`） |
| Job Object kill-on-close | 子进程 9016 存活且 `18084` 已监听（1.6 s）→ 强杀监督器 17324 → 5 s 后子进程消失、端口关闭 |
| 重启持久化 | 重启后 `asr` 恢复为 `stopped`，不自动拉起进程 |

判定：安装版监督器与 Windows Job 复验通过。容量拒绝走的是真实 `nvidia-smi` 采样路径（`state=ok`），不是「未验证即放行」分支。

## 限制

- 未覆盖「停止超时后仍保留实例占用」：需要一个忽略终止信号的子进程，本轮没有构造该桩件。该语义由 `extensions/modelsupervisor/manager.go:339` 的 `Stop` 与 `recordStopError` 实现；`manager_test.go` 现有 17 个用例中没有针对停止超时的用例，因此这条只能算源码事实，不是本轮证据。
- 未单独观测 Desktop 侧优雅关闭（stdin EOF）时监督器的退出码；R-01 §5.1 已确认停机后进程树与端口全部释放。
- 真实双模型同机显存竞争仍属 M-02，本轮只验证单个实例的容量拒绝。

## 命令与脚本

```
powershell -NoProfile -ExecutionPolicy Bypass -File tmp/m01/start-supervisor.ps1
python tmp/m01/probe.py
python tmp/m01/jobkill2.py
```

`tmp/m01/` 为本轮临时脚本，不属于交付物。
