# E-02 离线索引身份盘点（2026-11-30）

## 运行方式

在仓库根目录执行：

```bash
python extensions/scripts/index_inventory.py data/weknora.db \
  --output docs/evidence/e2-index-inventory-2026-11-30.json \
  --generated-at 2026-11-30T22:32:00+00:00
```

脚本以 SQLite `mode=ro` 打开快照，并启用 `PRAGMA query_only=ON`；默认掩码 model / KB / vector store ID，仅在运维需要时使用 `--include-identifiers`。报告不输出 `api_key`、tenant 配置敏感值或文档正文。报告中的 `actions` 固定为空数组，未知情况的行为标记为 `report_only_no_automatic_action`。

## 快照结果

- 数据库：`weknora.db`，read-only，schema migration 51，`PRAGMA quick_check=ok`，外键违规 0。
- 模型：3 个；其中活动 embedding 模型 1 个（`Qwen3-Embedding-4B-Q6_K`，声明维度 2560）。
- 知识库：1 个；活动文档 70 个（解析完成 69、失败 1），文件类型以 doc/docx 为主。
- Chunk：6501 个活动 chunk；其中非 parent_text 且缺少 embedding 的数量为 0。
- 向量行：6095 行，全部为声明维度 2560 的单一 embedding 空间。
- Parser：原生 schema 没有 parser version 列；tenant 配置仅有 tier/model/method 等字段，扩展表 `ext_parser_artifacts.mineru_version` 在当前快照为空。报告中 `parser.explicit_version` 为 `null`，`extension_parser_versions` 为 `[]`。

## 风险与重建判断

本次快照的 `risks` 为空数组，因此按脚本规则 `native_rebuild.eligible=true`：

> 当每个知识库由单一已知 embedding 模型 identity 覆盖，且存储维度与声明维度一致时，才复用原生重建。

这不代表已经执行重建；脚本始终不触发自动操作。若出现以下任一情况，报告会给出 high 风险并将 `native_rebuild.eligible` 置为 false，要求先人工处理：

- 同一 active 知识库的文档引用多个 embedding 模型（`multiple_embedding_models`）；
- KB 引用的模型缺失或已删除（`unknown_embedding_model`）；
- 有活动文档的模型没有声明维度（`unknown_embedding_dimension`）；
- 存储维度与声明维度不一致（`embedding_dimension_mismatch`）；
- 同维度存在不同模型 identity，不能视为同一向量空间（`same_dimension_different_vector_space`）；
- 与 `--previous` 快照比较时，同一 ID 的模型配置发生变化（`same_id_model_replaced`）；
- 与 `--previous` 快照比较时，KB 的 embedding 模型发生更换（`knowledge_base_embedding_model_changed`）。

## 已知限制

- 当前脚本只读取单个快照；`same_id_model_replaced` 和 KB 模型更换必须通过 `--previous` 传入上一次报告才能发现。
- 原生 schema 不保存 endpoint 历史，报告只输出脱敏 host，不输出凭据、query 或原始 tenant 配置。
- parser 的真源版本没有原生列；扩展表为空时，报告只标记为未知，不推断历史版本。
- 未知历史配置不会被自动重建或修复，必须先由人工核对并决定是否使用原生重建。
