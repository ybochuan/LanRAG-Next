# R-01 正式候选验收（2026-12-01）

本文件记录 R-01「候选发布」在 2026-12-01 的候选身份、构建方式、双驱动并发与恢复、Separate 回退演练、41→42 升级与重启幂等、安装包覆盖升级、生产库处置与桌面 WebView2 中英文复核结果。验收范围见 `docs/design/LanRAG-Next-Unified-Roadmap.md:121-125`。

## 1. 候选身份

| 项 | 值 |
| --- | --- |
| 候选目录 | `tmp/r01-20261130/candidate`（便携目录 `LanRAG Lite`） |
| 源码提交 | `b6a81da6e27136b97460aff9e986cea848d4d4d1`（`batch6-133-gb6a81da6e`，已推送到 `origin/sync/v0.9.1`） |
| 基线候选 | `tmp/p5-5-20261129/new-candidate`（`5d79fdce1785402bc57d627078f0e08c4d17794c`） |
| 文件数 | 696（相对基线变更 167 个） |
| 清单 | `manifest.json`、`SHA256SUMS.txt`（`sha256sum -c --quiet` 退出 0） |
| 资源版本 | `resources/REVISION` = `b6a81da6e27136b97460aff9e986cea848d4d4d1` |
| Web 入口 | `resources/web/index.html`（SHA256 `0b9f0e079845be6b3f0f0d6fb51f16297c9243d70fa2437b1bc2ab10d77cfb77`）引用 `assets/main-SJp2yMOO.js`，由 `VITE_FRONTEND_COMMIT=b6a81da6e npm run build` 生成 |

二进制 SHA256：

| 文件 | 字节 | SHA256 |
| --- | --- | --- |
| `LanRAG Lite.exe` | 2,975,744 | `f6a18ba5b2ee50e68f563ba57eaa0bf0aaf704e9b740fad7332922a2c6c2b832` |
| `LanRAG Desktop.exe` | 456,583,730 | `5a7a28df3a741634a0d04de00e87621ab65519f64385d441458F880270B09CB0` |
| `extension-host.exe` | 28,333,056 | `dca8aeb414cc2634196a3403b637cda9f041b75734c33d0fa5bf6291145e3b43` |
| `model-supervisor.exe` | 11,773,440 | `1bf2cac2a28a04cfe2cb6f3e8434a22cbe3f6bfd7f7fe9783da47c6465cfb404` |

## 2. 构建方式

- 工具链：`go version go1.27.0 windows/amd64`；Windows `10.0.26340.10032`；CGO 使用 go-sqlite3 v1.14.50 的 `sqlite3-binding.h`（复制为临时 `sqlite3.h`）。
- 源码来自 `git worktree add --detach tmp/r01-20261130/clean b6a81da6e`，构建脚本先断言工作树干净。
- 构建参数与 `scripts/build-windows-lite.ps1` 一致：`GOWORK=off`、`GOFLAGS=-mod=readonly`、`EDITION=lite`；三个 CGO=0 产物用 `-trimpath -ldflags=-H=windowsgui`（`cmd/desktop-launcher`、`extensions/cmd/extension-host`、`extensions/cmd/model-supervisor`）；`LanRAG Desktop.exe` 使用 `-tags desktop,sqlite_fts5,production` 与
  `-X github.com/Tencent/WeKnora/internal/handler.{Edition,Version,CommitID}`、`-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn`。
- Web 资源：`frontend/vite.config.ts:17-31` 会把 `__FRONTEND_COMMIT__` 写进产物，直接重建会嵌入当时的 `git rev-parse --short HEAD`；因此候选用 `VITE_FRONTEND_COMMIT=b6a81da6e npm run build` 重建，复制到候选时保留便携版 `config.js`（`LANRAG_LITE_PRODUCT: true`，SHA256 `3c27d75d583d7ab59675891fc84f711114f422f835449bb4094c68e698172131`）。
- 脚本：`tmp/r01-20261130/build-clean.ps1`、`tmp/r01-20261130/assemble-clean.ps1`、`tmp/r01-20261130/write-manifest.py`（均在 `tmp/` 下，不进入提交）。

