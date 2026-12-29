-- 平台库 schema。只存元数据/统计/脱敏片段，不存任何采样明文。

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    display_name  TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL CHECK (role IN ('admin','operator','reviewer','auditor')),
    disabled      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS datasources (
    id               BIGSERIAL PRIMARY KEY,
    name             TEXT NOT NULL UNIQUE,
    kind             TEXT NOT NULL CHECK (kind IN ('direct_mysql','direct_pg','archery')),
    host             TEXT NOT NULL DEFAULT '',
    port             INT NOT NULL DEFAULT 0,
    username         TEXT NOT NULL DEFAULT '',
    credential_enc   BYTEA,              -- AES-256-GCM 密文（密码/token）
    base_url         TEXT NOT NULL DEFAULT '',   -- archery 通道
    extra            JSONB NOT NULL DEFAULT '{}', -- archery: instances 过滤等
    last_test_at     TIMESTAMPTZ,
    last_test_ok     BOOLEAN,
    last_test_msg    TEXT NOT NULL DEFAULT '',
    created_by       BIGINT REFERENCES users(id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS scan_tasks (
    id              BIGSERIAL PRIMARY KEY,
    datasource_id   BIGINT NOT NULL REFERENCES datasources(id),
    name            TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending','expanding','running','done','failed','cancelled')),
    db_include      TEXT NOT NULL DEFAULT '',
    db_exclude      TEXT NOT NULL DEFAULT '',
    enable_sampling BOOLEAN NOT NULL DEFAULT TRUE,
    sample_rows     INT NOT NULL DEFAULT 200,
    min_confidence  DOUBLE PRECISION NOT NULL DEFAULT 0.30,
    total_jobs      INT NOT NULL DEFAULT 0,
    done_jobs       INT NOT NULL DEFAULT 0,
    failed_jobs     INT NOT NULL DEFAULT 0,
    error           TEXT NOT NULL DEFAULT '',
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at     TIMESTAMPTZ
);

-- kind='expand' 为任务展开子任务（列库列表→生成表级 job）；kind='table' 为表级扫描。
CREATE TABLE IF NOT EXISTS scan_jobs (
    id            BIGSERIAL PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES scan_tasks(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('expand','table')),
    instance      TEXT NOT NULL DEFAULT '',
    db_name       TEXT NOT NULL DEFAULT '',
    table_name    TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending','running','done','failed','cancelled')),
    worker_id     TEXT NOT NULL DEFAULT '',
    lease_until   TIMESTAMPTZ,
    attempts      INT NOT NULL DEFAULT 0,
    error         TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_jobs_claim ON scan_jobs (status, lease_until);
CREATE INDEX IF NOT EXISTS idx_jobs_task ON scan_jobs (task_id);

CREATE TABLE IF NOT EXISTS asset_tables (
    id          BIGSERIAL PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES scan_tasks(id) ON DELETE CASCADE,
    instance    TEXT NOT NULL,
    db_name     TEXT NOT NULL,
    table_name  TEXT NOT NULL,
    comment     TEXT NOT NULL DEFAULT '',
    column_count INT NOT NULL DEFAULT 0,
    ddl_error   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_asset_tables_task ON asset_tables (task_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_asset_tables ON asset_tables (task_id, instance, db_name, table_name);

CREATE TABLE IF NOT EXISTS asset_columns (
    id            BIGSERIAL PRIMARY KEY,
    asset_table_id BIGINT NOT NULL REFERENCES asset_tables(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    col_type      TEXT NOT NULL,
    base_type     TEXT NOT NULL,
    length        INT,
    nullable      BOOLEAN NOT NULL DEFAULT TRUE,
    key           TEXT NOT NULL DEFAULT '',
    comment       TEXT NOT NULL DEFAULT '',
    ordinal       INT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_asset_columns_table ON asset_columns (asset_table_id);

CREATE TABLE IF NOT EXISTS findings (
    id               BIGSERIAL PRIMARY KEY,
    task_id          BIGINT NOT NULL REFERENCES scan_tasks(id) ON DELETE CASCADE,
    instance         TEXT NOT NULL,
    db_name          TEXT NOT NULL,
    table_name       TEXT NOT NULL,
    table_comment    TEXT NOT NULL DEFAULT '',
    column_name      TEXT NOT NULL,
    col_type         TEXT NOT NULL DEFAULT '',
    length           INT,
    nullable         BOOLEAN NOT NULL DEFAULT TRUE,
    key              TEXT NOT NULL DEFAULT '',
    comment          TEXT NOT NULL DEFAULT '',
    rule_id          TEXT NOT NULL,
    rule_name        TEXT NOT NULL,
    gb_l1            TEXT NOT NULL,
    gb_l2            TEXT NOT NULL,
    sensitive_pi     BOOLEAN NOT NULL DEFAULT FALSE,
    gb_level         TEXT NOT NULL,
    gb_general_level INT,
    jrt0197_level    TEXT NOT NULL DEFAULT '',
    floor_basis      TEXT NOT NULL DEFAULT '',
    confidence       DOUBLE PRECISION NOT NULL,
    status           TEXT NOT NULL,
    evidence         TEXT NOT NULL DEFAULT '',
    fragments        TEXT NOT NULL DEFAULT '',   -- 仅脱敏片段，≤2 条/字段
    alternatives     TEXT NOT NULL DEFAULT '',
    basis            TEXT NOT NULL DEFAULT '',
    review_status    TEXT NOT NULL DEFAULT 'none'
                     CHECK (review_status IN ('none','pending','confirmed','rejected','regraded')),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_findings_task ON findings (task_id);
CREATE INDEX IF NOT EXISTS idx_findings_review ON findings (review_status);
CREATE INDEX IF NOT EXISTS idx_findings_rule ON findings (rule_id);

CREATE TABLE IF NOT EXISTS reviews (
    id          BIGSERIAL PRIMARY KEY,
    finding_id  BIGINT NOT NULL REFERENCES findings(id) ON DELETE CASCADE,
    reviewer_id BIGINT REFERENCES users(id),
    action      TEXT NOT NULL CHECK (action IN ('confirm','reject','regrade')),
    new_level   INT,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_reviews_finding ON reviews (finding_id);

CREATE TABLE IF NOT EXISTS gaps (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES scan_tasks(id) ON DELETE CASCADE,
    instance   TEXT NOT NULL DEFAULT '',
    db_name    TEXT NOT NULL DEFAULT '',
    table_name TEXT NOT NULL DEFAULT '',
    stage      TEXT NOT NULL,
    reason     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_gaps_task ON gaps (task_id);

CREATE TABLE IF NOT EXISTS audit_log (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT,
    username   TEXT NOT NULL DEFAULT '',
    action     TEXT NOT NULL,
    target     TEXT NOT NULL DEFAULT '',
    detail     JSONB NOT NULL DEFAULT '{}',
    ip         TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_audit_time ON audit_log (created_at DESC);

CREATE TABLE IF NOT EXISTS rule_settings (
    rule_id TEXT PRIMARY KEY,
    enabled BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE IF NOT EXISTS reports (
    id         BIGSERIAL PRIMARY KEY,
    task_id    BIGINT NOT NULL REFERENCES scan_tasks(id) ON DELETE CASCADE,
    file_path  TEXT NOT NULL,
    file_size  BIGINT NOT NULL DEFAULT 0,
    created_by BIGINT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);