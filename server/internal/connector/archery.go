package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"dsc-platform/server/internal/engine"
)

// ArcheryCollector 经 Archery API 的只读旁路采集。
//
// 已核实的 Archery 行为（master，2026-12，与原型 collect.py 一致）：
//   - 认证 POST /api/auth/token/（simplejwt），Bearer 头；401 走 refresh 重试一次
//   - 全局限速 user=600/min，本端令牌桶 480/min 留 20% 余量；429 按 Retry-After 重试
//   - describetable 仅 IsAuthenticated，零查询权限门槛，返回 SHOW CREATE TABLE
//   - execute 额外要求 sql.query_submit，走 query_check/query_priv_check/query_masking
//   - resources?resource_type=column 会丢弃类型/注释/可空/键，故结构一律走 describetable
type ArcheryCollector struct {
	baseURL  string
	username string
	password string
	client   *http.Client
	bucket   *tokenBucket

	mu      sync.Mutex
	access  string
	refresh string

	Stats struct{ Requests, Retries, Throttled int }
}

// 令牌桶：与原型 _TokenBucket 同构。
type tokenBucket struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func newTokenBucket(ratePerMin int) *tokenBucket {
	if ratePerMin < 1 {
		ratePerMin = 1
	}
	return &tokenBucket{interval: time.Minute / time.Duration(ratePerMin)}
}

