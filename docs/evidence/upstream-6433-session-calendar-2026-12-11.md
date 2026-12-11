# WeKnora #6433：会话分组按本地日历日计算

[上游 PR #6433](https://github.com/Tencent/WeKnora/pull/6433)，合入 `22f68558`。LanRAG 基线 `57eb7925d`。独立适配上游两笔提交，原 PR 的 LF 补丁无法直接套到本分支 CRLF 文件；这里只保留实际差异，原换行不变。

改用当地日期构造昨天、7 天、30 天和 365 天的日历边界，不用固定 24 小时倒推；保持原来的天数、顺序、置顶和会话来源分组。仍然是 365 天，不改成跨年同月同日。复现时美国东部时区夏令时结束当天的会话被归入「最近 7 天」，修复后为「昨天」。回归另覆盖相邻边界与春季切换。UTC 与 Asia/Shanghai 启动的定向套件各 7 项通过。正式安装版界面待验。

复跑：在 `frontend/` 下执行 `node --import tsx --test src/components/sessionGrouping.test.ts`。只改 Web，无后端或数据更改。