## 3. 双驱动并发与崩溃恢复

命令（`desktop.test.exe` 由同一干净提交构建，未加 `-trimpath`，并通过 `JIEBA_DICT_DIR` 指向候选 `resources/jieba`）：

```
JIEBA_DICT_DIR=...candidate/LanRAG Lite/resources/jieba \
LANRAG_TEST_SHARED_STORE_EXE=...bin/store.test.exe \
LANRAG_TEST_SHARED_HOST_EXE=...bin-clean/extension-host.exe \
desktop.test.exe -test.run=^TestDesktopSharedWAL$ -test.v
```

结果：

- Core SQLite `3.53.4`，`journal=wal sync=1 busy=5000 fk=1 autocheckpoint=1000`。
- 两进程并发写入：每进程 40 次，整段 52 ms（干净构建 58 ms），Core P95 547.7 µs、P99 548.1 µs，采样 WAL 峰值 37,112 字节，`PRAGMA wal_checkpoint(PASSIVE)` busy 报数 0。
- Host 崩溃注入：`shared-write-uncommitted` 后强杀，Core 41 行、Host 40 行、未提交行 0，事务边界正确。
- 崩溃后 `wal_checkpoint(TRUNCATE)` 返回 0/0，`verifyDesktopCandidate` 通过。

## 4. Separate 回退演练与既有基线不匹配

同一测试的 `rehearseSharedSplit` 先在测试自建副本上导出扩展库，再核对扩展行数、迁移历史、原生对象隔离，并删除扩展对象后验证原生 FTS5/vec0 仍可用。

- 未修改的仓库测试在 `cmd/desktop/storage_split_windows_test.go:48` 断言 `versions != 41`，而 `extensions/store/migrate.go:21` 的 `LatestSchemaVersion` 已是 42（`042_ingest_events.sql` 随 `05d50e66c` 合入）。实际导出为 `versions=42`，因此该断言必然失败：`split extension rows=40 versions=42 native objects=0`。
- 为取得回退证据，仅在临时 worktree `tmp/r01-20261130/clean` 中把该字面量改为 42 后重建测试二进制；仓库内测试文件未改动，worktree 事后已 `git checkout -- .` 复原。
- 修正字面量后的同一用例整体 PASS：`Split rehearsal preserved 41 Core and 40 Host rows, migration history, FTS5 and vec0`。
- 建议（尚未实施，需单独授权）：把该断言改为按扩展迁移目录的实际条数比较，避免每次新增迁移都要手工改字面量。

## 5. 41→42 升级、健康探针与重启幂等

- 隔离 profile `tmp/r01-20261130/profile41b/LocalAppData/LanRAG Lite` 由发布前成对备份 `tmp/r01-20261130/backup/data`（2,594 个文件、339,932,081 字节）复制；升级前 `agentrag_ext.db` 与 `shared-storage/weknora.db` 均为 `41/41`。
- 首次启动（`tmp/r01-20261130/launch-profile.py`）：`TICK 0 schema (41, 41)` → `MIGRATED=42 rows=42 after 4 s`；`core.url` = `http://127.0.0.1:61458`。
- 探针：Core `/health` 200、`/api/v1/ping` 401（鉴权生效）、Host `/readyz` 200、`/bridge/healthz` `{"status":"ok"}`、MCP 客户端连接 `http://127.0.0.1:8090/mcp` 并同步 2 个工具（`query_related_docs`、`search_archived_documents`）、Web 根路径 200（该次启动仍是重建前的入口 `main-B7tnEyw5.js`，换成提交戳构建后见第 6 节）。
- 升级后账本：`schema_version=42`、`migration_rows=42`、`quick_check=ok`、`integrity_check=ok`、`foreign_key_check=0`、`journal_mode=wal`；原生数据保持 3 个知识库 / 45 个文档 / 942 个 chunk / 423 行向量 / 8 个模型；根 `agentrag_ext.db` 仍为 41，未被二次写入。
- 关闭（`taskkill /T /F`）后 8090/61458 端口释放，进程树全部退出；再次启动：`TICK 0 schema (42, 42)`、`MIGRATED=42 rows=42 after 1 s`，`storage-migration.log` 修订号仍为 `38f50b1487dd8ad1b122b81e9a0a5cfd45b9c2b56620d0fc3b1bdfb66cc5015c`（2 行），说明迁移未重复执行。

