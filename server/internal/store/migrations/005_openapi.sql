-- 005: Open API 能力对外输出 —— API Key 凭据表。
-- Key 仅存 SHA-256 哈希与前缀（展示用），明文只在创建时返回一次。
CREATE TABLE IF NOT EXISTS api_keys (
    id           BIGSERIAL PRIMARY KEY,
    name         TEXT NOT NULL,
    key_hash     TEXT NOT NULL UNIQUE,
    key_prefix   TEXT NOT NULL,
    created_by   TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    calls        BIGINT NOT NULL DEFAULT 0
);