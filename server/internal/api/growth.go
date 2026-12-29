package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"dsc-platform/server/internal/notify"
)

// --------------------------------------------------------------------------
// 任务结果对比（增量变化监测）
// --------------------------------------------------------------------------

func (s *Server) handleTaskDiff(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	task, err := s.Store.GetTask(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "任务不存在")
		return
	}
	if task.Status != "done" {
		writeErr(w, 400, "仅已完成的任务可对比")
		return
	}
	baseID := int64(0)
	if v := r.URL.Query().Get("against"); v != "" {
		baseID, err = parseID(v)
		if err != nil {
			writeErr(w, 400, "against 非法")
			return
		}
	} else {
		prev, err := s.Store.PrevDoneTask(r.Context(), task.DataSourceID, id)
		if err != nil {
			writeErr(w, 400, "该数据源没有更早的已完成任务，无法对比")
			return
		}
		baseID = prev.ID
	}
	base, err := s.Store.GetTask(r.Context(), baseID)
	if err != nil {
		writeErr(w, 404, "基准任务不存在")
		return
	}
	if base.DataSourceID != task.DataSourceID {
		writeErr(w, 400, "只能对比同一数据源的任务")
		return
	}
	d, err := s.Store.DiffTasks(r.Context(), baseID, id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"diff": d, "base_task": base, "target_task": task})
}

// --------------------------------------------------------------------------
// 批量复核
// --------------------------------------------------------------------------

func (s *Server) handleBatchReview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []int64 `json:"ids"`
		Action string  `json:"action"` // confirm / reject
		Note   string  `json:"note"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if req.Action != "confirm" && req.Action != "reject" {
		writeErr(w, 400, "批量操作仅支持 confirm/reject（改级请逐条处理）")
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 500 {
		writeErr(w, 400, "一次须选择 1-500 条")
		return
	}
	if req.Note == "" {
		writeErr(w, 400, "批量复核必须填写说明")
		return
	}
	u := ctxUser(r.Context())
	n, err := s.Store.BatchReview(r.Context(), req.IDs, req.Action, req.Note, u.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "finding.batch_review", fmt.Sprintf("%d条", n),
		map[string]any{"action": req.Action, "ids": req.IDs, "note": req.Note, "updated": n})
	writeJSON(w, 200, map[string]any{"updated": n})
}

// --------------------------------------------------------------------------
// Webhook 通知配置
// --------------------------------------------------------------------------

func (s *Server) handleGetWebhook(w http.ResponseWriter, r *http.Request) {
	c, err := notify.Load(r.Context(), s.Store)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) handlePutWebhook(w http.ResponseWriter, r *http.Request) {
	var c notify.Config
	if err := readJSON(r, &c); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	if err := notify.Save(r.Context(), s.Store, c); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "settings.webhook", notify.SettingKey, c)
	writeJSON(w, 200, c)
}

func (s *Server) handleTestWebhook(w http.ResponseWriter, r *http.Request) {
	c, err := notify.Load(r.Context(), s.Store)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if c.URL == "" {
		writeErr(w, 400, "请先保存 webhook URL")
		return
	}
	payload := map[string]any{
		"event": "test",
		"text":  "数据分类分级平台 webhook 连通性测试",
		"at":    time.Now().Format(time.RFC3339),
	}
	if err := notify.Send(r.Context(), c.URL, payload); err != nil {
		writeErr(w, 502, "发送失败: "+err.Error())
		return
	}
	s.audit(r, "settings.webhook.test", notify.SettingKey, map[string]string{"url": c.URL})
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// --------------------------------------------------------------------------
// 审计导出（CSV，带 BOM 供 Excel 直接打开）
// --------------------------------------------------------------------------

func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request) {
	items, _, err := s.Store.ListAudit(r.Context(), 10000, 0)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="audit_%s.csv"`, time.Now().Format("20060102_150405")))
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"ID", "时间", "用户", "动作", "对象", "详情", "IP"})
	for _, a := range items {
		detail := string(a.Detail)
		if !json.Valid(a.Detail) {
			detail = ""
		}
		_ = cw.Write([]string{
			itoa(a.ID), a.CreatedAt.Format("2006-01-02 15:04:05"), a.Username,
			a.Action, a.Target, detail, a.IP,
		})
	}
	cw.Flush()
	s.audit(r, "audit.export", "", map[string]any{"rows": len(items)})
}