## 5.1 候选运行时复验（Web、Host 崩溃自愈、停机重启与回环绑定）

- 启动方式：用 `Start-Process` 分离启动候选（隔离 `LOCALAPPDATA`/`APPDATA` 指向 `tmp/r01-20261130/profile41b`）。此前后台作业方式会在作业结束时连带终止进程树，导致 `LAUNCHER_ALIVE=False`，属于启动方式差异，不是候选缺陷。
- 进程归属（按 `ExecutablePath` 核对，避免与同名 Codex 宿主混淆）：`LanRAG Lite.exe` PID 16268、`LanRAG Desktop.exe` PID 7472、`extension-host.exe` PID 31720、`model-supervisor.exe` PID 17688，全部来自 `tmp/r01-20261130/candidate/LanRAG Lite`。
- 探针：Core `/health` 200（`core.url` = `http://127.0.0.1:56596`）、Host `/readyz` 200 `{"status":"ready","scope":"local"}`、`/bridge/healthz` `{"status":"ok"}`、Web 根 200 且 4,809 字节（与候选 `resources/web/index.html` 一致，SHA256 `0b9f0e079845be6b3f0f0d6fb51f16297c9243d70fa2437b1bc2ab10d77cfb77`，与 `frontend/dist/index.html` 相同）、`/api/v1/ping` 401（鉴权生效）。
- 回环绑定：Core 仅监听 `127.0.0.1:56596`、Host 仅监听 `127.0.0.1:8090`，无 `0.0.0.0` 监听。
- Host 崩溃自愈：`taskkill /F /PID 31720` 后 `/readyz` 返回 000、Core `/health` 仍 200；约 4 秒后 Desktop 拉起新的 `extension-host.exe`（PID 26012，候选目录），`/readyz` 200、`/bridge/healthz` 200，宿主恢复 `{"status":"ready","scope":"local"}`。
- 停机重启：`taskkill /PID 7472`（不带 `/F`）后 6 秒内 launcher、desktop、host、supervisor 全部退出，8090 与 56596 无 LISTENING；再次启动后 `core.url` = `http://127.0.0.1:51604`，`/health` 200、`/readyz` 200，账本仍 `42/42`、quick/integrity `ok`、FK 0，原生数据保持 3 个知识库 / 45 个文档 / 942 个 chunk / 423 行向量 / 8 个模型，`storage-migration.log` 修订号仍为 `38f50b1487dd8ad1b122b81e9a0a5cfd45b9c2b56620d0fc3b1bdfb66cc5015c`（103 字节），迁移未重放。
- 鉴权读回（文档列表、附件下载、hybrid-search）本轮未在候选实机上执行；同类路径由 E-03 隔离 Core/Host 的 ACL、附件与发布门禁用例覆盖（`docs/evidence/e3-feedback-closure-2026-11-30.md`），候选实机读回仍待桌面 UI 会话。

## 5.2 安装包构建与覆盖升级（2026-12-01）

