package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"dsc-platform/server/internal/engine"
	"dsc-platform/server/internal/store"
)

// --------------------------------------------------------------------------
// 资产目录：按录入的数据源组织（最近一次完成扫描的快照）
// --------------------------------------------------------------------------

func (s *Server) handleAssetCatalog(w http.ResponseWriter, r *http.Request) {
	dss, err := s.Store.ListDataSources(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	type catalogItem struct {
		DataSource store.DataSource `json:"datasource"`
		LatestTask *store.ScanTask  `json:"latest_task"`
		Instances  []map[string]any `json:"instances"`
	}
	items := make([]catalogItem, 0, len(dss))
	for _, ds := range dss {
		item := catalogItem{DataSource: ds, Instances: []map[string]any{}}
		t, err := s.Store.LatestDoneTask(r.Context(), ds.ID)
		if err == nil {
			item.LatestTask = t
			insts, err := s.Store.ListAssetInstances(r.Context(), t.ID)
			if err == nil && insts != nil {
				item.Instances = insts
			}
		} else if err != pgx.ErrNoRows {
			writeErr(w, 500, err.Error())
			return
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// --------------------------------------------------------------------------
// 识别结果人工更新（类别/级别），双留痕：复核历史 + 审计日志
// --------------------------------------------------------------------------

func (s *Server) handleUpdateFinding(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		GBL1           string `json:"gb_l1"`
		GBL2           string `json:"gb_l2"`
		GBGeneralLevel int    `json:"gb_general_level"`
		Note           string `json:"note"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	validL1 := false
	for _, c := range engine.AppendixBL1 {
		if c == req.GBL1 {
			validL1 = true
			break
		}
	}
	if !validL1 {
		writeErr(w, 400, "类别必须是附录B 16 类之一")
		return
	}
	if req.GBGeneralLevel < 1 || req.GBGeneralLevel > 4 {
		writeErr(w, 400, "级别必须在一般数据 1-4 级内（重要/核心数据须走人工专项判定）")
		return
	}
	if req.Note == "" {
		writeErr(w, 400, "人工更新必须填写修改说明（审计要求）")
		return
	}
	f, err := s.Store.GetFinding(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "记录不存在")
		return
	}
	u := ctxUser(r.Context())

	// 改前→改后明细
	type change struct {
		Field string `json:"field"`
		Old   any    `json:"old"`
		New   any    `json:"new"`
	}
	var changes []change
	if f.GBL1 != req.GBL1 {
		changes = append(changes, change{"gb_l1", f.GBL1, req.GBL1})
	}
	if f.GBL2 != req.GBL2 {
		changes = append(changes, change{"gb_l2", f.GBL2, req.GBL2})
	}
	oldLevel := 0
	if f.GBGeneralLevel != nil {
		oldLevel = *f.GBGeneralLevel
	}
	if oldLevel != req.GBGeneralLevel {
		changes = append(changes, change{"gb_general_level", oldLevel, req.GBGeneralLevel})
	}
	if len(changes) == 0 {
		writeErr(w, 400, "与当前值无差异，无需更新")
		return
	}
	changesJSON, _ := json.Marshal(changes)

	reviewStatus := "confirmed"
	if oldLevel != req.GBGeneralLevel {
		reviewStatus = "regraded"
	}
	key := fmt.Sprintf("一般数据-%d级", req.GBGeneralLevel)
	if _, err := s.Store.Pool.Exec(r.Context(), `
UPDATE findings SET gb_l1=$2, gb_l2=$3, gb_general_level=$4, jrt0197_level=$5,
  review_status=$6, updated_by=$7, updated_at=now(),
  floor_basis=floor_basis||'；人工更新为'||($4::int)::text||'级（'||$7||'）'
WHERE id=$1`,
		id, req.GBL1, req.GBL2, req.GBGeneralLevel,
		engine.JRT0197MappingSuggestion[key], reviewStatus, u.Username); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := s.Store.InsertReview(r.Context(), store.Review{
		FindingID: id, ReviewerID: &u.ID, Action: "edit",
		NewLevel: &req.GBGeneralLevel, Note: req.Note, Changes: string(changesJSON),
	}); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "finding.update", itoa(id), map[string]any{
		"operator": u.Username, "changes": changes, "note": req.Note,
	})
	updated, err := s.Store.GetFinding(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, updated)
}
