package connector

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dsc-platform/server/internal/engine"
)

// PGCollector 直连 PostgreSQL。
// 层级口径：实例=服务器，库=真实 database（pg_database），表=schema 限定名（如 public.t_customer）。
// 每个 database 独立连接池（pgx.Conn 非并发安全，worker 并发作业必须用池）。
// 元数据走 information_schema + pg_description；类型归一化到引擎口径。
type PGCollector struct {
	instance string
	host     string
	port     int
	user     string
	password string
	sslmode  string

	mu    sync.Mutex
	pools map[string]*pgxpool.Pool
}

func NewPG(ctx context.Context, instance, host string, port int, user, password, sslmode string) (*PGCollector, error) {
	if sslmode == "" {
		sslmode = "prefer"
	}
	c := &PGCollector{
		instance: instance, host: host, port: port,
		user: user, password: password, sslmode: sslmode,
		pools: map[string]*pgxpool.Pool{},
	}
	// 目录连接（postgres 维护库）用于枚举 database；同时验证连通性
	if _, err := c.poolFor(ctx, "postgres"); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *PGCollector) dsn(db string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s&connect_timeout=10",
		url.QueryEscape(c.user), url.QueryEscape(c.password), c.host, c.port,
		url.PathEscape(db), c.sslmode)
}

func (c *PGCollector) poolFor(ctx context.Context, db string) (*pgxpool.Pool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p, ok := c.pools[db]; ok {
		return p, nil
	}
	cfg, err := pgxpool.ParseConfig(c.dsn(db))
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	connCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	p, err := pgxpool.NewWithConfig(connCtx, cfg)
	if err != nil {
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	if err := p.Ping(connCtx); err != nil {
		p.Close()
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	c.pools[db] = p
	return p, nil
}

func (c *PGCollector) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, p := range c.pools {
		p.Close()
	}
	c.pools = map[string]*pgxpool.Pool{}
}

func (c *PGCollector) ListInstances(ctx context.Context) ([]string, error) {
	return []string{c.instance}, nil
}

func (c *PGCollector) ListDatabases(ctx context.Context, _ string) ([]string, error) {
	p, err := c.poolFor(ctx, "postgres")
	if err != nil {
		return nil, err
	}
	rows, err := p.Query(ctx,
		`SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate ORDER BY datname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (c *PGCollector) ListTables(ctx context.Context, _, db string) ([]string, error) {
	p, err := c.poolFor(ctx, db)
	if err != nil {
		return nil, err
	}
	rows, err := p.Query(ctx, `
		SELECT table_schema || '.' || table_name FROM information_schema.tables
		WHERE table_type='BASE TABLE'
		  AND table_schema NOT IN ('information_schema','pg_catalog')
		ORDER BY table_schema, table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// splitSchemaTable 拆 schema 限定表名；无限定默认 public。
func splitSchemaTable(name string) (string, string) {
	if i := strings.IndexByte(name, '.'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return "public", name
}

// pgBaseType 把 PG udt_name 归一化到引擎规则使用的类型名。
func pgBaseType(udt string) string {
	switch udt {
	case "varchar":
		return "varchar"
	case "bpchar":
		return "char"
	case "text", "name":
		return "text"
	case "int8":
		return "bigint"
	case "int4", "int2":
		return "integer"
	case "numeric":
		return "numeric"
	case "float4", "float8", "money":
		return "numeric"
	case "date":
		return "date"
	case "timestamp", "timestamptz":
		return "timestamp"
	default:
		return udt
	}
}

func (c *PGCollector) DescribeTable(ctx context.Context, _, db, table string) (engine.Table, error) {
	t := engine.Table{Instance: c.instance, DBName: db, Name: table}
	p, err := c.poolFor(ctx, db)
	if err != nil {
		return t, err
	}
	schema, tbl := splitSchemaTable(table)
	rel := engine.QuoteIdentPG(schema) + "." + engine.QuoteIdentPG(tbl)
	var tcmt *string
	err = p.QueryRow(ctx,
		`SELECT obj_description($1::regclass, 'pg_class')`, rel).Scan(&tcmt)
	if err == nil && tcmt != nil {
		t.Comment = *tcmt
	}
	rows, err := p.Query(ctx, `
		SELECT c.column_name, c.data_type, c.udt_name, c.character_maximum_length,
		       c.is_nullable,
		       col_description($1::regclass, c.ordinal_position),
		       CASE WHEN k.column_name IS NOT NULL THEN 'PRI' ELSE '' END
		FROM information_schema.columns c
		LEFT JOIN (
			SELECT kcu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			WHERE tc.constraint_type='PRIMARY KEY' AND tc.table_schema=$2 AND tc.table_name=$3
		) k ON k.column_name = c.column_name
		WHERE c.table_schema=$2 AND c.table_name=$3
		ORDER BY c.ordinal_position`, rel, schema, tbl)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, dataType, udt, nullable, key string
		var length *int64
		var comment *string
		if err := rows.Scan(&name, &dataType, &udt, &length, &nullable, &comment, &key); err != nil {
			return t, err
		}
		base := pgBaseType(udt)
		col := engine.Column{
			Name: name, ColType: strings.ToLower(dataType), BaseType: base,
			Nullable: nullable == "YES", Key: key,
		}
		if comment != nil {
			col.Comment = *comment
		}
		if length != nil {
			n := int(*length)
			col.Length = &n
		}
		t.Columns = append(t.Columns, col)
	}
	return t, rows.Err()
}

func (c *PGCollector) SampleTable(ctx context.Context, t engine.Table, limit int) (map[string][]string, error) {
	cols := sampleableColumns(t)
	if len(cols) == 0 {
		return map[string][]string{}, nil
	}
	p, err := c.poolFor(ctx, t.DBName)
	if err != nil {
		return nil, err
	}
	schema, tbl := splitSchemaTable(t.Name)
	query := engine.BuildSampleSQLPG(schema, tbl, cols, limit)
	rows, err := p.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var data [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		data = append(data, vals)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rowsToSamples(cols, data), nil
}
