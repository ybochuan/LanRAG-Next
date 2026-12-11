# WeKnora #6848：仅吸收桌面 HTTP 超时

[上游 PR #6848](https://github.com/Tencent/WeKnora/pull/6848)，合入 `430a701e`。LanRAG 基线 `57eb7925d`。只吸收 `cmd/desktop` HTTP 服务的两条预算：读取请求头 10 秒，空闲连接 120 秒。原 handler、端口、现有分段退出预算保留；不新增全局读正文或写响应超时，避免把正常上传或 SSE 长响应硬截断。

Linux 运行实际构造函数的标准库定向回归，含 `-race`：超时配置为上游两值，未设置读正文／写响应超时，SSE handler 可继续 flush。未重建 Windows 安装包，定向回归不等于 Windows Wails 验收。

该补丁**不包含**多副本 Redis、PostgreSQL TLS、部署环境、公开认证限流、迁移脚本、Core 任务 drain 或资源编排。Lite 在途任务退出另行立项；评估时要覆盖拒收新任务、等待延时／重试与正常退出、超时后重启是否能恢复同一文档 ID，以及是否在 worker 停稳前关 SQLite。上游整包不适合无差别套用，不把此补丁称为 graceful shutdown 合入。

复跑：在仓库根执行 `go test -race -mod=readonly cmd/desktop/http_server.go cmd/desktop/http_server_test.go -count=1 -v`。Windows 再从正式构建验证启动、健康检查、持续 SSE、正常退出。
