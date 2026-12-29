-- 002 自定义规则：用户可编辑的识别规则（字段名正则 / 注释关键词 / 内容正则）。
CREATE TABLE IF NOT EXISTS custom_rules (
  id BIGSERIAL PRIMARY KEY,
  rule_id TEXT UNIQUE NOT NULL,
  name TEXT NOT NULL,
  category TEXT NOT NULL,
  sensitive_pi BOOLEAN NOT NULL DEFAULT FALSE,
  level SMALLINT NOT NULL CHECK (level BETWEEN 1 AND 4),
  name_regex TEXT NOT NULL DEFAULT '',
  comment_keywords TEXT[] NOT NULL DEFAULT '{}',
  value_regex TEXT NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_by TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);