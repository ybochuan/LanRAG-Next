---
verified_at: 2026-11-30
status: 原生补丁首批重放与两套 Core 本地构建通过
---

# 原生补丁重放验收

源码基线 `05d50e66c`，`sync/v0.9.1`。本地原生上游标签 `v0.9.1` 与该分支的共同祖先为 `v0.9.0`（`f17ee8a`），中间上游变更采用选择性合入。本轮分别验证真实上游 M0 和分支检查点后的补丁。

| 补丁 | 来源 | 内容核对 |
| --- | --- | --- |
| `NATIVE-M0` | `d1c62cd90` | 只导出首次 `before_retrieve` 连接和两个相关测试文件。 |
| `NATIVE-P5-STORAGE` | `5d79fdce1` | 包括 Windows 存储切换和拆回入口、SQLite 依赖及原生严格标签读取。标签处理沿用现有授权，读取错误和越出范围的标签均返回失败。 |
| `NATIVE-P5-SCOPE` | `16601c14c` | 将已授权候选与标签范围解析接入现有 Bridge。无法解析的标签继续拒绝。 |
| `NATIVE-INGEST` | `05d50e66c` | 归档原生终态提交后通知和桌面凭据接线。事件持久化及治理继续由扩展负责。 |

| 本地 Windows 验证 | 结果 |
| --- | --- |
| `python -B scripts/verify_native_patches.py` | 退出 0。两个基线共四个补丁按清单重放，覆盖当前分支 `c05942701` 后全部 24 个受管文件。 |
| `python -B scripts/verify_native_patches.py --build` | 两套重放树的 `./cmd/server` 均通过本地 Windows 构建。Go 1.27.0，使用 CGO、`sqlite_fts5` 和各基线锁定的 SQLite 头文件。 |
| `python -B -m unittest discover -s scripts -p 'test_native_patch_replay.py' -v` | 退出 0，五项通过。覆盖 SHA256 损坏、越界改动、`HEAD` 漂移、CRLF 与含 Git 路径环境变量时的源仓库隔离。 |
| 补丁过滤与格式 | 四个补丁经 `git hash-object` 确认 Git 属性处理前后内容一致，`git diff --no-index --check` 通过。 |

本轮尚未触发 GitHub Actions，也未构建 Windows 安装包。上游 `v0.9.0` 的干净重放仅覆盖 M0，检查点之前的其他原生补丁仍由 Git 历史和补丁索引追溯。
