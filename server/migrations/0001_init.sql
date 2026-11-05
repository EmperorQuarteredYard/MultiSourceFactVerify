-- 0001_init.sql — v0.0.5 全量表结构（见 docs/design/02 §4），PostgreSQL 17 方言（ADR-040）。
-- 约定：主键 bigint GENERATED ALWAYS AS IDENTITY；时间 timestamptz（统一 UTC，应用层写 UTC）；
--       枚举 varchar + 应用层校验；布尔用 boolean；长文本列不建索引。
-- MySQL 版已移入 migrations/mysql-archive/，只作历史参考，不再执行。

CREATE TABLE IF NOT EXISTS schema_migrations (
  version    text        NOT NULL PRIMARY KEY,
  applied_at timestamptz NOT NULL DEFAULT now()
);

-- updated_at 由触发器维护：PG 没有 MySQL 的 ON UPDATE CURRENT_TIMESTAMP。
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE IF NOT EXISTS users (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id       varchar(32)     NOT NULL,
  email           varchar(255)    NOT NULL,
  password_hash   varchar(255)    NOT NULL,
  authority       varchar(24)     NOT NULL DEFAULT 'basic',
  status          varchar(24)     NOT NULL DEFAULT 'active',
  credit_balance  int             NOT NULL DEFAULT 0,
  registered_via  varchar(24)     NOT NULL DEFAULT 'public',
  upgraded_at     timestamptz     NULL,
  created_at      timestamptz     NOT NULL DEFAULT now(),
  updated_at      timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_users_public_id UNIQUE (public_id),
  CONSTRAINT uk_users_email UNIQUE (email)
);
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS system_config (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  cfg_key      varchar(128)    NOT NULL,
  value_json   text            NOT NULL,
  updated_by   varchar(64)     NOT NULL DEFAULT '',
  updated_at   timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_system_config_key UNIQUE (cfg_key)
);

CREATE TABLE IF NOT EXISTS invite_codes (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code        varchar(64)     NOT NULL,
  max_uses    int             NOT NULL DEFAULT 1,
  used_count  int             NOT NULL DEFAULT 0,
  expires_at  timestamptz     NULL,
  status      varchar(24)     NOT NULL DEFAULT 'active',
  note        varchar(255)    NOT NULL DEFAULT '',
  created_at  timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_invite_codes_code UNIQUE (code)
);

