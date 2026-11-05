-- 0003: cache-aware token accounting。
--
-- DeepSeek 对缓存命中的输入按 0.02 元/Mtok 计费、未命中按 1 元/Mtok（闲置档），
-- 单一 tokens_in 无法推导成本，所以拆成两列。per-item 汇总仍留在 items.tokens_total
-- （预算表的数字），成本由 model_call_logs 逐次计算。
ALTER TABLE model_call_logs
  ADD COLUMN cache_hit_tokens  int NOT NULL DEFAULT 0,
  ADD COLUMN cache_miss_tokens int NOT NULL DEFAULT 0;
