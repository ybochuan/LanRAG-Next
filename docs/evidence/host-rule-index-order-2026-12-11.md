# Host 规则读取：复用主键顺序，移除临时排序（2026-12-11）

基线 `57eb7925d`。运行改动只在 `extensions/lifecycle/rules.go`。继续在原有事务内逐文档获取规则和校验变更，不引入缓存，不改 Core、原生数据、扩展 schema、附件和分页。

## 成因与取舍

原 SQL 在同一租户限定“当前知识库”和“空字符串租户默认”两个候选键后，用 `ORDER BY CASE` 再排序。实际迁移的 `PRIMARY KEY (tenant_id,knowledge_base_id)` 已可按键顺序读；二选一时非空键降序固定在默认键之前。改 `ORDER BY knowledge_base_id DESC` 保持覆盖优先、租户默认、全空时永久规则的顺序。范围仍显式绑定，规则 JSON、来源、revision、SHA256 policy token 不变。

用仓库所带的 SQLite 驱动验证：改前 EXPLAIN 出现 `USE TEMP B-TREE FOR ORDER BY`（新增门禁预期失败）；改后只使用主键索引，无临时排序。WAL 夹具在旧只读事务打开后提交新规则，老事务保持旧 token，新事务立即读取新覆盖。**因此本轮不用跨事务缓存，不扩大到批读各文档事实，也不把提交时校验删掉。**

## 微基准

同机 Go 1.26、单逻辑线程，5 次取中位；每次包含实际规则读取和只读事务。时间不作 CI 门禁。

| 路径 | 原版 | 候选 | 单次分配 |
|---|---:|---:|---:|
| 本库覆盖 | 36.50 µs | 30.72 µs | 62 → 60 |
| 继承租户默认 | 37.38 µs | 31.29 µs | 60 → 58 |

执行：

```
go test -mod=readonly ./lifecycle -run '^(TestEffectiveRule.*|TestRulesOverrideAndRevision)$' -count=1
go test -mod=readonly ./lifecycle -run '^$' -bench '^BenchmarkEffectiveRuleLookup$' -benchtime=250ms -count=5
```

## 万文档同夹具验证

两边都已应用上一批按库隔离、万文档基线及空依赖快路径，仅候选追加本补丁。真实 Host、临时 Shared SQLite WAL 与回环列表夹具，顺序运行；无并发真实 Core 写入。比较使用本轮重跑，不拿上次跨运行的数字混算：

| 场景 | 同轮基线 | 本轮候选 |
|---|---:|---:|
| 首次完整对账（各一次） | 23.04 s | 21.23 s |
| 全部不变（各三轮中位） | 2.72 s | 2.52 s |
| 一条来源时间更新（各一次） | 2.69 s | 2.62 s |

稳定轮缩短约 7.4%；200 页、10,000 条最近观察刷新和事件/投影数量均一致。规则微基准的 16% 不是整轮提升，初扫样本只有一次，真实 Windows / Core 序列化 / 混合写负载未测。此补丁可独立使用或叠加前三份；部署只重建 Host，不换 Core、Web 或数据库。
