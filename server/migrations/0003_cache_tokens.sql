-- 0003: cache-aware token accounting.
--
-- DeepSeek bills cache-hit input at 0.02 yuan/Mtok versus 1 yuan/Mtok for a
-- miss (idle tier), so cost cannot be derived from a single input count. The
-- two columns let the replay report compute real spend instead of an estimate.
ALTER TABLE model_call_logs
  ADD COLUMN cache_hit_tokens  INT NOT NULL DEFAULT 0 AFTER tokens_in,
  ADD COLUMN cache_miss_tokens INT NOT NULL DEFAULT 0 AFTER cache_hit_tokens;
-- Per-item totals stay in items.tokens_total (the budget meter's number).
-- Cost is computed from model_call_logs, where each call keeps its own split.
