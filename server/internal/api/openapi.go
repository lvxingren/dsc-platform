package api

// Open API：分类分级能力对外输出（数据导出/共享交换/脱敏网关等外部系统调用）。
// 认证独立于控制台 JWT：API Key（X-API-Key 或 Bearer），仅存哈希；每 Key 限流 60 次/分钟。
// 纪律：identify 的样本值只在内存参与识别，不落盘；返回片段已脱敏。

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"dsc-platform/server/internal/engine"
	"dsc-platform/server/internal/store"
)

type openKeyCtxKey struct{}

func openKeyFrom(r *http.Request) *store.APIKey {
	k, _ := r.Context().Value(openKeyCtxKey{}).(*store.APIKey)
	return k
}

// openKeyAuth Key 认证 + 限流 + 调用计数。
func (s *Server) openKeyAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
				key = strings.TrimPrefix(h, "Bearer ")
			}
		}
		if !strings.HasPrefix(key, "dsc_") {
			writeErr(w, http.StatusUnauthorized, "缺少 API Key（X-API-Key 头或 Bearer token，dsc_ 开头）")
			return
		}
		k, err := s.Store.LookupAPIKey(r.Context(), store.HashKey(key))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "凭据校验失败")
			return
		}
		if k == nil {
			writeErr(w, http.StatusUnauthorized, "API Key 无效或已吊销")
			return
		}
		if !s.openAllow(k.ID) {
			writeErr(w, http.StatusTooManyRequests, "调用超频：每 Key 60 次/分钟（突发 20）")
			return
		}
		_ = s.Store.TouchAPIKey(r.Context(), k.ID)
		next.ServeHTTP(w, r.WithContext(contextWithOpenKey(r, k)))
	})
}

func contextWithOpenKey(r *http.Request, k *store.APIKey) context.Context {
	return context.WithValue(r.Context(), openKeyCtxKey{}, k)
}

// openAllow 令牌桶：1 token/s（60/min），桶深 20。
func (s *Server) openAllow(id int64) bool {
	s.openMu.Lock()
	defer s.openMu.Unlock()
	if s.openBuckets == nil {
		s.openBuckets = map[int64]*openBucket{}
	}
	b := s.openBuckets[id]
	now := time.Now()
	if b == nil {
		b = &openBucket{tokens: 20, last: now}
		s.openBuckets[id] = b
	}
	b.tokens += now.Sub(b.last).Seconds()
	if b.tokens > 20 {
		b.tokens = 20
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

type openBucket struct {
	tokens float64
	last   time.Time
}

// openAudit 调用留痕：username 记为 apikey:<名称>，无控制台用户 ID。
func (s *Server) openAudit(r *http.Request, action, target string, detail any) {
	k := openKeyFrom(r)
	name := ""
	if k != nil {
		name = "apikey:" + k.Name
	}
	buf, _ := json.Marshal(detail)
	s.Store.InsertAudit(r.Context(), nil, name, action, target, buf, r.RemoteAddr)
}

// --------------------------------------------------------------------------
// 对外端点
// --------------------------------------------------------------------------

func (s *Server) handleOpenPing(w http.ResponseWriter, r *http.Request) {
	k := openKeyFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": "dsc-openapi", "version": "v1",
		"key_name": k.Name, "rate_limit": "60/min burst 20",
	})
}

type openIdentifyColumn struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Comment string   `json:"comment"`
	Samples []string `json:"samples"`
}

type openIdentifyResult struct {
	Column         string  `json:"column"`
	ColType        string  `json:"col_type,omitempty"`
	RuleID         string  `json:"rule_id,omitempty"`
	RuleName       string  `json:"rule_name,omitempty"`
	GBL1           string  `json:"gb_l1,omitempty"`
	GBL2           string  `json:"gb_l2,omitempty"`
	SensitivePI    bool    `json:"sensitive_pi"`
	GBLevel        string  `json:"gb_level,omitempty"`
	GBGeneralLevel *int    `json:"gb_general_level"`
	JRT0197Level   string  `json:"jrt0197_level,omitempty"`
	Confidence     float64 `json:"confidence,omitempty"`
	Status         string  `json:"status"`
	Evidence       string  `json:"evidence,omitempty"`
	Fragments      string  `json:"fragments,omitempty"`
	Alternatives   string  `json:"alternatives,omitempty"`
	FloorBasis     string  `json:"floor_basis,omitempty"`
	Basis          string  `json:"basis,omitempty"`
}

