package api

import (
	"net/http"

	"dsc-platform/server/internal/engine"
)

// --------------------------------------------------------------------------
// 自定义规则：CRUD + 匹配验证
// --------------------------------------------------------------------------

func (s *Server) handleCreateCustomRule(w http.ResponseWriter, r *http.Request) {
	var def engine.CustomRuleDef
	if err := readJSON(r, &def); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	u := ctxUser(r.Context())
	createdBy := ""
	if u != nil {
		createdBy = u.Username
	}
	cr, err := s.Store.CreateCustomRule(r.Context(), def, createdBy)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "rule.custom.create", cr.RuleID, def)
	writeJSON(w, 201, cr)
}

func (s *Server) handleUpdateCustomRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		engine.CustomRuleDef
		Enabled bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	cr, err := s.Store.UpdateCustomRule(r.Context(), id, req.CustomRuleDef, req.Enabled)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "rule.custom.update", cr.RuleID, req)
	writeJSON(w, 200, cr)
}

func (s *Server) handleDeleteCustomRule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cur, err := s.Store.GetCustomRule(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "规则不存在")
		return
	}
	if err := s.Store.DeleteCustomRule(r.Context(), id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "rule.custom.delete", cur.RuleID, nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// handleTestCustomRule 匹配验证：用真实引擎对给定字段名/注释/样本值试跑规则，
// 返回逐信号命中与置信度（与扫描同一评分逻辑），不写库。
func (s *Server) handleTestCustomRule(w http.ResponseWriter, r *http.Request) {
	var in engine.CustomTestInput
	if err := readJSON(r, &in); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if len(in.Samples) > 200 {
		writeErr(w, 400, "样本值最多 200 条")
		return
	}
	res, err := engine.TestCustomRule(in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, res)
}
