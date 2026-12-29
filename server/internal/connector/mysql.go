package connector

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"dsc-platform/server/internal/engine"
)

// MySQLCollector 直连 MySQL/MariaDB，元数据走 information_schema（含表注释，
// 补齐 Archery 通道被裁剪的信息）。只读。
type MySQLCollector struct {
	db       *sql.DB
	instance string
}

func NewMySQL(ctx context.Context, instance, host string, port int, user, password string) (*MySQLCollector, error) {
	cfg := mysql.NewConfig()
	cfg.User = user
	cfg.Passwd = password
	cfg.Net = "tcp"
	cfg.Addr = fmt.Sprintf("%s:%d", host, port)
	cfg.ParseTime = true
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = 60 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetConnMaxLifetime(5 * time.Minute)
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	return &MySQLCollector{db: db, instance: instance}, nil
}

func (c *MySQLCollector) Close() { c.db.Close() }

func (c *MySQLCollector) ListInstances(ctx context.Context) ([]string, error) {
	return []string{c.instance}, nil
}

func (c *MySQLCollector) ListDatabases(ctx context.Context, _ string) ([]string, error) {
	rows, err := c.db.QueryContext(ctx,
		`SELECT SCHEMA_NAME FROM information_schema.SCHEMATA ORDER BY SCHEMA_NAME`)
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

func (c *MySQLCollector) ListTables(ctx context.Context, _, db string) ([]string, error) {
	rows, err := c.db.QueryContext(ctx,
		`SELECT TABLE_NAME FROM information_schema.TABLES
		 WHERE TABLE_SCHEMA=? AND TABLE_TYPE='BASE TABLE' ORDER BY TABLE_NAME`, db)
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

func (c *MySQLCollector) DescribeTable(ctx context.Context, _, db, table string) (engine.Table, error) {
	t := engine.Table{Instance: c.instance, DBName: db, Name: table}
	var tcmt sql.NullString
	err := c.db.QueryRowContext(ctx,
		`SELECT TABLE_COMMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?`,
		db, table).Scan(&tcmt)
	if err == nil {
		t.Comment = tcmt.String
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT COLUMN_NAME, COLUMN_TYPE, DATA_TYPE, CHARACTER_MAXIMUM_LENGTH,
		       IS_NULLABLE, COLUMN_KEY, EXTRA, COLUMN_COMMENT
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION`, db, table)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, colType, baseType, nullable, key, extra string
		var length sql.NullInt64
		var comment sql.NullString
		if err := rows.Scan(&name, &colType, &baseType, &length, &nullable, &key, &extra, &comment); err != nil {
			return t, err
		}
		col := engine.Column{
			Name: name, ColType: strings.ToLower(colType), BaseType: strings.ToLower(baseType),
			Nullable: nullable == "YES", Key: key, Extra: extra, Comment: comment.String,
		}
		if length.Valid {
			n := int(length.Int64)
			col.Length = &n
		}
		t.Columns = append(t.Columns, col)
	}
	return t, rows.Err()
}

func (c *MySQLCollector) SampleTable(ctx context.Context, t engine.Table, limit int) (map[string][]string, error) {
	cols := sampleableColumns(t)
	if len(cols) == 0 {
		return map[string][]string{}, nil
	}
	// 连接未指定默认库，表名必须带库限定
	quoted := make([]string, len(cols))
	for i, c := range cols {
		quoted[i] = engine.QuoteIdentMySQL(c)
	}
	query := "SELECT " + strings.Join(quoted, ",") + " FROM " +
		engine.QuoteIdentMySQL(t.DBName) + "." + engine.QuoteIdentMySQL(t.Name) +
		" LIMIT " + strconv.Itoa(limit)
	rows, err := c.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var data [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		data = append(data, vals)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rowsToSamples(cols, data), nil
}
