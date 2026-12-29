// Package store 平台库访问层（pgx + PostgreSQL）。
package store

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type Store struct {
	Pool *pgxpool.Pool
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("解析 DSN: %w", err)
	}
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("连接平台库: %w", err)
	}
	s := &Store{Pool: pool}
	if err := s.Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() { s.Pool.Close() }

// Migrate 幂等执行迁移（schema 全部 IF NOT EXISTS）。
// 用会话级 advisory lock 串行化，避免多 worker 同时启动时并发建表竞态。
func (s *Store) Migrate(ctx context.Context) error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return err
	}
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(436972024)"); err != nil {
		return err
	}
	defer func() { _, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock(436972024)") }()
	for _, e := range entries {
		sqlBytes, err := migrationFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("迁移 %s: %w", e.Name(), err)
		}
	}
	return nil
}

// --------------------------------------------------------------------------
// 用户
// --------------------------------------------------------------------------

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"display_name"`
	Role         string    `json:"role"`
	Disabled     bool      `json:"disabled"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) CreateUser(ctx context.Context, username, hash, display, role string) (*User, error) {
	u := &User{}
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO users (username, password_hash, display_name, role)
		 VALUES ($1,$2,$3,$4)
		 RETURNING id, username, password_hash, display_name, role, disabled, created_at`,
		username, hash, display, role).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)
	return u, err
}

const userCols = `id, username, password_hash, display_name, role, disabled, created_at`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	u := &User{}
	err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.DisplayName, &u.Role, &u.Disabled, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByName(ctx context.Context, username string) (*User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE username=$1`, username))
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+userCols+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, rows.Err()
}

func (s *Store) SetUserDisabled(ctx context.Context, id int64, disabled bool) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET disabled=$2 WHERE id=$1`, id, disabled)
	return err
}

func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

// --------------------------------------------------------------------------
// 数据源
// --------------------------------------------------------------------------

type DataSource struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"`
	Host          string     `json:"host"`
	Port          int        `json:"port"`
	Username      string     `json:"username"`
	CredentialEnc []byte     `json:"-"`
	BaseURL       string     `json:"base_url"`
	Extra         []byte     `json:"extra"` // JSONB 原样
	LastTestAt    *time.Time `json:"last_test_at"`
	LastTestOK    *bool      `json:"last_test_ok"`
	LastTestMsg   string     `json:"last_test_msg"`
	CreatedBy     *int64     `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
}

const dsCols = `id, name, kind, host, port, username, credential_enc, base_url, extra,
	last_test_at, last_test_ok, last_test_msg, created_by, created_at`

func scanDS(row interface{ Scan(...any) error }) (*DataSource, error) {
	d := &DataSource{}
	err := row.Scan(&d.ID, &d.Name, &d.Kind, &d.Host, &d.Port, &d.Username, &d.CredentialEnc,
		&d.BaseURL, &d.Extra, &d.LastTestAt, &d.LastTestOK, &d.LastTestMsg, &d.CreatedBy, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (s *Store) CreateDataSource(ctx context.Context, d *DataSource) (*DataSource, error) {
	return scanDS(s.Pool.QueryRow(ctx,
		`INSERT INTO datasources (name, kind, host, port, username, credential_enc, base_url, extra, created_by)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+dsCols,
		d.Name, d.Kind, d.Host, d.Port, d.Username, d.CredentialEnc, d.BaseURL, d.Extra, d.CreatedBy))
}

func (s *Store) GetDataSource(ctx context.Context, id int64) (*DataSource, error) {
	return scanDS(s.Pool.QueryRow(ctx, `SELECT `+dsCols+` FROM datasources WHERE id=$1`, id))
}

func (s *Store) ListDataSources(ctx context.Context) ([]DataSource, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+dsCols+` FROM datasources ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DataSource
	for rows.Next() {
		d, err := scanDS(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (s *Store) DeleteDataSource(ctx context.Context, id int64) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM datasources WHERE id=$1`, id)
	return err
}

func (s *Store) UpdateTestResult(ctx context.Context, id int64, ok bool, msg string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE datasources SET last_test_at=now(), last_test_ok=$2, last_test_msg=$3 WHERE id=$1`,
		id, ok, msg)
	return err
}

// --------------------------------------------------------------------------
// 审计日志
// --------------------------------------------------------------------------

type AuditEntry struct {
	ID        int64           `json:"id"`
	UserID    *int64          `json:"user_id"`
	Username  string          `json:"username"`
	Action    string          `json:"action"`
	Target    string          `json:"target"`
	Detail    json.RawMessage `json:"detail"`
	IP        string          `json:"ip"`
	CreatedAt time.Time       `json:"created_at"`
}

func (s *Store) InsertAudit(ctx context.Context, userID *int64, username, action, target string, detail []byte, ip string) {
	if len(detail) == 0 {
		detail = []byte("{}")
	}
	_, _ = s.Pool.Exec(ctx,
		`INSERT INTO audit_log (user_id, username, action, target, detail, ip) VALUES ($1,$2,$3,$4,$5,$6)`,
		userID, username, action, target, detail, ip)
}

func (s *Store) ListAudit(ctx context.Context, limit, offset int) ([]AuditEntry, int64, error) {
	var total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.Pool.Query(ctx,
		`SELECT id, user_id, username, action, target, detail, ip, created_at
		 FROM audit_log ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var a AuditEntry
		if err := rows.Scan(&a.ID, &a.UserID, &a.Username, &a.Action, &a.Target, &a.Detail, &a.IP, &a.CreatedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// --------------------------------------------------------------------------
// 规则开关
// --------------------------------------------------------------------------

func (s *Store) DisabledRuleIDs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT rule_id FROM rule_settings WHERE enabled=FALSE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *Store) SetRuleEnabled(ctx context.Context, ruleID string, enabled bool) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO rule_settings (rule_id, enabled) VALUES ($1,$2)
		 ON CONFLICT (rule_id) DO UPDATE SET enabled=EXCLUDED.enabled`, ruleID, enabled)
	return err
}

// --------------------------------------------------------------------------
// 报告记录
// --------------------------------------------------------------------------

type Report struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	FilePath  string    `json:"-"`
	FileSize  int64     `json:"file_size"`
	CreatedBy *int64    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) InsertReport(ctx context.Context, taskID int64, path string, size int64, by *int64) (*Report, error) {
	r := &Report{}
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO reports (task_id, file_path, file_size, created_by) VALUES ($1,$2,$3,$4)
		 RETURNING id, task_id, file_path, file_size, created_by, created_at`,
		taskID, path, size, by).
		Scan(&r.ID, &r.TaskID, &r.FilePath, &r.FileSize, &r.CreatedBy, &r.CreatedAt)
	return r, err
}

func (s *Store) GetReport(ctx context.Context, id int64) (*Report, error) {
	r := &Report{}
	err := s.Pool.QueryRow(ctx,
		`SELECT id, task_id, file_path, file_size, created_by, created_at FROM reports WHERE id=$1`, id).
		Scan(&r.ID, &r.TaskID, &r.FilePath, &r.FileSize, &r.CreatedBy, &r.CreatedAt)
	return r, err
}

func (s *Store) ListReports(ctx context.Context) ([]Report, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, task_id, file_path, file_size, created_by, created_at FROM reports ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Report
	for rows.Next() {
		var r Report
		if err := rows.Scan(&r.ID, &r.TaskID, &r.FilePath, &r.FileSize, &r.CreatedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