CREATE TABLE IF NOT EXISTS invite_code_usages (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  code_id     bigint          NOT NULL,
  user_id     bigint          NOT NULL,
  used_at     timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_invite_usage_code ON invite_code_usages (code_id);
CREATE INDEX idx_invite_usage_user ON invite_code_usages (user_id);

CREATE TABLE IF NOT EXISTS signup_risk_events (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email_domain  varchar(255)    NOT NULL DEFAULT '',
  ip_hash       varchar(64)     NOT NULL DEFAULT '',
  result        varchar(24)     NOT NULL,
  reason        varchar(255)    NOT NULL DEFAULT '',
  created_at    timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_signup_risk_created ON signup_risk_events (created_at);
CREATE INDEX idx_signup_risk_ip ON signup_risk_events (ip_hash);

CREATE TABLE IF NOT EXISTS api_keys (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id       bigint          NOT NULL,
  public_id     varchar(32)     NOT NULL,
  key_prefix    varchar(32)     NOT NULL,
  key_hash      char(64)        NOT NULL,
  note          varchar(255)    NOT NULL DEFAULT '',
  status        varchar(24)     NOT NULL DEFAULT 'active',
  last_used_at  timestamptz     NULL,
  created_at    timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_api_keys_hash UNIQUE (key_hash),
  CONSTRAINT uk_api_keys_public_id UNIQUE (public_id)
);
CREATE INDEX idx_api_keys_user ON api_keys (user_id);

CREATE TABLE IF NOT EXISTS credit_ledger (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id        bigint          NOT NULL,
  delta          int             NOT NULL,
  balance_after  int             NOT NULL,
  type           varchar(24)     NOT NULL,
  ref_type       varchar(24)     NOT NULL DEFAULT '',
  ref_id         varchar(64)     NOT NULL DEFAULT '',
  note           varchar(255)    NOT NULL DEFAULT '',
  created_at     timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_credit_ledger_user_time ON credit_ledger (user_id, created_at);

CREATE TABLE IF NOT EXISTS consume_records (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  api_key_id  bigint          NULL,
  user_id     bigint          NOT NULL,
  task_id     bigint          NOT NULL,
  item_id     bigint          NOT NULL,
  attempt     int             NOT NULL,
  rigor       varchar(24)     NOT NULL,
  units       int             NOT NULL,
  created_at  timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_consume_item UNIQUE (item_id, attempt)
);
CREATE INDEX idx_consume_key_time ON consume_records (api_key_id, created_at);
CREATE INDEX idx_consume_user_time ON consume_records (user_id, created_at);

CREATE TABLE IF NOT EXISTS tasks (
  id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_id         varchar(64)     NOT NULL,
  user_id           bigint          NOT NULL,
  source            varchar(24)     NOT NULL,
  external_task_id  varchar(128)    NOT NULL,
  status            varchar(24)     NOT NULL DEFAULT 'created',
  rigor             varchar(24)     NOT NULL DEFAULT 'full',
  prompt_version    varchar(64)     NOT NULL DEFAULT '',
  total_items       int             NOT NULL DEFAULT 0,
  created_at        timestamptz     NOT NULL DEFAULT now(),
  updated_at        timestamptz     NOT NULL DEFAULT now(),
  finished_at       timestamptz     NULL,
  CONSTRAINT uk_tasks_user_ext UNIQUE (user_id, source, external_task_id),
  CONSTRAINT uk_tasks_public_id UNIQUE (public_id)
);
CREATE INDEX idx_tasks_user_created ON tasks (user_id, created_at);
CREATE TRIGGER trg_tasks_updated_at BEFORE UPDATE ON tasks
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS xlsx_uploads (
  id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  task_id        bigint          NOT NULL,
  file_name      varchar(255)    NOT NULL DEFAULT '',
  sheet_name     varchar(255)    NOT NULL DEFAULT '',
  headers_json   text            NOT NULL,
  mapping_json   text            NOT NULL,
  object_key     varchar(512)    NOT NULL DEFAULT '',
  total_rows     int             NOT NULL DEFAULT 0,
  kept_rows      int             NOT NULL DEFAULT 0,
  created_at     timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_xlsx_task ON xlsx_uploads (task_id);

-- attempt: 0 = 当前版本，>= 1 = 历史版本（02 §2.3，Q18）。
-- deleted_at: 用户主动删除的唯一判据；NULL 表示未删除。
CREATE TABLE IF NOT EXISTS items (
  id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  public_item_id       varchar(64)     NOT NULL,
  user_id              bigint          NOT NULL,
  task_id              bigint          NOT NULL,
  fact_id              varchar(128)    NOT NULL,
  attempt              int             NOT NULL DEFAULT 0,
  deleted_at           timestamptz     NULL,
  row_seq              int             NOT NULL DEFAULT 0,
  claim_text           text            NOT NULL,
  workflow             varchar(32)     NOT NULL DEFAULT 'pending',
  status               varchar(24)     NOT NULL DEFAULT 'queued',
  adoption_status      varchar(24)     NOT NULL DEFAULT '',
  rewritten_claim      text            NULL,
  illusion_json        text            NULL,
  explanation_raw      text            NULL,
  explanation          text            NULL,
  prompt_version       varchar(64)     NOT NULL DEFAULT '',
  rigor                varchar(24)     NOT NULL DEFAULT 'full',
  provider             varchar(32)     NOT NULL DEFAULT '',
  version              int             NOT NULL DEFAULT 1,
  retry_count          int             NOT NULL DEFAULT 0,
  manual_retry_count   int             NOT NULL DEFAULT 0,
  search_calls         int             NOT NULL DEFAULT 0,
  fetch_calls          int             NOT NULL DEFAULT 0,
  tokens_total         int             NOT NULL DEFAULT 0,
  budget_exhausted     boolean         NOT NULL DEFAULT false,
  manual_override_json text            NULL,
  last_error_code      varchar(48)     NOT NULL DEFAULT '',
  last_error_class     varchar(24)     NOT NULL DEFAULT '',
  created_at           timestamptz     NOT NULL DEFAULT now(),
  updated_at           timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_items_user_task_fact UNIQUE (user_id, task_id, fact_id, attempt),
  CONSTRAINT uk_items_public_item_id UNIQUE (public_item_id)
);
CREATE INDEX idx_items_task_row ON items (task_id, row_seq);
CREATE INDEX idx_items_current ON items (task_id, attempt, deleted_at);
CREATE INDEX idx_items_status_time ON items (status, created_at);
CREATE INDEX idx_items_user_created ON items (user_id, created_at);
CREATE TRIGGER trg_items_updated_at BEFORE UPDATE ON items
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS evidence_links (
  id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  item_id            bigint          NOT NULL,
  fact_point_seq     int             NOT NULL,
  content_seq        int             NOT NULL,
  content_id         varchar(32)     NOT NULL,
  url                varchar(1024)   NOT NULL,
  url_hash           char(64)        NOT NULL,
  url_norm           varchar(1024)   NOT NULL DEFAULT '',
  domain             varchar(255)    NOT NULL DEFAULT '',
  argument           text            NOT NULL,
  raw_key_text_json  text            NOT NULL,
  authority          boolean         NOT NULL DEFAULT false,
  authority_basis    varchar(24)     NOT NULL DEFAULT 'model',
  feedback           varchar(24)     NOT NULL DEFAULT 'unreviewed',
  page_state         varchar(24)     NOT NULL DEFAULT 'unchecked',
  hit_result         varchar(24)     NOT NULL DEFAULT 'n/a',
  created_at         timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_evidence_item ON evidence_links (item_id, fact_point_seq, content_seq);
CREATE INDEX idx_evidence_url_hash ON evidence_links (url_hash);
CREATE INDEX idx_evidence_domain ON evidence_links (domain);

CREATE TABLE IF NOT EXISTS feedback_history (
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  evidence_link_id bigint          NOT NULL,
  from_value       varchar(24)     NOT NULL DEFAULT '',
  to_value         varchar(24)     NOT NULL,
  reason           varchar(24)     NOT NULL DEFAULT 'manual',
  operator         varchar(64)     NOT NULL DEFAULT '',
  created_at       timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_feedback_link ON feedback_history (evidence_link_id);

CREATE TABLE IF NOT EXISTS item_results (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  item_id         bigint          NOT NULL,
  adoption_status varchar(24)     NOT NULL,
  explanation     text            NOT NULL,
  links_json      text            NOT NULL,
  rewritten_claim text            NULL,
  created_at      timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_item_results_item ON item_results (item_id);

CREATE TABLE IF NOT EXISTS item_cost_logs (
  id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  item_id           bigint          NOT NULL,
  provider          varchar(32)     NOT NULL DEFAULT '',
  search_calls      int             NOT NULL DEFAULT 0,
  fetch_calls       int             NOT NULL DEFAULT 0,
  tokens_in         int             NOT NULL DEFAULT 0,
  tokens_out        int             NOT NULL DEFAULT 0,
  est_cost_micros   bigint          NOT NULL DEFAULT 0,
  created_at        timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_item_cost_item ON item_cost_logs (item_id);

CREATE TABLE IF NOT EXISTS retry_quota_usage (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  user_id     bigint          NOT NULL,
  usage_date  date            NOT NULL,
  used_count  int             NOT NULL DEFAULT 0,
  created_at  timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_retry_quota_user_day UNIQUE (user_id, usage_date)
);

CREATE TABLE IF NOT EXISTS model_call_logs (
  id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  trace_id          varchar(64)     NOT NULL DEFAULT '',
  item_id           bigint          NULL,
  provider          varchar(32)     NOT NULL,
  model             varchar(128)    NOT NULL DEFAULT '',
  prompt_version    varchar(64)     NOT NULL DEFAULT '',
  server_version    varchar(32)     NOT NULL DEFAULT '',
  status_code       int             NOT NULL DEFAULT 0,
  latency_ms        int             NOT NULL DEFAULT 0,
  tokens_in         int             NOT NULL DEFAULT 0,
  tokens_out        int             NOT NULL DEFAULT 0,
  retry_count       int             NOT NULL DEFAULT 0,
  error_code        varchar(48)     NOT NULL DEFAULT '',
  response_digest   varchar(1024)   NOT NULL DEFAULT '',
  created_at        timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_calllog_version_time ON model_call_logs (prompt_version, server_version, created_at);
CREATE INDEX idx_calllog_item ON model_call_logs (item_id);

CREATE TABLE IF NOT EXISTS provider_quota_snapshots (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  provider    varchar(32)     NOT NULL,
  model       varchar(128)    NOT NULL DEFAULT '',
  window_kind varchar(16)     NOT NULL,
  percent     int             NOT NULL DEFAULT 0,
  status      varchar(24)     NOT NULL DEFAULT '',
  resets_at   timestamptz     NULL,
  source      varchar(16)     NOT NULL DEFAULT 'api',
  raw_json    text            NOT NULL,
  checked_at  timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_quota_provider_time ON provider_quota_snapshots (provider, checked_at);

CREATE TABLE IF NOT EXISTS error_events (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  trace_id        varchar(64)     NOT NULL DEFAULT '',
  code            varchar(48)     NOT NULL,
  class           varchar(24)     NOT NULL,
  task_id         bigint          NULL,
  item_id         bigint          NULL,
  cause           text            NOT NULL,
  diagnosis_json  text            NOT NULL,
  created_at      timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_error_events_time ON error_events (created_at);
CREATE INDEX idx_error_events_code ON error_events (code, created_at);

CREATE TABLE IF NOT EXISTS prompt_versions (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  version      varchar(64)     NOT NULL,
  status       varchar(24)     NOT NULL DEFAULT 'draft',
  blocks_json  text            NOT NULL,
  gray_ratio   int             NOT NULL DEFAULT 0,
  created_by   varchar(64)     NOT NULL DEFAULT '',
  note         varchar(255)    NOT NULL DEFAULT '',
  created_at   timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_prompt_version UNIQUE (version)
);

CREATE TABLE IF NOT EXISTS domain_rules (
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  domain           varchar(255)    NOT NULL,
  kind             varchar(16)     NOT NULL,
  source           varchar(24)     NOT NULL DEFAULT 'manual',
  sample_count     int             NOT NULL DEFAULT 0,
  unrelated_ratio  numeric(5,4)    NOT NULL DEFAULT 0,
  status           varchar(24)     NOT NULL DEFAULT 'active',
  updated_by       varchar(64)     NOT NULL DEFAULT '',
  updated_at       timestamptz     NOT NULL DEFAULT now(),
  CONSTRAINT uk_domain UNIQUE (domain)
);
CREATE INDEX idx_domain_status_ratio ON domain_rules (status, unrelated_ratio);
CREATE TRIGGER trg_domain_rules_updated_at BEFORE UPDATE ON domain_rules
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS audit_logs (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor_type  varchar(24)     NOT NULL DEFAULT 'user',
  actor_id    varchar(64)     NOT NULL DEFAULT '',
  action      varchar(64)     NOT NULL,
  target      varchar(255)    NOT NULL DEFAULT '',
  detail_json text            NOT NULL,
  created_at  timestamptz     NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_time ON audit_logs (created_at);
CREATE INDEX idx_audit_actor ON audit_logs (actor_type, actor_id);