func (b *tokenBucket) acquire(ctx context.Context) error {
	b.mu.Lock()
	now := time.Now()
	var wait time.Duration
	if now.Before(b.next) {
		wait = b.next.Sub(now)
		b.next = b.next.Add(b.interval)
	} else {
		b.next = now.Add(b.interval)
	}
	b.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func NewArchery(baseURL, username, password string, ratePerMin int) *ArcheryCollector {
	if ratePerMin <= 0 {
		ratePerMin = 480 // settings.py DEFAULT_THROTTLE_RATES user=600/min，留 20% 余量
	}
	return &ArcheryCollector{
		baseURL:  strings.TrimRight(baseURL, "/"),
		username: username,
		password: password,
		client:   &http.Client{Timeout: 30 * time.Second},
		bucket:   newTokenBucket(ratePerMin),
	}
}

func (c *ArcheryCollector) Close() {}

// Login 取 JWT。
func (c *ArcheryCollector) Login(ctx context.Context) error {
	body, err := c.postRaw(ctx, "/api/auth/token/", map[string]any{
		"username": c.username, "password": c.password,
	})
	if err != nil {
		return fmt.Errorf("取 token 失败: %w", err)
	}
	var tok struct {
		Access  string `json:"access"`
		Refresh string `json:"refresh"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.Access == "" {
		return fmt.Errorf("取 token 失败: 响应无 access")
	}
	c.mu.Lock()
	c.access, c.refresh = tok.Access, tok.Refresh
	c.mu.Unlock()
	return nil
}

func (c *ArcheryCollector) refreshToken(ctx context.Context) error {
	c.mu.Lock()
	refresh := c.refresh
	c.mu.Unlock()
	if refresh == "" {
		return c.Login(ctx)
	}
	body, err := c.postRaw(ctx, "/api/auth/token/refresh/", map[string]any{"refresh": refresh})
	if err != nil {
		return c.Login(ctx)
	}
	var tok struct {
		Access string `json:"access"`
	}
	if err := json.Unmarshal(body, &tok); err != nil || tok.Access == "" {
		return c.Login(ctx)
	}
	c.mu.Lock()
	c.access = tok.Access
	c.mu.Unlock()
	return nil
}

func (c *ArcheryCollector) postRaw(ctx context.Context, path string, payload any) ([]byte, error) {
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(body), 300))
	}
	return body, nil
}

// request 带令牌桶限速、401 刷新重试、429 Retry-After 重试。
func (c *ArcheryCollector) request(ctx context.Context, method, path string, params url.Values, payload any, retried bool) (map[string]any, error) {
	if err := c.bucket.acquire(ctx); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.Stats.Requests++
	access := c.access
	c.mu.Unlock()

	u := c.baseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	var bodyReader io.Reader
	if payload != nil {
		buf, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))

	switch {
	case resp.StatusCode == 401 && !retried:
		if err := c.refreshToken(ctx); err != nil {
			return nil, err
		}
		return c.request(ctx, method, path, params, payload, true)
	case resp.StatusCode == 429:
		c.mu.Lock()
		c.Stats.Throttled++
		c.Stats.Retries++
		c.mu.Unlock()
		wait := 5.0
		if v := resp.Header.Get("Retry-After"); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				wait = f
			}
		}
		if wait > 60 {
			wait = 60
		}
		t := time.NewTimer(time.Duration(wait * float64(time.Second)))
		defer t.Stop()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-t.C:
		}
		return c.request(ctx, method, path, params, payload, retried)
	case resp.StatusCode >= 400:
		return nil, fmt.Errorf("%s %s HTTP %d: %s", method, path, resp.StatusCode, truncate(string(body), 300))
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("响应非 JSON: %w", err)
	}
	return out, nil
}

func checkStatus(body map[string]any, what string) error {
	if st, ok := body["status"]; ok && st != nil {
		if f, ok := st.(float64); ok && f != 0 {
			return fmt.Errorf("%s 失败: %v", what, body["msg"])
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// --------------------------------------------------------------------------
// Collector 实现
// --------------------------------------------------------------------------

func (c *ArcheryCollector) ListInstances(ctx context.Context) ([]string, error) {
	if c.access == "" {
		if err := c.Login(ctx); err != nil {
			return nil, err
		}
	}
	body, err := c.request(ctx, http.MethodGet, "/api/v1/sqlquery/instances/", nil, nil, false)
	if err != nil {
		return nil, err
	}
	data, _ := body["data"].([]any)
	var out []string
	for _, item := range data {
		if m, ok := item.(map[string]any); ok {
			if name, ok := m["instance_name"].(string); ok {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

func (c *ArcheryCollector) resources(ctx context.Context, params url.Values, what string) ([]string, error) {
	body, err := c.request(ctx, http.MethodGet, "/api/v1/sqlquery/resources/", params, nil, false)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(body, what); err != nil {
		return nil, err
	}
	data, _ := body["data"].([]any)
	var out []string
	for _, item := range data {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func (c *ArcheryCollector) ListDatabases(ctx context.Context, instance string) ([]string, error) {
	return c.resources(ctx, url.Values{
		"resource_type": {"database"}, "instance_name": {instance},
	}, "列库 "+instance)
}

func (c *ArcheryCollector) ListTables(ctx context.Context, instance, db string) ([]string, error) {
	return c.resources(ctx, url.Values{
		"resource_type": {"table"}, "instance_name": {instance}, "db_name": {db},
	}, "列表 "+instance+"/"+db)
}

// DescribeTable 走 describetable 拿 SHOW CREATE TABLE 自行解析（零查询权限门槛）。
func (c *ArcheryCollector) DescribeTable(ctx context.Context, instance, db, table string) (engine.Table, error) {
	t := engine.Table{Instance: instance, DBName: db, Name: table}
	body, err := c.request(ctx, http.MethodPost, "/api/v1/sqlquery/describetable/", nil, map[string]any{
		"instance_name": instance, "db_name": db, "tb_name": table,
	}, false)
	if err != nil {
		return t, err
	}
	if err := checkStatus(body, "表结构 "+instance+"/"+db+"/"+table); err != nil {
		return t, err
	}
	data, _ := body["data"].(map[string]any)
	if data == nil {
		return t, fmt.Errorf("表结构返回为空: %s.%s", db, table)
	}
	if e, ok := data["error"].(string); ok && e != "" {
		return t, fmt.Errorf("%s", e)
	}
	rows, _ := data["rows"].([]any)
	if len(rows) == 0 {
		return t, fmt.Errorf("表结构返回为空: %s.%s", db, table)
	}
	row0, _ := rows[0].([]any)
	if len(row0) < 2 {
		return t, fmt.Errorf("表结构返回为空: %s.%s", db, table)
	}
	ddl, _ := row0[1].(string)
	t.Columns, t.Comment = engine.ParseCreateTable(ddl)
	return t, nil
}

// SampleTable 走 execute（需要 sql.query_submit）。显式列名不用 *，规避 disable_star。
func (c *ArcheryCollector) SampleTable(ctx context.Context, t engine.Table, limit int) (map[string][]string, error) {
	cols := sampleableColumns(t)
	if len(cols) == 0 {
		return map[string][]string{}, nil
	}
	sqlText := engine.BuildSampleSQLMySQL(t.Name, cols, limit)
	body, err := c.request(ctx, http.MethodPost, "/api/v1/sqlquery/execute/", nil, map[string]any{
		"instance_name": t.Instance, "db_name": t.DBName,
		"sql_content": sqlText, "limit_num": limit,
	}, false)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(body, "执行查询 "+t.Instance+"/"+t.DBName); err != nil {
		return nil, err
	}
	data, _ := body["data"].(map[string]any)
	if data == nil {
		return nil, fmt.Errorf("查询返回为空")
	}
	if e, ok := data["error"].(string); ok && e != "" {
		return nil, fmt.Errorf("%s", e)
	}
	colList, _ := data["column_list"].([]any)
	names := make([]string, 0, len(colList))
	for _, cn := range colList {
		if s, ok := cn.(string); ok {
			names = append(names, s)
		}
	}
	var rows [][]any
	if rawRows, ok := data["rows"].([]any); ok {
		for _, r := range rawRows {
			if row, ok := r.([]any); ok {
				rows = append(rows, row)
			}
		}
	}
	return rowsToSamples(names, rows), nil
}
