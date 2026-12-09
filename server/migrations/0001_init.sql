-- 0001_init.sql — 业务表与 rag schema（docs/design/00 §4）
-- 约定：主键 bigint identity；对外标识 public_id + 唯一索引；枚举 varchar(24)；
-- 结构化字段 jsonb；软删 deleted_at；时间 timestamptz（UTC）。只增不改。

CREATE EXTENSION IF NOT EXISTS vector;
CREATE SCHEMA IF NOT EXISTS rag;

CREATE TABLE users (
    id                          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id                   varchar(32)  NOT NULL UNIQUE,
    email                       varchar(254) NOT NULL UNIQUE,
    password_hash               text         NOT NULL,
    authority                   varchar(24)  NOT NULL DEFAULT 'basic',
    role                        varchar(24)  NOT NULL DEFAULT 'user',
    status                      varchar(24)  NOT NULL DEFAULT 'active',
    credit_balance              bigint       NOT NULL DEFAULT 0 CHECK (credit_balance >= 0),
    registered_via              varchar(24)  NOT NULL DEFAULT 'public',
    default_rigor               varchar(16)  NOT NULL DEFAULT 'full',
    low_credit_warn_absolute    integer,
    low_credit_alert_enabled    boolean      NOT NULL DEFAULT true,
    upgraded_at                 timestamptz,
    created_at                  timestamptz  NOT NULL DEFAULT now(),
    updated_at                  timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         bigint      NOT NULL,
    jti_hash        char(64)    NOT NULL UNIQUE,
    family_id       char(32)    NOT NULL,
    issued_at       timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    revoked_at      timestamptz,
    replaced_by     char(64),
    user_agent_hash char(64),
    ip_hash         char(64)
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens(user_id, family_id);

CREATE TABLE password_reset_tokens (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint      NOT NULL,
    token_hash  char(64)    NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE api_keys (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      bigint      NOT NULL,
    public_id    varchar(32) NOT NULL UNIQUE,
    key_prefix   varchar(16) NOT NULL,
    key_hash     char(64)    NOT NULL UNIQUE,
    note         varchar(64) NOT NULL DEFAULT '',
    status       varchar(24) NOT NULL DEFAULT 'active',
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_api_keys_user ON api_keys(user_id);

CREATE TABLE invite_codes (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code       varchar(32) NOT NULL UNIQUE,
    status     varchar(24) NOT NULL DEFAULT 'active',
    max_uses   integer     NOT NULL DEFAULT 1,
    used_count integer     NOT NULL DEFAULT 0,
    expires_at timestamptz,
    note       varchar(200) NOT NULL DEFAULT '',
    created_by bigint,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invite_code_usages (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    invite_code_id bigint      NOT NULL,
    user_id        bigint      NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE credit_ledger (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       bigint      NOT NULL,
    delta         bigint      NOT NULL,
    balance_after bigint      NOT NULL,
    type          varchar(24) NOT NULL,
    ref_type      varchar(24) NOT NULL DEFAULT '',
    ref_id        varchar(64) NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_credit_ledger_user ON credit_ledger(user_id, id DESC);

CREATE TABLE consume_records (
    id                  bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    api_key_id          bigint,
    user_id             bigint      NOT NULL,
    batch_id            varchar(64) NOT NULL,
    annotation_task_id  bigint      NOT NULL,
    attempt             integer     NOT NULL,
    rigor               varchar(16) NOT NULL,
    units               integer     NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (annotation_task_id, attempt)
);
CREATE INDEX idx_consume_records_user ON consume_records(user_id, id DESC);

CREATE TABLE orders (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id   varchar(32) NOT NULL UNIQUE,
    user_id     bigint      NOT NULL,
    amount_yuan integer     NOT NULL,
    credits     integer     NOT NULL,
    channel     varchar(24) NOT NULL DEFAULT '',
    status      varchar(24) NOT NULL DEFAULT 'pending',
    paid_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE annotation_batches (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id          bigint      NOT NULL,
    public_id         varchar(32) NOT NULL UNIQUE,
    batch_id          varchar(64) NOT NULL,
    batch_name        varchar(64) NOT NULL,
    stage             varchar(24) NOT NULL DEFAULT 'running',
    rigor             varchar(16) NOT NULL DEFAULT 'full',
    total_tasks       integer     NOT NULL DEFAULT 0,
    queue_length      integer     NOT NULL DEFAULT 20,
    preload_size      integer     NOT NULL DEFAULT 3,
    metadata_json     jsonb,
    last_pause_reason varchar(32),
    finished_at       timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (owner_id, batch_id),
    UNIQUE (owner_id, batch_name)
);

CREATE TABLE annotation_tasks (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id          varchar(32) NOT NULL UNIQUE,
    owner_id           bigint      NOT NULL,
    batch_id           varchar(64) NOT NULL,
    fact_id            varchar(64) NOT NULL,
    task_text          text        NOT NULL,
    row_seq            integer,
    workflow           varchar(32) NOT NULL DEFAULT 'pending',
    stage              varchar(24) NOT NULL DEFAULT 'verify',
    status             varchar(24) NOT NULL DEFAULT 'verify_queued',
    prompt_version     varchar(32) NOT NULL DEFAULT '',
    retry_count        integer     NOT NULL DEFAULT 0,
    manual_retry_count integer     NOT NULL DEFAULT 0,
    current_attempt    integer     NOT NULL DEFAULT 0,
    last_error_code    varchar(32),
    deleted_at         timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uq_annotation_tasks_owner_batch_fact
    ON annotation_tasks(owner_id, batch_id, fact_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_annotation_tasks_batch_seq ON annotation_tasks(batch_id, row_seq);
CREATE INDEX idx_annotation_tasks_status ON annotation_tasks(status, created_at);
CREATE INDEX idx_annotation_tasks_owner ON annotation_tasks(owner_id, created_at);

CREATE TABLE verify_results (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    annotation_task_id bigint      NOT NULL,
    attempt            integer     NOT NULL DEFAULT 0,
    public_id          varchar(32) NOT NULL UNIQUE,
    source             varchar(24) NOT NULL DEFAULT 'model',
    deleted_at         timestamptz,
    status_snapshot    varchar(24) NOT NULL DEFAULT 'confirm_queued',
    adoption_status    varchar(24),
    rewritten_claim    text        NOT NULL DEFAULT '',
    body_json          jsonb,
    explanation_raw    text        NOT NULL DEFAULT '',
    explanation        text        NOT NULL DEFAULT '',
    explanation_source varchar(24) NOT NULL DEFAULT 'model',
    prompt_version     varchar(32) NOT NULL DEFAULT '',
    rigor              varchar(16) NOT NULL DEFAULT 'full',
    provider           varchar(32) NOT NULL DEFAULT '',
    model              varchar(64) NOT NULL DEFAULT '',
    raw_response       text        NOT NULL DEFAULT '',
    ttft_ms            integer,
    ttaft_ms           integer,
    tokens_per_sec     double precision,
    duration_ms        integer,
    search_calls       integer     NOT NULL DEFAULT 0,
    fetch_calls        integer     NOT NULL DEFAULT 0,
    tokens_total       integer     NOT NULL DEFAULT 0,
    budget_exhausted   boolean     NOT NULL DEFAULT false,
    version            integer     NOT NULL DEFAULT 1,
    created_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (annotation_task_id, attempt)
);
CREATE INDEX idx_verify_results_task ON verify_results(annotation_task_id, attempt, deleted_at);

CREATE TABLE evidence_links (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    result_id        bigint      NOT NULL,
    fact_point_seq   integer     NOT NULL DEFAULT 1,
    content_seq      integer     NOT NULL DEFAULT 1,
    content_id       varchar(32) NOT NULL,
    url              text        NOT NULL,
    url_hash         char(64)    NOT NULL,
    url_norm         text        NOT NULL,
    domain           varchar(253) NOT NULL DEFAULT '',
    argument         text        NOT NULL DEFAULT '',
    raw_key_text_json jsonb,
    authority        boolean     NOT NULL DEFAULT false,
    authority_basis  varchar(24) NOT NULL DEFAULT 'default',
    feedback         varchar(24) NOT NULL DEFAULT 'unreviewed',
    feedback_source  varchar(24) NOT NULL DEFAULT 'model',
    page_state       varchar(24) NOT NULL DEFAULT 'unchecked',
    hit_result       varchar(24) NOT NULL DEFAULT 'n/a'
);
CREATE INDEX idx_evidence_links_result ON evidence_links(result_id, fact_point_seq, content_seq);
CREATE INDEX idx_evidence_links_url_hash ON evidence_links(url_hash);
CREATE INDEX idx_evidence_links_domain ON evidence_links(domain);

CREATE TABLE feedback_history (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    evidence_link_id bigint      NOT NULL,
    from_value       varchar(24) NOT NULL,
    to_value         varchar(24) NOT NULL,
    source           varchar(24) NOT NULL,
    reason           varchar(24) NOT NULL DEFAULT '',
    operator         varchar(32) NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE task_cost_logs (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    annotation_task_id bigint      NOT NULL,
    attempt            integer     NOT NULL,
    prompt_version     varchar(32) NOT NULL DEFAULT '',
    provider           varchar(32) NOT NULL DEFAULT '',
    model              varchar(64) NOT NULL DEFAULT '',
    search_calls       integer     NOT NULL DEFAULT 0,
    fetch_calls        integer     NOT NULL DEFAULT 0,
    tool_cost_micros   bigint      NOT NULL DEFAULT 0,
    model_cost_micros  bigint      NOT NULL DEFAULT 0,
    tokens_in          integer     NOT NULL DEFAULT 0,
    tokens_out         integer     NOT NULL DEFAULT 0,
    ttft_ms            integer,
    ttaft_ms           integer,
    tokens_per_sec     double precision,
    est_cost_micros    bigint      NOT NULL DEFAULT 0,
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_task_cost_logs_task ON task_cost_logs(annotation_task_id, attempt);

CREATE TABLE tool_call_logs (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    annotation_task_id bigint,
    user_id            bigint,
    kind               varchar(24) NOT NULL,
    target             text        NOT NULL DEFAULT '',
    target_hash        char(64),
    domain             varchar(253) NOT NULL DEFAULT '',
    from_cache         boolean     NOT NULL DEFAULT false,
    result_count       integer     NOT NULL DEFAULT 0,
    chars_out          integer     NOT NULL DEFAULT 0,
    latency_ms         integer     NOT NULL DEFAULT 0,
    error_code         varchar(32),
    rag_level          varchar(16),
    page_id            bigint,
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_tool_call_logs_task ON tool_call_logs(annotation_task_id, created_at);
CREATE INDEX idx_tool_call_logs_kind ON tool_call_logs(kind, created_at);

CREATE TABLE model_call_logs (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    trace_id           varchar(32) NOT NULL DEFAULT '',
    annotation_task_id bigint,
    turn_index         integer     NOT NULL DEFAULT 0,
    provider           varchar(32) NOT NULL DEFAULT '',
    model              varchar(64) NOT NULL DEFAULT '',
    protocol           varchar(24) NOT NULL DEFAULT '',
    prompt_version     varchar(32) NOT NULL DEFAULT '',
    server_version     varchar(32) NOT NULL DEFAULT '',
    status_code        integer     NOT NULL DEFAULT 0,
    ttft_ms            integer,
    ttaft_ms           integer,
    tokens_per_sec     double precision,
    latency_ms         integer     NOT NULL DEFAULT 0,
    tokens_in          integer     NOT NULL DEFAULT 0,
    tokens_cached      integer     NOT NULL DEFAULT 0,
    tokens_out         integer     NOT NULL DEFAULT 0,
    retry_count        integer     NOT NULL DEFAULT 0,
    error_code         varchar(32),
    response_digest    text        NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_model_call_logs_attr ON model_call_logs(prompt_version, provider, model, created_at);
CREATE INDEX idx_model_call_logs_task ON model_call_logs(annotation_task_id, turn_index);

CREATE TABLE retry_quota_usage (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint  NOT NULL,
    usage_date date    NOT NULL,
    used_count integer NOT NULL DEFAULT 0,
    UNIQUE (user_id, usage_date)
);

CREATE TABLE provider_quota_snapshots (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    provider   varchar(32) NOT NULL,
    model      varchar(64) NOT NULL DEFAULT '',
    window_kind varchar(16) NOT NULL,
    percent    double precision NOT NULL DEFAULT 0,
    status     varchar(24) NOT NULL DEFAULT 'ok',
    resets_at  timestamptz,
    source     varchar(24) NOT NULL DEFAULT 'api',
    checked_at timestamptz NOT NULL DEFAULT now(),
    raw_json   jsonb
);

CREATE TABLE prompt_versions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    version    varchar(32) NOT NULL UNIQUE,
    status     varchar(24) NOT NULL DEFAULT 'draft',
    blocks_json jsonb      NOT NULL,
    gray_ratio double precision NOT NULL DEFAULT 0,
    note       varchar(200) NOT NULL DEFAULT '',
    created_by bigint,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE domain_rules (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    domain          varchar(253) NOT NULL UNIQUE,
    kind            varchar(24)  NOT NULL DEFAULT 'observe',
    source          varchar(24)  NOT NULL DEFAULT 'manual',
    sample_count    integer      NOT NULL DEFAULT 0,
    unrelated_ratio double precision NOT NULL DEFAULT 0,
    status          varchar(24)  NOT NULL DEFAULT 'active',
    updated_by      bigint,
    updated_at      timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE signup_risk_events (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email_domain varchar(253) NOT NULL,
    ip_hash      char(64),
    result       varchar(24) NOT NULL,
    reason       varchar(200) NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_logs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_type  varchar(24) NOT NULL DEFAULT 'user',
    actor_id    varchar(32) NOT NULL DEFAULT '',
    action      varchar(64) NOT NULL,
    target      varchar(128) NOT NULL DEFAULT '',
    detail_json jsonb,
    ip_hash     char(64),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_logs_action ON audit_logs(action, created_at);

CREATE TABLE system_config (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    key        varchar(64) NOT NULL UNIQUE,
    value_json jsonb       NOT NULL,
    updated_by bigint,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE error_events (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    trace_id           varchar(32) NOT NULL DEFAULT '',
    code               varchar(32) NOT NULL,
    class              varchar(24) NOT NULL,
    batch_id           varchar(64),
    annotation_task_id bigint,
    cause              text        NOT NULL DEFAULT '',
    diagnosis_json     jsonb,
    created_at         timestamptz NOT NULL DEFAULT now()
);

-- ── rag schema（MSFV-knowledge 独占读写，07 §5）─────────────────────────────
CREATE TABLE rag.web_pages (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    url_norm       text        NOT NULL UNIQUE,
    url_hash       char(64)    NOT NULL,
    domain         varchar(253) NOT NULL DEFAULT '',
    title          text        NOT NULL DEFAULT '',
    content        text        NOT NULL DEFAULT '',
    content_chars  integer     NOT NULL DEFAULT 0,
    content_source varchar(24) NOT NULL DEFAULT 'fetch',
    fetch_status   varchar(24) NOT NULL DEFAULT 'ok',
    http_status    integer,
    content_type   varchar(128) NOT NULL DEFAULT '',
    verified_at    timestamptz NOT NULL DEFAULT now(),
    verify_source  varchar(24) NOT NULL DEFAULT 'server_fetch',
    expires_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_rag_web_pages_hash ON rag.web_pages(url_hash);
CREATE INDEX idx_rag_web_pages_domain ON rag.web_pages(domain);
CREATE INDEX idx_rag_web_pages_expires ON rag.web_pages(expires_at);

CREATE TABLE rag.retrieval_vectors (
    id                       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind                     varchar(24) NOT NULL,
    text                     text        NOT NULL,
    text_hash                char(64)    NOT NULL,
    embedding                vector(1024),
    model                    varchar(64) NOT NULL DEFAULT '',
    source_annotation_task_id bigint,
    rigor                    varchar(16) NOT NULL DEFAULT '',
    result_snapshot          jsonb,
    expires_at               timestamptz,
    hit_count                integer     NOT NULL DEFAULT 0,
    last_hit_at              timestamptz,
    created_at               timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, text_hash)
);
CREATE INDEX idx_rag_vectors_hnsw ON rag.retrieval_vectors
    USING hnsw (embedding vector_cosine_ops);

CREATE TABLE rag.vector_page_links (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    vector_id  bigint NOT NULL,
    page_id    bigint NOT NULL,
    rank_score double precision NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (vector_id, page_id)
);

-- ── system_config 初始值（运行期可由管理端热更新）────────────────────────────
INSERT INTO system_config(key, value_json) VALUES
    ('public_signup_enabled', 'false'::jsonb),
    ('require_invite_code', 'true'::jsonb),
    ('max_search_per_task', '3'::jsonb),
    ('max_fetch_per_task', '12'::jsonb),
    ('fetch_text_max_chars', '8000'::jsonb),
    ('max_tokens_per_task', '32768'::jsonb),
    ('price_full', '5'::jsonb),
    ('price_norm', '4'::jsonb),
    ('price_lite', '2'::jsonb),
    ('preview_billing_user_id', 'null'::jsonb)
ON CONFLICT (key) DO NOTHING;