- 安装脚本 `deploy/windows-lite.nsi`：`Unicode true`、`RequestExecutionLevel user`、默认安装到 `$LOCALAPPDATA\Programs\LanRAG Lite`，通过 `PAYLOAD_DIR`/`INSTALLER_OUT` 注入载荷与产物路径。
- 构建（WSL）：`NSISDIR=/home/ybochuan/nsis-root2/usr/share/nsis /home/ybochuan/nsis-root2/usr/bin/makensis -DPAYLOAD_DIR='/mnt/d/LanRAG-Next/tmp/r01-20261130/candidate/LanRAG Lite' -DINSTALLER_OUT='/mnt/d/LanRAG-Next/tmp/r01-20261130/LanRAG-Lite-windows-amd64-setup.exe' deploy/windows-lite.nsi`，退出 0；产物 217,713,963 字节，SHA256 `60224418f3999afeffbbbcdeda8c4d928dabbfffde669b333ea26f3a41215973`。
- 覆盖升级：`Start-Process -FilePath <setup.exe> -ArgumentList '/S','/D=D:\LanRAG Lite' -Wait -PassThru` 返回 `EXIT=0`；安装目录 `resources/REVISION` = `b6a81da6e27136b97460aff9e986cea848d4d4d1`。
- 安装后二进制 SHA256 与候选逐一相同（Lite `f6a18ba5…`、Desktop `5a7a28df…`、host `dca8aeb4…`、supervisor `1bf2cac2…`），`resources/web/index.html` 与候选同为 `0b9f0e07…`；安装目录 775 个文件（覆盖安装保留上一版残留资源，属预期）。
- 教训：NSIS `/D=` 必须作为最后一个参数且路径整体传入——bash 直接执行会把 `D:\LanRAG Lite` 拆成 `D:\LanRAG\` + `Lite` 并误建目录；`cmd /c` 调批处理对该安装器无效，需 PowerShell `Start-Process`。

## 5.3 生产库处置（授权执行，2026-12-01）

- 用户 m02746 授权后，安装版首次以真实 profile `%LOCALAPPDATA%\LanRAG Lite` 启动：`shared-storage/weknora.db` 由 41 升到 `schema_version=42`/`migration_rows=42`，`quick_check`/`integrity_check` 均 `ok`、`foreign_key_check` 0、`journal_mode=wal`；原生数据保持 3 个知识库 / 45 个文档 / 942 个 chunk / 423 行向量 / 8 个模型。
- 根 `agentrag_ext.db` 仍为 41/41（Separate 账本未激活），与 Shared 激活后的既有语义一致。
- 升级前已保留成对快照：`tmp/r01-20261130/backup/app`（657,355,342 字节）与 `tmp/r01-20261130/backup/data`（339,932,081 字节）；升级后真实库 mtime 仍为 2026-11-29，说明备份目录在升级后未被再次写入。
- 该次启动 `core.url` = `http://127.0.0.1:64757`，Core `/health` 200、Host `/readyz` 200。

## 5.4 桌面 WebView2 中英文复核（2026-12-01）

- 方法：本机 144 DPI（150% 缩放），用 Win32 `SetForegroundWindow` + `WScript.Shell.SendKeys` + `mouse_event` 驱动安装版窗口，`CopyFromScreen` 抓图；PowerShell 进程必须先 `SetProcessDPIAware()`，否则点击坐标按 96 DPI 虚拟化会落到错误位置。UIA 树不暴露 WebView2 内容（仅 `Pane WeKnora` / `Pane WeKnora - Web 内容`），`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS=--remote-debugging-port=9222` 不生效，故未使用 CDP。
- zh-CN：安装版默认简体中文；窗口 1280×800 截图 `tmp/r01-20261130/shot-zh.png`（SHA256 `8b25f32bdb22248b64fbbecd4331a3eee49113f49c1611181a8b4fad84d5e8b5`），侧栏为「知识库 / 文档阅读中心 / 文档工作台 / 模型进程管理 / 工具箱」，文档工作台页签为「全部文档 / 待清理 / 任务 / 库级规则 / 业务族 / 关联关系 / 反馈资料 / 修订发布 / 关系图 / 治理健康」。
- en-US：设置 → 常规设置 → 语言 → English，提示 `Language settings saved`；`shot-en-settings.png`（`ec6af368…`）显示 `Settings / General Settings / Language / Theme / Interface Font / Code Font / Font Size`；`shot-en-workbench.png`（`66a7cbd3…`）显示 `Document workbench / All documents / Cleanup / Tasks / KB rules / Business families / Relations / Feedback Materials / Revisions / Relation graph / Governance health` 与 `Version history / Content provenance / Document relations / Rendition provenance`；`shot-en-tasks.png`（`b03b6d14…`）显示 `Task center / Attachment names and references / Name needs review / Reference needs review / Document reviews`。
- 停机重启后语言保持：完整结束进程树并重新启动安装版，`shot-restart-en.png`（`3b7e3c58…`）仍为英文（`Knowledge Base / Create Knowledge Base / No description / 6 documents`），说明 locale 写入 `localStorage['locale']` 后跨进程持久。
- 数据不翻译：英文界面中知识库名「测试」、文档标题与正文引用保持原文，符合 `AGENTS.md` 8.5「真实业务数据不属于 UI 文案」。
- 复核后已切回「简体中文」并确认提示 `语言设置已保存`（`shot-zh-restored.png`，`cd307311…`），未改变用户原有偏好；重启后账本仍 `42/42`、quick/integrity `ok`、FK 0，原生数据计数不变。