// handleOpenIdentify 实时识别：传字段元数据+可选样本，返回分类/分级/证据。样本不落盘。
func (s *Server) handleOpenIdentify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Instance      string               `json:"instance"`
		DB            string               `json:"db"`
		Table         string               `json:"table"`
		MinConfidence float64              `json:"min_confidence"`
		Columns       []openIdentifyColumn `json:"columns"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Columns) == 0 || len(req.Columns) > 200 {
		writeErr(w, http.StatusBadRequest, "columns 必填且不超过 200 个")
		return
	}
	minConf := req.MinConfidence
	if minConf == 0 {
		minConf = 0.30
	}
	if minConf < 0 || minConf > 1 {
		writeErr(w, http.StatusBadRequest, "min_confidence 须在 0-1 之间")
		return
	}
	inst, db, tbl := req.Instance, req.DB, req.Table
	if inst == "" {
		inst = "openapi"
	}
	if db == "" {
		db = "-"
	}
	if tbl == "" {
		tbl = "-"
	}
	t := engine.Table{Instance: inst, DBName: db, Name: tbl}
	samples := map[string][]string{}
	for _, c := range req.Columns {
		if strings.TrimSpace(c.Name) == "" {
			writeErr(w, http.StatusBadRequest, "存在空字段名")
			return
		}
		if len(c.Samples) > 200 {
			writeErr(w, http.StatusBadRequest, "单字段样本不超过 200 行")
			return
		}
		t.Columns = append(t.Columns, engine.Column{
			Name: c.Name, ColType: strings.ToLower(c.Type), BaseType: openBaseType(c.Type), Comment: c.Comment,
		})
		if len(c.Samples) > 0 {
			samples[c.Name] = c.Samples
		}
	}
	rules, err := s.openRules(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "加载规则失败")
		return
	}
	rows := engine.BuildManifestWithRules(rules, []engine.Table{t},
		map[engine.SampleKey]map[string][]string{{Instance: inst, DB: db, Table: tbl}: samples}, minConf)
	byCol := map[string]engine.ManifestRow{}
	for _, row := range rows {
		byCol[row.Column] = row
	}
	out := make([]openIdentifyResult, 0, len(req.Columns))
	for _, c := range req.Columns {
		row, ok := byCol[c.Name]
		if !ok {
			out = append(out, openIdentifyResult{Column: c.Name, Status: "no_hit"})
			continue
		}
		out = append(out, openIdentifyResult{
			Column: row.Column, ColType: row.ColType, RuleID: row.RuleID, RuleName: row.RuleName,
			GBL1: row.GBL1, GBL2: row.GBL2, SensitivePI: row.SensitivePI, GBLevel: row.GBLevel,
			GBGeneralLevel: row.GBGeneralLevel, JRT0197Level: row.JRT0197Level, Confidence: row.Confidence,
			Status: row.Status, Evidence: row.Evidence, Fragments: row.Fragments, Alternatives: row.Alternatives,
			FloorBasis: row.FloorBasis, Basis: row.Basis,
		})
	}
	s.openAudit(r, "open.identify", fmt.Sprintf("%s/%s/%s", inst, db, tbl),
		map[string]any{"columns": len(req.Columns), "hits": len(rows), "sampled": len(samples)})
	writeJSON(w, http.StatusOK, map[string]any{
		"results": out,
		"meta": map[string]any{
			"instance": inst, "db": db, "table": tbl, "min_confidence": minConf,
			"rules_total": len(rules), "sample_policy": "样本仅内存参与识别，不落盘；片段已脱敏",
		},
	})
}

// openRules 启用口径：内置启用 + 自定义启用（与 worker 扫描一致）。
func (s *Server) openRules(r *http.Request) ([]engine.Rule, error) {
	disabled, err := s.Store.DisabledRuleIDs(r.Context())
	if err != nil {
		return nil, err
	}
	customs, err := s.Store.EnabledCustomRules(r.Context())
	if err != nil {
		return nil, err
	}
	rules := make([]engine.Rule, 0, len(engine.Rules)+len(customs))
	for _, ru := range engine.Rules {
		if !disabled[ru.RuleID] {
			rules = append(rules, ru)
		}
	}
	return append(rules, customs...), nil
}

// openBaseType 外部传入类型归一化（对齐 connector 口径）。
func openBaseType(t string) string {
	b := strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexAny(b, "( "); i >= 0 {
		b = b[:i]
	}
	switch b {
	case "bpchar":
		return "char"
	case "int4", "int2":
		return "integer"
	case "int8":
		return "bigint"
	case "float4", "float8", "money":
		return "numeric"
	case "name":
		return "text"
	}
	return b
}

// handleOpenLookup 单字段标签精确查询（导出贴标高频调用，取最近一次扫描结果）。
func (s *Server) handleOpenLookup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	inst, db, tbl, col := q.Get("instance"), q.Get("db"), q.Get("table"), q.Get("column")
	if inst == "" || db == "" || tbl == "" || col == "" {
		writeErr(w, http.StatusBadRequest, "instance/db/table/column 四个参数必填")
		return
	}
	fd, err := s.Store.GetLatestFinding(r.Context(), inst, db, tbl, col)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	if fd == nil {
		writeJSON(w, http.StatusOK, map[string]any{"found": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": true, "finding": fd})
}

// handleOpenClassifications 已落盘分级结果查询（多条件+分页）。
func (s *Server) handleOpenClassifications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	level, _ := strconv.Atoi(q.Get("level"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	items, total, err := s.Store.ListFindings(r.Context(), store.FindingFilter{
		Instance: q.Get("instance"), DBName: q.Get("db"), Table: q.Get("table"), Column: q.Get("column"),
		GBL1: q.Get("gb_l1"), GBLevel: level, ReviewStatus: q.Get("review_status"),
		Limit: limit, Offset: offset,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// handleOpenRules 规则口径清单（供外部系统对齐分类/分级语义）。
func (s *Server) handleOpenRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.openRules(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "加载规则失败")
		return
	}
	builtin := map[string]bool{}
	for _, ru := range engine.Rules {
		builtin[ru.RuleID] = true
	}
	items := make([]map[string]any, 0, len(rules))
	for _, ru := range rules {
		src := "custom"
		if builtin[ru.RuleID] {
			src = "builtin"
		}
		items = append(items, map[string]any{
			"rule_id": ru.RuleID, "name": ru.Name, "gb_l1": ru.GBL1, "gb_l2": ru.GBL2,
			"sensitive_pi": ru.SensitivePI, "source": src,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

// --------------------------------------------------------------------------
// 控制台 Key 管理（admin）
// --------------------------------------------------------------------------

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAPIKeys(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 64 {
		writeErr(w, http.StatusBadRequest, "名称必填且不超过 64 字符")
		return
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		writeErr(w, http.StatusInternalServerError, "生成凭据失败")
		return
	}
	key := "dsc_" + hex.EncodeToString(buf)
	u := ctxUser(r.Context())
	by := ""
	if u != nil {
		by = u.Username
	}
	k, err := s.Store.CreateAPIKey(r.Context(), name, store.HashKey(key), key[:12]+"…", by)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建失败")
		return
	}
	s.audit(r, "key.create", name, map[string]any{"key_id": k.ID, "prefix": k.KeyPrefix})
	// 明文仅此一次返回，库中只存哈希
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "record": k})
}

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.RevokeAPIKey(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r, "key.revoke", strconv.FormatInt(id, 10), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
