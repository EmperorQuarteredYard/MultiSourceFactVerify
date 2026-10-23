-- 0001_init.sql — v0.0.5 全量表结构（见 manual/design/02 §4）
-- 约定：主键 BIGINT UNSIGNED AUTO_INCREMENT；时间 DATETIME(3) UTC；枚举 VARCHAR + 应用层校验；
--       utf8mb4 / utf8mb4_0900_ai_ci；长文本列不建索引。
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS schema_migrations (
  version     VARCHAR(128) NOT NULL PRIMARY KEY,
  applied_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS users (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  public_id       VARCHAR(32)     NOT NULL,
  email           VARCHAR(255)    NOT NULL,
  password_hash   VARCHAR(255)    NOT NULL,
  authority       VARCHAR(24)     NOT NULL DEFAULT 'basic',
  status          VARCHAR(24)     NOT NULL DEFAULT 'active',
  credit_balance  INT             NOT NULL DEFAULT 0,
  registered_via  VARCHAR(24)     NOT NULL DEFAULT 'public',
  upgraded_at     DATETIME(3)     NULL,
  created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_users_public_id (public_id),
  UNIQUE KEY uk_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS system_config (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  cfg_key      VARCHAR(128)    NOT NULL,
  value_json   TEXT            NOT NULL,
  updated_by   VARCHAR(64)     NOT NULL DEFAULT '',
  updated_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_system_config_key (cfg_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS invite_codes (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  code        VARCHAR(64)     NOT NULL,
  max_uses    INT             NOT NULL DEFAULT 1,
  used_count  INT             NOT NULL DEFAULT 0,
  expires_at  DATETIME(3)     NULL,
  status      VARCHAR(24)     NOT NULL DEFAULT 'active',
  note        VARCHAR(255)    NOT NULL DEFAULT '',
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_invite_codes_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS invite_code_usages (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  code_id     BIGINT UNSIGNED NOT NULL,
  user_id     BIGINT UNSIGNED NOT NULL,
  used_at     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_invite_usage_code (code_id),
  KEY idx_invite_usage_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS signup_risk_events (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  email_domain  VARCHAR(255)    NOT NULL DEFAULT '',
  ip_hash       VARCHAR(64)     NOT NULL DEFAULT '',
  result        VARCHAR(24)     NOT NULL,
  reason        VARCHAR(255)    NOT NULL DEFAULT '',
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_signup_risk_created (created_at),
  KEY idx_signup_risk_ip (ip_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS api_keys (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id       BIGINT UNSIGNED NOT NULL,
  public_id     VARCHAR(32)     NOT NULL,
  key_prefix    VARCHAR(32)     NOT NULL,
  key_hash      CHAR(64)        NOT NULL,
  note          VARCHAR(255)    NOT NULL DEFAULT '',
  status        VARCHAR(24)     NOT NULL DEFAULT 'active',
  last_used_at  DATETIME(3)     NULL,
  created_at    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_api_keys_hash (key_hash),
  UNIQUE KEY uk_api_keys_public_id (public_id),
  KEY idx_api_keys_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS credit_ledger (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id        BIGINT UNSIGNED NOT NULL,
  delta          INT             NOT NULL,
  balance_after  INT             NOT NULL,
  type           VARCHAR(24)     NOT NULL,
  ref_type       VARCHAR(24)     NOT NULL DEFAULT '',
  ref_id         VARCHAR(64)     NOT NULL DEFAULT '',
  note           VARCHAR(255)    NOT NULL DEFAULT '',
  created_at     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_credit_ledger_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS consume_records (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  api_key_id  BIGINT UNSIGNED NULL,
  user_id     BIGINT UNSIGNED NOT NULL,
  task_id     BIGINT UNSIGNED NOT NULL,
  item_id     BIGINT UNSIGNED NOT NULL,
  attempt     INT             NOT NULL,
  rigor       VARCHAR(24)     NOT NULL,
  units       INT             NOT NULL,
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_consume_item (item_id, attempt),
  KEY idx_consume_key_time (api_key_id, created_at),
  KEY idx_consume_user_time (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS tasks (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  public_id         VARCHAR(64)     NOT NULL,
  user_id           BIGINT UNSIGNED NOT NULL,
  source            VARCHAR(24)     NOT NULL,
  external_task_id  VARCHAR(128)    NOT NULL,
  status            VARCHAR(24)     NOT NULL DEFAULT 'created',
  rigor             VARCHAR(24)     NOT NULL DEFAULT 'full',
  prompt_version    VARCHAR(64)     NOT NULL DEFAULT '',
  total_items       INT             NOT NULL DEFAULT 0,
  created_at        DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at        DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  finished_at       DATETIME(3)     NULL,
  UNIQUE KEY uk_tasks_user_ext (user_id, source, external_task_id),
  UNIQUE KEY uk_tasks_public_id (public_id),
  KEY idx_tasks_user_created (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS xlsx_uploads (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  task_id        BIGINT UNSIGNED NOT NULL,
  file_name      VARCHAR(255)    NOT NULL DEFAULT '',
  sheet_name     VARCHAR(255)    NOT NULL DEFAULT '',
  headers_json   TEXT            NOT NULL,
  mapping_json   TEXT            NOT NULL,
  object_key     VARCHAR(512)    NOT NULL DEFAULT '',
  total_rows     INT             NOT NULL DEFAULT 0,
  kept_rows      INT             NOT NULL DEFAULT 0,
  created_at     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_xlsx_task (task_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS items (
  id                  BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  public_item_id      VARCHAR(64)     NOT NULL,
  user_id             BIGINT UNSIGNED NOT NULL,
  task_id             BIGINT UNSIGNED NOT NULL,
  fact_id             VARCHAR(128)    NOT NULL,
  attempt             INT             NOT NULL DEFAULT 1,
  row_seq             INT             NOT NULL DEFAULT 0,
  claim_text          TEXT            NOT NULL,
  workflow            VARCHAR(32)     NOT NULL DEFAULT 'pending',
  status              VARCHAR(24)     NOT NULL DEFAULT 'queued',
  adoption_status     VARCHAR(24)     NOT NULL DEFAULT '',
  rewritten_claim     TEXT            NULL,
  illusion_json       TEXT            NULL,
  explanation_raw     MEDIUMTEXT      NULL,
  explanation         MEDIUMTEXT      NULL,
  prompt_version      VARCHAR(64)     NOT NULL DEFAULT '',
  rigor               VARCHAR(24)     NOT NULL DEFAULT 'full',
  provider            VARCHAR(32)     NOT NULL DEFAULT '',
  version             INT             NOT NULL DEFAULT 1,
  retry_count         INT             NOT NULL DEFAULT 0,
  manual_retry_count  INT             NOT NULL DEFAULT 0,
  search_calls        INT             NOT NULL DEFAULT 0,
  fetch_calls         INT             NOT NULL DEFAULT 0,
  tokens_total        INT             NOT NULL DEFAULT 0,
  budget_exhausted    TINYINT(1)      NOT NULL DEFAULT 0,
  manual_override_json TEXT           NULL,
  last_error_code     VARCHAR(48)     NOT NULL DEFAULT '',
  last_error_class    VARCHAR(24)     NOT NULL DEFAULT '',
  created_at          DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at          DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_items_user_task_fact (user_id, task_id, fact_id, attempt),
  UNIQUE KEY uk_items_public_item_id (public_item_id),
  KEY idx_items_task_row (task_id, row_seq),
  KEY idx_items_status_time (status, created_at),
  KEY idx_items_user_created (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS evidence_links (
  id                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id            BIGINT UNSIGNED NOT NULL,
  fact_point_seq     INT             NOT NULL,
  content_seq        INT             NOT NULL,
  content_id         VARCHAR(32)     NOT NULL,
  url                VARCHAR(1024)   NOT NULL,
  url_hash           CHAR(64)        NOT NULL,
  url_norm           VARCHAR(1024)   NOT NULL DEFAULT '',
  domain             VARCHAR(255)    NOT NULL DEFAULT '',
  argument           TEXT            NOT NULL,
  raw_key_text_json  TEXT            NOT NULL,
  authority          TINYINT(1)      NOT NULL DEFAULT 0,
  authority_basis    VARCHAR(24)     NOT NULL DEFAULT 'model',
  feedback           VARCHAR(24)     NOT NULL DEFAULT 'unreviewed',
  page_state         VARCHAR(24)     NOT NULL DEFAULT 'unchecked',
  hit_result         VARCHAR(24)     NOT NULL DEFAULT 'n/a',
  created_at         DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_evidence_item (item_id, fact_point_seq, content_seq),
  KEY idx_evidence_url_hash (url_hash),
  KEY idx_evidence_domain (domain)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS feedback_history (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  evidence_link_id BIGINT UNSIGNED NOT NULL,
  from_value       VARCHAR(24)     NOT NULL DEFAULT '',
  to_value         VARCHAR(24)     NOT NULL,
  reason           VARCHAR(24)     NOT NULL DEFAULT 'manual',
  operator         VARCHAR(64)     NOT NULL DEFAULT '',
  created_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_feedback_link (evidence_link_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS item_results (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id         BIGINT UNSIGNED NOT NULL,
  adoption_status VARCHAR(24)     NOT NULL,
  explanation     MEDIUMTEXT      NOT NULL,
  links_json      TEXT            NOT NULL,
  rewritten_claim TEXT            NULL,
  created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_item_results_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS item_cost_logs (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  item_id          BIGINT UNSIGNED NOT NULL,
  provider         VARCHAR(32)     NOT NULL DEFAULT '',
  search_calls     INT             NOT NULL DEFAULT 0,
  fetch_calls      INT             NOT NULL DEFAULT 0,
  tokens_in        INT             NOT NULL DEFAULT 0,
  tokens_out       INT             NOT NULL DEFAULT 0,
  est_cost_micros  BIGINT          NOT NULL DEFAULT 0,
  created_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_item_cost_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS retry_quota_usage (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id     BIGINT UNSIGNED NOT NULL,
  usage_date  DATE            NOT NULL,
  used_count  INT             NOT NULL DEFAULT 0,
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_retry_quota_user_day (user_id, usage_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS model_call_logs (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  trace_id         VARCHAR(64)     NOT NULL DEFAULT '',
  item_id          BIGINT UNSIGNED NULL,
  provider         VARCHAR(32)     NOT NULL,
  model            VARCHAR(128)    NOT NULL DEFAULT '',
  prompt_version   VARCHAR(64)     NOT NULL DEFAULT '',
  server_version   VARCHAR(32)     NOT NULL DEFAULT '',
  status_code      INT             NOT NULL DEFAULT 0,
  latency_ms       INT             NOT NULL DEFAULT 0,
  tokens_in        INT             NOT NULL DEFAULT 0,
  tokens_out       INT             NOT NULL DEFAULT 0,
  retry_count      INT             NOT NULL DEFAULT 0,
  error_code       VARCHAR(48)     NOT NULL DEFAULT '',
  response_digest  VARCHAR(1024)   NOT NULL DEFAULT '',
  created_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_calllog_version_time (prompt_version, server_version, created_at),
  KEY idx_calllog_item (item_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS provider_quota_snapshots (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  provider    VARCHAR(32)     NOT NULL,
  model       VARCHAR(128)    NOT NULL DEFAULT '',
  window_kind VARCHAR(16)     NOT NULL,
  percent     INT             NOT NULL DEFAULT 0,
  status      VARCHAR(24)     NOT NULL DEFAULT '',
  resets_at   DATETIME(3)     NULL,
  source      VARCHAR(16)     NOT NULL DEFAULT 'api',
  raw_json    TEXT            NOT NULL,
  checked_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_quota_provider_time (provider, checked_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS error_events (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  trace_id        VARCHAR(64)     NOT NULL DEFAULT '',
  code            VARCHAR(48)     NOT NULL,
  class           VARCHAR(24)     NOT NULL,
  task_id         BIGINT UNSIGNED NULL,
  item_id         BIGINT UNSIGNED NULL,
  cause           TEXT            NOT NULL,
  diagnosis_json  TEXT            NOT NULL,
  created_at      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_error_events_time (created_at),
  KEY idx_error_events_code (code, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS prompt_versions (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  version      VARCHAR(64)     NOT NULL,
  status       VARCHAR(24)     NOT NULL DEFAULT 'draft',
  blocks_json  MEDIUMTEXT      NOT NULL,
  gray_ratio   INT             NOT NULL DEFAULT 0,
  created_by   VARCHAR(64)     NOT NULL DEFAULT '',
  note         VARCHAR(255)    NOT NULL DEFAULT '',
  created_at   DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_prompt_version (version)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS domain_rules (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  domain           VARCHAR(255)    NOT NULL,
  kind             VARCHAR(16)     NOT NULL,
  source           VARCHAR(24)     NOT NULL DEFAULT 'manual',
  sample_count     INT             NOT NULL DEFAULT 0,
  unrelated_ratio  DECIMAL(5,4)    NOT NULL DEFAULT 0,
  status           VARCHAR(24)     NOT NULL DEFAULT 'active',
  updated_by       VARCHAR(64)     NOT NULL DEFAULT '',
  updated_at       DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_domain (domain),
  KEY idx_domain_status_ratio (status, unrelated_ratio)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS audit_logs (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  actor_type  VARCHAR(24)     NOT NULL DEFAULT 'user',
  actor_id    VARCHAR(64)     NOT NULL DEFAULT '',
  action      VARCHAR(64)     NOT NULL,
  target      VARCHAR(255)    NOT NULL DEFAULT '',
  detail_json TEXT            NOT NULL,
  created_at  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_audit_time (created_at),
  KEY idx_audit_actor (actor_type, actor_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
