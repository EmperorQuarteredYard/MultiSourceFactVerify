-- 0004: per-call tool logging.
--
-- Until now only the counts (items.search_calls / fetch_calls) and an empty
-- item_cost_logs row survived, so nobody could answer "what did we query, what
-- did we fetch, and what did it cost" — the exact questions behind the tool
-- cost analysis in manual/replay-report.md §14.
--
-- One row per upstream tool invocation. A cache hit is recorded too: it is the
-- only way to prove the cache is working and to measure what it saves.
CREATE TABLE IF NOT EXISTS tool_call_logs (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id      BIGINT UNSIGNED NOT NULL,
  user_id      BIGINT UNSIGNED NOT NULL,
  kind         VARCHAR(16)     NOT NULL,              -- search | fetch
  target       VARCHAR(1024)   NOT NULL DEFAULT '',   -- query (search) or url (fetch)
  target_hash  CHAR(64)        NOT NULL DEFAULT '',   -- sha256 of the normalised target
  domain       VARCHAR(255)    NOT NULL DEFAULT '',   -- fetch only; empty for search
  from_cache   TINYINT(1)      NOT NULL DEFAULT 0,
  result_count INT             NOT NULL DEFAULT 0,    -- search: hits; fetch: 1
  chars_out    INT             NOT NULL DEFAULT 0,    -- characters handed to the model
  latency_ms   INT             NOT NULL DEFAULT 0,
  error_code   VARCHAR(48)     NOT NULL DEFAULT '',
  created_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_tool_item (item_id),
  KEY idx_tool_kind_time (kind, created_at),
  KEY idx_tool_hash (target_hash),
  KEY idx_tool_domain (domain)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Cost is split so a reader can tell tool spend from model spend without
-- re-deriving it from two tables. est_cost_micros stays the total.
ALTER TABLE item_cost_logs
  ADD COLUMN tool_cost_micros  BIGINT NOT NULL DEFAULT 0 AFTER fetch_calls,
  ADD COLUMN model_cost_micros BIGINT NOT NULL DEFAULT 0 AFTER tool_cost_micros;
