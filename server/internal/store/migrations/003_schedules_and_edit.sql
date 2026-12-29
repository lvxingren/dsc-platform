-- 003 定时扫描计划 + 识别结果人工更新留痕。

CREATE TABLE IF NOT EXISTS scan_schedules (
  id               BIGSERIAL PRIMARY KEY,
  datasource_id    BIGINT NOT NULL REFERENCES datasources(id) ON DELETE CASCADE,
  name             TEXT NOT NULL DEFAULT '',
  kind             TEXT NOT NULL CHECK (kind IN ('interval','daily')),
  interval_minutes INT NOT NULL DEFAULT 1440,
  daily_time       TEXT NOT NULL DEFAULT '02:00',
  db_include       TEXT NOT NULL DEFAULT '',
  db_exclude       TEXT NOT NULL DEFAULT '',
  enable_sampling  BOOLEAN NOT NULL DEFAULT TRUE,
  sample_rows      INT NOT NULL DEFAULT 200,
  min_confidence   DOUBLE PRECISION NOT NULL DEFAULT 0.30,
  enabled          BOOLEAN NOT NULL DEFAULT TRUE,
  last_run_at      TIMESTAMPTZ,
  next_run_at      TIMESTAMPTZ NOT NULL,
  last_task_id     BIGINT REFERENCES scan_tasks(id) ON DELETE SET NULL,
  created_by       TEXT NOT NULL DEFAULT '',
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_schedules_due ON scan_schedules (next_run_at) WHERE enabled;

-- 人工更新留痕：reviews 增加 edit 动作；findings 记录最后更新人/时间。
ALTER TABLE reviews DROP CONSTRAINT IF EXISTS reviews_action_check;
ALTER TABLE reviews ADD CONSTRAINT reviews_action_check
  CHECK (action IN ('confirm','reject','regrade','edit'));
ALTER TABLE findings ADD COLUMN IF NOT EXISTS updated_by TEXT NOT NULL DEFAULT '';
ALTER TABLE findings ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
ALTER TABLE reviews ADD COLUMN IF NOT EXISTS changes TEXT NOT NULL DEFAULT '';