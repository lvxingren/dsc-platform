package store

// Open API 凭据与对外查询：API Key 仅存哈希，明文创建时一次性返回。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type APIKey struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	Calls      int64      `json:"calls"`
}

// HashKey 凭据哈希口径：SHA-256 hex。
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *Store) CreateAPIKey(ctx context.Context, name, keyHash, prefix, createdBy string) (*APIKey, error) {
	k := &APIKey{Name: name, KeyPrefix: prefix, CreatedBy: createdBy}
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO api_keys (name, key_hash, key_prefix, created_by) VALUES ($1,$2,$3,$4)
		 RETURNING id, created_at`, name, keyHash, prefix, createdBy).Scan(&k.ID, &k.CreatedAt)
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, name, key_prefix, created_by, created_at, revoked_at, last_used_at, calls
		 FROM api_keys ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.CreatedBy, &k.CreatedAt, &k.RevokedAt, &k.LastUsedAt, &k.Calls); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPIKey(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE api_keys SET revoked_at=now() WHERE id=$1 AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("Key 不存在或已吊销")
	}
	return nil
}

// LookupAPIKey 按哈希查有效 Key；不存在/已吊销返回 nil, nil。
func (s *Store) LookupAPIKey(ctx context.Context, keyHash string) (*APIKey, error) {
	var k APIKey
	err := s.Pool.QueryRow(ctx,
		`SELECT id, name, key_prefix, created_by, created_at, revoked_at, last_used_at, calls
		 FROM api_keys WHERE key_hash=$1 AND revoked_at IS NULL`, keyHash).
		Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.CreatedBy, &k.CreatedAt, &k.RevokedAt, &k.LastUsedAt, &k.Calls)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &k, nil
}

// TouchAPIKey 调用计数与最近使用时间（每次认证通过后）。
func (s *Store) TouchAPIKey(ctx context.Context, id int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE api_keys SET calls=calls+1, last_used_at=now() WHERE id=$1`, id)
	return err
}

// GetLatestFinding 按库表字段精确取最近一次扫描的分级标签（导出贴标高频查询）。
func (s *Store) GetLatestFinding(ctx context.Context, instance, db, table, column string) (*Finding, error) {
	fd, err := scanFinding(s.Pool.QueryRow(ctx,
		`SELECT `+findingCols+` FROM findings
		 WHERE instance=$1 AND db_name=$2 AND table_name=$3 AND column_name=$4
		 ORDER BY id DESC LIMIT 1`, instance, db, table, column))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return fd, err
}