## 6. 门禁

- 扩展模块：`gofmt -l .` 无输出；`go build -mod=readonly ./...`、`go vet -mod=readonly ./...` 退出 0；`go test -mod=readonly ./... -count=1` 全部包 `ok`、退出 0；`python scripts/check_module_boundary.py` 通过（334 imports，无 WeKnora 依赖/启用 workspace）；`python -m unittest discover -s scripts -p '*_test.py'` 84 项通过、4 跳过、退出 0。
- Linux race（WSL，`PATH=/usr/local/go/bin:$PATH`，`go test -mod=readonly -race ./... -count=1`）：除 `extensions/host` 外全部包 `ok`；`extensions/host` 首次 `FAIL 88.391s`，立即单包复跑 `ok ... 63.576s`、退出 0，未再复现。判定为 O-01 已记录的既有唤醒波动（“三跑两过一 EOF”），非候选引入；因此 race 门禁标注为「一次波动、复跑通过」，不作为零失败结论。
- 前端：`npm run check-i18n`、`npm run type-check`、`npm run build` 均退出 0（候选 Web 用 `VITE_FRONTEND_COMMIT=b6a81da6e` 重建，入口 `assets/main-SJp2yMOO.js`，重启后服务端实际返回该入口）；`npm test` 2670 项中 2665 通过、3 项 Git for Windows POSIX shell 环境失败、2 跳过（与本候选无关）。

## 7. 未验证项

- 安装包与 WebView2 复核已在 §5.2–§5.4 完成（覆盖升级、zh-CN/en-US、重启持久化），生产库已按授权升级到 42；仍缺 Windows 干净机（无既有 `D:\LanRAG Lite`）上的首次安装与卸载路径，本轮只验证覆盖升级。
- 上游全量 `go test ./...` 与 `make test` 未运行；本轮只执行候选相关定向测试。
- 真实历史数据回测不属于结项前提，未执行。

## 8. 复现命令

```
powershell -File tmp/r01-20261130/build-clean.ps1
powershell -File tmp/r01-20261130/assemble-clean.ps1
python tmp/r01-20261130/write-manifest.py tmp/r01-20261130/candidate --head <commit>
python tmp/r01-20261130/inspect-ext-db.py <profile>/shared-storage/weknora.db
python tmp/r01-20261130/launch-profile.py <profile-root> 90
NSISDIR=/home/ybochuan/nsis-root2/usr/share/nsis /home/ybochuan/nsis-root2/usr/bin/makensis -DPAYLOAD_DIR='.../candidate/LanRAG Lite' -DINSTALLER_OUT='.../LanRAG-Lite-windows-amd64-setup.exe' deploy/windows-lite.nsi
powershell -NoProfile -Command '$p = Start-Process -FilePath "...\LanRAG-Lite-windows-amd64-setup.exe" -ArgumentList "/S","/D=D:\LanRAG Lite" -Wait -PassThru; "EXIT=" + $p.ExitCode'
powershell -File tmp/r01-20261130/key.ps1 -ClickX <screenX> -ClickY <screenY> -Keys '<keys>' -Shot <png>
powershell -File tmp/r01-20261130/restart.ps1
```
