package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"dsc-platform/server/internal/connector"
	"dsc-platform/server/internal/engine"
	"dsc-platform/server/internal/report"
	"dsc-platform/server/internal/store"
)

// --------------------------------------------------------------------------
// 数据源
// --------------------------------------------------------------------------

func (s *Server) handleListDataSources(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListDataSources(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleCreateDataSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string          `json:"name"`
		Kind     string          `json:"kind"`
		Host     string          `json:"host"`
		Port     int             `json:"port"`
		Username string          `json:"username"`
		Password string          `json:"password"`
		BaseURL  string          `json:"base_url"`
		Extra    json.RawMessage `json:"extra"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if req.Name == "" {
		writeErr(w, 400, "名称必填")
		return
	}
	switch req.Kind {
	case "direct_mysql", "direct_pg":
		if req.Host == "" || req.Port <= 0 || req.Username == "" {
			writeErr(w, 400, "直连数据源需要 host/port/username")
			return
		}
	case "archery":
		u, err := url.Parse(req.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, 400, "Archery base_url 必须是 http/https 地址")
			return
		}
		if req.Username == "" {
			writeErr(w, 400, "Archery 通道需要用户名")
			return
		}
	default:
		writeErr(w, 400, "kind 必须是 direct_mysql/direct_pg/archery")
		return
	}
	var enc []byte
	if req.Password != "" {
		var err error
		enc, err = s.Box.Seal([]byte(req.Password))
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	extra := []byte("{}")
	if len(req.Extra) > 0 && json.Valid(req.Extra) {
		extra = req.Extra
	}
	u := ctxUser(r.Context())
	ds, err := s.Store.CreateDataSource(r.Context(), &store.DataSource{
		Name: req.Name, Kind: req.Kind, Host: req.Host, Port: req.Port,
		Username: req.Username, CredentialEnc: enc, BaseURL: req.BaseURL,
		Extra: extra, CreatedBy: &u.ID,
	})
	if err != nil {
		writeErr(w, 400, "创建失败（名称可能已存在）")
		return
	}
	s.audit(r, "datasource.create", req.Name, map[string]string{"kind": req.Kind})
	writeJSON(w, 201, ds)
}

func (s *Server) handleDeleteDataSource(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteDataSource(r.Context(), id); err != nil {
		writeErr(w, 400, "删除失败（可能有关联扫描任务）")
		return
	}
	s.audit(r, "datasource.delete", chi.URLParam(r, "id"), nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// buildCollector 按数据源建只读连接（测试用，用完即关）。
func (s *Server) buildConnector(r *http.Request, ds *store.DataSource) (connector.Collector, error) {
	password := ""
	if len(ds.CredentialEnc) > 0 {
		plain, err := s.Box.Open(ds.CredentialEnc)
		if err != nil {
			return nil, fmt.Errorf("凭据解密失败: %w", err)
		}
		password = string(plain)
	}
	ctx := r.Context()
	switch ds.Kind {
	case "direct_mysql":
		return connector.NewMySQL(ctx, ds.Name, ds.Host, ds.Port, ds.Username, password)
	case "direct_pg":
		return connector.NewPG(ctx, ds.Name, ds.Host, ds.Port, ds.Username, password, "")
	case "archery":
		ac := connector.NewArchery(ds.BaseURL, ds.Username, password, 480)
		if err := ac.Login(ctx); err != nil {
			return nil, err
		}
		return ac, nil
	}
	return nil, fmt.Errorf("未知数据源类型")
}

func (s *Server) handleTestDataSource(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ds, err := s.Store.GetDataSource(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "数据源不存在")
		return
	}
	col, err := s.buildConnector(r, ds)
	msg := ""
	testOK := err == nil
	if err != nil {
		msg = err.Error()
	} else {
		insts, err := col.ListInstances(r.Context())
		if err != nil {
			testOK, msg = false, "列实例失败: "+err.Error()
		} else if len(insts) == 0 {
			testOK, msg = false, "连接成功但无可扫描实例"
		} else {
			dbs, err := col.ListDatabases(r.Context(), insts[0])
			if err != nil {
				testOK, msg = false, "列库失败: "+err.Error()
			} else {
				msg = fmt.Sprintf("连接成功：%d 个实例，首实例 %d 个库/schema", len(insts), len(dbs))
			}
		}
		col.Close()
	}
	_ = s.Store.UpdateTestResult(r.Context(), id, testOK, msg)
	s.audit(r, "datasource.test", ds.Name, map[string]any{"ok": testOK})
	writeJSON(w, 200, map[string]any{"ok": testOK, "message": msg})
}

// --------------------------------------------------------------------------
// 扫描任务
// --------------------------------------------------------------------------

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DataSourceID   int64   `json:"datasource_id"`
		Name           string  `json:"name"`
		DBInclude      string  `json:"db_include"`
		DBExclude      string  `json:"db_exclude"`
		EnableSampling *bool   `json:"enable_sampling"`
		SampleRows     int     `json:"sample_rows"`
		MinConfidence  float64 `json:"min_confidence"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if _, err := s.Store.GetDataSource(r.Context(), req.DataSourceID); err != nil {
		writeErr(w, 400, "数据源不存在")
		return
	}
	if req.SampleRows <= 0 || req.SampleRows > 1000 {
		req.SampleRows = 200
	}
	if req.MinConfidence <= 0 || req.MinConfidence > 1 {
		req.MinConfidence = 0.30
	}
	sampling := true
	if req.EnableSampling != nil {
		sampling = *req.EnableSampling
	}
	u := ctxUser(r.Context())
	t, err := s.Store.CreateTask(r.Context(), &store.ScanTask{
		DataSourceID: req.DataSourceID, Name: req.Name,
		DBInclude: req.DBInclude, DBExclude: req.DBExclude,
		EnableSampling: sampling, SampleRows: req.SampleRows,
		MinConfidence: req.MinConfidence, CreatedBy: &u.ID,
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "task.create", fmt.Sprintf("%d", t.ID), map[string]any{"datasource_id": req.DataSourceID})
	writeJSON(w, 201, t)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListTasks(r.Context(), queryInt(r, "limit", 100))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := s.Store.GetTask(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "任务不存在")
		return
	}
	writeJSON(w, 200, t)
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.CancelTask(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "task.cancel", chi.URLParam(r, "id"), nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) handleTaskJobs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	items, err := s.Store.ListJobs(r.Context(), id, queryInt(r, "limit", 500))
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleTaskGaps(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	items, err := s.Store.ListGaps(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// --------------------------------------------------------------------------
// 资产钻取
// --------------------------------------------------------------------------

func (s *Server) taskIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	v := r.URL.Query().Get("task_id")
	if v == "" {
		writeErr(w, 400, "缺少 task_id")
		return 0, false
	}
	id, err := parseID(v)
	if err != nil {
		writeErr(w, 400, "task_id 非法")
		return 0, false
	}
	return id, true
}

func parseID(v string) (int64, error) {
	var id int64
	_, err := fmt.Sscanf(v, "%d", &id)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("非法 id")
	}
	return id, nil
}

func (s *Server) handleAssetInstances(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	items, err := s.Store.ListAssetInstances(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAssetDBs(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if inst == "" {
		writeErr(w, 400, "缺少 instance")
		return
	}
	items, err := s.Store.ListAssetDBs(r.Context(), id, inst)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAssetTables(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	inst, db := r.URL.Query().Get("instance"), r.URL.Query().Get("db")
	if inst == "" || db == "" {
		writeErr(w, 400, "缺少 instance/db")
		return
	}
	items, err := s.Store.ListAssetTables(r.Context(), id, inst, db)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleAssetColumns(w http.ResponseWriter, r *http.Request) {
	id, ok := s.taskIDParam(w, r)
	if !ok {
		return
	}
	tableID, err := parseID(r.URL.Query().Get("table_id"))
	if err != nil {
		writeErr(w, 400, "table_id 非法")
		return
	}
	cols, err := s.Store.ListAssetColumns(r.Context(), tableID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// 附带该表识别结果，供字段级敏感标记
	finds, _, err := s.Store.ListFindings(r.Context(), store.FindingFilter{TaskID: &id, Limit: 1000})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"columns": cols, "findings": finds})
}

// --------------------------------------------------------------------------
// 分级清单与复核
// --------------------------------------------------------------------------

func (s *Server) handleListFindings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.FindingFilter{
		RuleID: q.Get("rule_id"), GBL1: q.Get("gb_l1"),
		Status: q.Get("status"), ReviewStatus: q.Get("review_status"),
		Keyword: q.Get("keyword"),
	}
	if v := q.Get("task_id"); v != "" {
		if id, err := parseID(v); err == nil {
			f.TaskID = &id
		}
	}
	f.GBLevel = queryInt(r, "gb_level", 0)
	f.Limit, f.Offset = pageParams(r, 50)
	items, total, err := s.Store.ListFindings(r.Context(), f)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) handleGetFinding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := s.Store.GetFinding(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "记录不存在")
		return
	}
	reviews, err := s.Store.ListReviews(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"finding": f, "reviews": reviews})
}

func (s *Server) handleReview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Action   string `json:"action"` // confirm / reject / regrade
		NewLevel int    `json:"new_level"`
		Note     string `json:"note"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	f, err := s.Store.GetFinding(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "记录不存在")
		return
	}
	u := ctxUser(r.Context())
	reviewStatus := ""
	switch req.Action {
	case "confirm":
		reviewStatus = "confirmed"
	case "reject":
		reviewStatus = "rejected"
	case "regrade":
		if req.NewLevel < 1 || req.NewLevel > 4 {
			writeErr(w, 400, "改级必须在一般数据 1-4 级内（重要/核心数据须走人工专项判定）")
			return
		}
		reviewStatus = "regraded"
	default:
		writeErr(w, 400, "action 必须是 confirm/reject/regrade")
		return
	}
	if err := s.Store.SetFindingReviewStatus(r.Context(), id, reviewStatus); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if req.Action == "regrade" {
		key := fmt.Sprintf("一般数据-%d级", req.NewLevel)
		if _, err := s.Store.Pool.Exec(r.Context(),
			`UPDATE findings SET gb_general_level=$2, jrt0197_level=$3,
			 floor_basis=floor_basis||'；人工改级为'||($2::int)::text||'级（复核留痕）' WHERE id=$1`,
			id, req.NewLevel, engine.JRT0197MappingSuggestion[key]); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	var newLevel *int
	if req.Action == "regrade" {
		newLevel = &req.NewLevel
	}
	if err := s.Store.InsertReview(r.Context(), store.Review{
		FindingID: id, ReviewerID: &u.ID, Action: req.Action, NewLevel: newLevel, Note: req.Note,
	}); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "finding.review", fmt.Sprintf("%d", id), req)
	writeJSON(w, 200, map[string]string{"status": "ok", "review_status": reviewStatus,
		"previous_status": f.ReviewStatus})
}

// --------------------------------------------------------------------------
// 规则库
// --------------------------------------------------------------------------

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	disabled, err := s.Store.DisabledRuleIDs(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	type ruleView struct {
		RuleID          string   `json:"rule_id"`
		Name            string   `json:"name"`
		GBL1            string   `json:"gb_l1"`
		GBL2            string   `json:"gb_l2"`
		SensitivePI     bool     `json:"sensitive_pi"`
		NamePatterns    []string `json:"name_patterns"`
		CommentKeywords []string `json:"comment_keywords"`
		TypePrefixes    []string `json:"type_prefixes"`
		MinLen          *int     `json:"min_len"`
		ContentRegex    string   `json:"content_regex"`
		Checkdigit      string   `json:"checkdigit"`
		Basis           string   `json:"basis"`
		Note            string   `json:"note"`
		Enabled         bool     `json:"enabled"`
	}
	var out []ruleView
	for i := range engine.Rules {
		r := &engine.Rules[i]
		out = append(out, ruleView{
			RuleID: r.RuleID, Name: r.Name, GBL1: r.GBL1, GBL2: r.GBL2,
			SensitivePI: r.SensitivePI, NamePatterns: r.NamePatterns,
			CommentKeywords: r.CommentKeywords, TypePrefixes: r.TypePrefixes,
			MinLen: r.MinLen, ContentRegex: r.ContentRegex, Checkdigit: r.Checkdigit,
			Basis: r.Basis, Note: r.Note, Enabled: !disabled[r.RuleID],
		})
	}
	customs, err := s.Store.ListCustomRules(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if customs == nil {
		customs = []store.CustomRule{}
	}
	writeJSON(w, 200, map[string]any{
		"items": out, "appendix_b_l1": engine.AppendixBL1,
		"jrt0197_basis": engine.JRT0197MappingBasis,
		"custom_rules":  customs,
	})
}

func (s *Server) handleSetRule(w http.ResponseWriter, r *http.Request) {
	ruleID := chi.URLParam(r, "ruleID")
	if _, ok := engine.RuleByID[ruleID]; !ok {
		writeErr(w, 404, "规则不存在")
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if err := s.Store.SetRuleEnabled(r.Context(), ruleID, req.Enabled); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "rule.toggle", ruleID, req)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// --------------------------------------------------------------------------
// 报告
// --------------------------------------------------------------------------

func (s *Server) handleGenerateReport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := s.Store.GetTask(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "任务不存在")
		return
	}
	finds, _, err := s.Store.ListFindings(r.Context(), store.FindingFilter{TaskID: &id, Limit: 100000})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	gapItems, err := s.Store.ListGaps(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var rows []engine.ManifestRow
	for _, f := range finds {
		rows = append(rows, engine.ManifestRow{
			Instance: f.Instance, DBName: f.DBName, Table: f.TableName, TableComment: f.TableComment,
			Column: f.ColumnName, ColType: f.ColType, Length: f.Length, Nullable: f.Nullable,
			Key: f.Key, Comment: f.Comment, RuleID: f.RuleID, RuleName: f.RuleName,
			GBL1: f.GBL1, GBL2: f.GBL2, SensitivePI: f.SensitivePI, GBLevel: f.GBLevel,
			GBGeneralLevel: f.GBGeneralLevel, JRT0197Level: f.JRT0197Level, FloorBasis: f.FloorBasis,
			Confidence: f.Confidence, Status: f.Status, Evidence: f.Evidence,
			Fragments: f.Fragments, Alternatives: f.Alternatives, Basis: f.Basis,
		})
	}
	var gaps []report.Gap
	for _, g := range gapItems {
		gaps = append(gaps, report.Gap{Instance: g.Instance, DBName: g.DBName,
			Table: g.TableName, Stage: g.Stage, Reason: g.Reason})
	}
	ds, _ := s.Store.GetDataSource(r.Context(), t.DataSourceID)
	dsName := ""
	if ds != nil {
		dsName = ds.Name
	}
	sampling := "关闭（仅元数据信号）"
	if t.EnableSampling {
		sampling = fmt.Sprintf("开启，每表 %d 行", t.SampleRows)
	}
	meta := []report.MetaItem{
		{Key: "扫描时间", Value: t.CreatedAt.Format("2006-01-02 15:04:05")},
		{Key: "数据源", Value: dsName},
		{Key: "任务ID", Value: fmt.Sprintf("%d", t.ID)},
		{Key: "任务状态", Value: t.Status},
		{Key: "表数", Value: fmt.Sprintf("%d", t.TotalJobs)},
		{Key: "采样", Value: sampling},
		{Key: "识别命中字段数", Value: fmt.Sprintf("%d", len(rows))},
		{Key: "未覆盖/错误条目", Value: fmt.Sprintf("%d", len(gaps))},
	}
	if err := os.MkdirAll(s.ReportDir, 0o750); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	path := filepath.Join(s.ReportDir, fmt.Sprintf("dsc_task_%d_%s.xlsx", id, time.Now().Format("20060102_150405")))
	if err := report.WriteXLSX(path, rows, gaps, meta); err != nil {
		writeErr(w, 500, "生成报告失败: "+err.Error())
		return
	}
	fi, err := os.Stat(path)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	u := ctxUser(r.Context())
	rec, err := s.Store.InsertReport(r.Context(), id, path, fi.Size(), &u.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "report.generate", fmt.Sprintf("%d", id), map[string]any{"report_id": rec.ID})
	writeJSON(w, 201, rec)
}

func (s *Server) handleListReports(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListReports(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleDownloadReport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rec, err := s.Store.GetReport(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "报告不存在")
		return
	}
	// 路径只来自平台库记录，且必须落在报告目录内
	abs, err := filepath.Abs(rec.FilePath)
	dirAbs, _ := filepath.Abs(s.ReportDir)
	if err != nil || !strings.HasPrefix(abs, dirAbs+string(os.PathSeparator)) {
		writeErr(w, 400, "报告路径非法")
		return
	}
	s.audit(r, "report.download", fmt.Sprintf("%d", id), nil)
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="dsc_report_%d.xlsx"`, rec.TaskID))
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	http.ServeFile(w, r, abs)
}
