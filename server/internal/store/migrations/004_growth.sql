-- 004 增长能力：任务结果对比 / 批量复核 / Webhook 通知 / 登录防护配套
-- 任务终态通知认领标记（多 worker 原子抢占，不重复推送）
ALTER TABLE scan_tasks ADD COLUMN IF NOT EXISTS notified_at TIMESTAMPTZ;

-- 通用平台设置（key-value，value 存 JSON）
CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);