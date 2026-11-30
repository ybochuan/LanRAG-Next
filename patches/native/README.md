# 原生补丁重放

`series.json` 记录来源提交、责任域、相关测试包、补丁 SHA256 和每一步的受管 Git 树摘要。验证器在临时仓库运行 `git am`，检查应用范围和树摘要，再比较当前序列的最后一棵树与分支 `HEAD`。重放沿用 Git 对象中的换行字节。

| 序列 | 基线 | 覆盖 |
| --- | --- | --- |
| `upstream-v0.9.0-m0` | 上游 `v0.9.0`，`f17ee8a` | 首次 `before_retrieve` 桥接和对应测试，共 4 个 Go 文件。 |
| `sync-v0.9.1-after-c05942701` | 分支检查点 `c05942701` | 此后 `internal/`、`cmd/server/`、`cmd/desktop/`、`go.mod`、`go.sum` 的完整差分。 |

当前分支选择性合入上游提交。`v0.9.1` 标签与当前分支的共同祖先是 `v0.9.0`。检查点之前的其他业务补丁沿用 [PATCHES.md](../../PATCHES.md) 和 Git 历史。

```sh
python -B scripts/verify_native_patches.py
python -B scripts/verify_native_patches.py --build
```

`--build` 在两份重放结果中分别构建 `./cmd/server`，使用 CGO 和 `sqlite_fts5`。SQLite 头文件取自各自锁定的 Go 驱动，复制到临时构建目录。CI 在 Ubuntu 执行同一命令。清单中的测试包用于定位各补丁的业务回归。

新增受管源码提交后，按提交顺序生成对应 mail patch。以下示例在 Git Bash 中运行，`COMMIT` 使用完整来源提交 ID。补丁文件以原始字节保存。

```sh
git format-patch -1 --stdout --no-signature --full-index --no-renames --no-stat \
  COMMIT -- internal cmd/server cmd/desktop go.mod go.sum > patches/native/0005-topic.patch
sha256sum patches/native/0005-topic.patch
git ls-tree -r -z --full-tree COMMIT -- internal cmd/server cmd/desktop go.mod go.sum | sha256sum
```

将文件名、来源、补丁 ID、责任域、测试包和两个摘要追加到当前序列。运行重放验证后，将清单和补丁放入同一个变更。更新基线时，应重新核对已合入的上游变动和受管文件范围。
