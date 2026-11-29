# DeepSeek Base URL SSRF 白名单修复（2026-11-29）

## 现象
桌面端模型「测试连接」失败：

```
Base URL 未通过安全校验：SSRF validation failed: hostname api.deepseek.com resolves to restricted IP 198.18.0.145: restricted range 198.18.0.0/15
```

## 根因
- 本机 Clash Verge 使用 `fake-ip`，把 `api.deepseek.com` 解析到保留段 `198.18.0.0/15`，原生 SSRF 策略按保留 IP 拒绝。
- 安装版 Core 的有效白名单此前只有 `127.0.0.1`：`C:\Users\ybochuan\AppData\Local\LanRAG Lite\.env.lite` 没有 SSRF 键；User/Machine/Process 环境变量 `SSRF_WHITELIST_EXTRA` 均未设置；`weknora.db` 的 `system_settings` 表为空（无 `ssrf.whitelist`）。
- `cmd/desktop/installed_windows.go:84` 先 `godotenv.Load(.env.lite)`，`cmd/desktop/installed_windows.go:103` 再把 `SSRF_WHITELIST_EXTRA` 追加 `,127.0.0.1` 传给 Core。因此 profile 的 `.env.lite` 是安装版持久化白名单的正确位置。

## 改动
- 仅向 `C:\Users\ybochuan\AppData\Local\LanRAG Lite\.env.lite` 追加一行：`SSRF_WHITELIST_EXTRA=api.deepseek.com`（未输出或改动任何密钥值）。
- 重启桌面应用：停止 LanRAG Lite / LanRAG Desktop / extension-host / model-supervisor，重新启动 `D:\LanRAG Lite\LanRAG Lite.exe`。
- 未改源码、未改上游核心、未改 `internal/`、未改验收数据库内容。

## 验证
- `.env.lite` 键名（仅键名）：`DOCREADER_ADDR,DOCREADER_TRANSPORT,AGENTRAG_PARSER_UPSTREAM_URL,AGENTRAG_PARSER_UPSTREAM_KEY,SSRF_WHITELIST_EXTRA`。
- `core.log` 重启后新增 `[2026-11-29 18:17:08.930] [system_settings] SSRF whitelist applied (0 primary entries, extra=true)`；重启后无新的 `api.deepseek.com resolves to restricted IP` 错误。
- 定向 Go 校验（`tmp/p5-5-20261129/ssrfcheck/main.go`）：
  - `SSRF_WHITELIST_EXTRA=api.deepseek.com,127.0.0.1` → `VALIDATE_OK=https://api.deepseek.com/v1`，exit 0。
  - `SSRF_WHITELIST_EXTRA=127.0.0.1` → `VALIDATE_ERR=SSRF validation failed: hostname api.deepseek.com resolves to restricted IP 198.18.0.145: restricted range 198.18.0.0/15`，exit 1。
- 重启后 `Core /health = ok`、`Host /readyz = ready`；`scripts/test-windows-lite.ps1` 用 pwsh 重跑 exit 0（Core ok / Host ready / StorageMode separate / KB 1 / 未知文档拒绝 / 匿名 MCP 拒绝）。
- `POST /api/v1/models/catalog/resolve` 用机器 API Key 仍为 403（API Key 作用域限制，与 SSRF 修复无关）；UI 内「测试连接」需由已登录用户在本机界面复测。
