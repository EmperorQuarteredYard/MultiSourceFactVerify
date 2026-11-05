-- 0004: 调用级工具记录。
--
-- 在此之前只留下计数（items.search_calls / fetch_calls）与一行空的 item_cost_logs，
-- 没人能回答「我们查了什么、抓了什么、花了多少」——正是 docs/design/08 §5 成本分析
-- 要回答的问题。
--
-- 每次上游工具调用一行。缓存命中同样记一行：这是证明缓存生效、衡量它省下多少的
-- 唯一途径。
CREATE TABLE IF NOT EXISTS tool_call_logs (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  item_id      bigint          NOT NULL,
  user_id      bigint          NOT NULL,
  kind         varchar(16)     NOT NULL,              -- search | fetch
  target       varchar(1024)   NOT NULL DEFAULT '',   -- query（search）或 url（fetch）
  target_hash  char(64)        NOT NULL DEFAULT '',   -- 归一化 target 的 sha256
  domain       varchar(255)    NOT NULL DEFAULT '',   -- 仅 fetch；search 为空
  from_cache   boolean         NOT NULL DEFAULT false,
  result_count int             NOT NULL DEFAULT 0,    -- search：命中数；fetch：1
  chars_out    int             NOT NULL DEFAULT 0,    -- 交给模型的字符数
  latency_ms   int             NOT NULL DEFAULT 0,
  error_code   varchar(48)     NOT NULL DEFAULT '',
  created_at   timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_tool_item ON tool_call_logs (item_id);
CREATE INDEX idx_tool_kind_time ON tool_call_logs (kind, created_at);
CREATE INDEX idx_tool_hash ON tool_call_logs (target_hash);
CREATE INDEX idx_tool_domain ON tool_call_logs (domain);

-- 成本拆分：让读者不必从两张表反推工具花费与模型花费。est_cost_micros 仍是总额。
ALTER TABLE item_cost_logs
  ADD COLUMN tool_cost_micros  bigint NOT NULL DEFAULT 0,
  ADD COLUMN model_cost_micros bigint NOT NULL DEFAULT 0;
