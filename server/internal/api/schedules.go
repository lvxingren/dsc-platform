package api

import (
	"net/http"
	"strconv"

	"dsc-platform/server/internal/store"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// --------------------------------------------------------------------------
// 定时扫描计划
// --------------------------------------------------------------------------

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListSchedules(r.Context())
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if items == nil {
		items = []store.Schedule{}
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	// enabled 缺省视为启用（bool 零值是 false，不能直接落到 Schedule 上）
	var req struct {
		store.Schedule
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	sc := req.Schedule
	sc.Enabled = req.Enabled == nil || *req.Enabled
	if _, err := s.Store.GetDataSource(r.Context(), sc.DataSourceID); err != nil {
		writeErr(w, 400, "数据源不存在")
		return
	}
	u := ctxUser(r.Context())
	if u != nil {
		sc.CreatedBy = u.Username
	}
	created, err := s.Store.CreateSchedule(r.Context(), &sc)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "schedule.create", itoa(created.ID), sc)
	writeJSON(w, 201, created)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var sc store.Schedule
	if err := readJSON(r, &sc); err != nil {
		writeErr(w, 400, "请求体非法")
		return
	}
	sc.ID = id
	if _, err := s.Store.GetDataSource(r.Context(), sc.DataSourceID); err != nil {
		writeErr(w, 400, "数据源不存在")
		return
	}
	updated, err := s.Store.UpdateSchedule(r.Context(), &sc)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "schedule.update", itoa(id), sc)
	writeJSON(w, 200, updated)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.Store.DeleteSchedule(r.Context(), id); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.audit(r, "schedule.delete", itoa(id), nil)
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// handleTriggerSchedule 立即执行一次（不影响 next_run_at 周期）。
func (s *Server) handleTriggerSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sc, err := s.Store.GetSchedule(r.Context(), id)
	if err != nil {
		writeErr(w, 404, "计划不存在")
		return
	}
	u := ctxUser(r.Context())
	var createdBy *int64
	if u != nil {
		createdBy = &u.ID
	}
	task, err := s.Store.CreateTask(r.Context(), &store.ScanTask{
		DataSourceID:   sc.DataSourceID,
		Name:           "手动触发·" + sc.Name,
		DBInclude:      sc.DBInclude,
		DBExclude:      sc.DBExclude,
		EnableSampling: sc.EnableSampling,
		SampleRows:     sc.SampleRows,
		MinConfidence:  sc.MinConfidence,
		CreatedBy:      createdBy,
	})
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := s.Store.SetScheduleLastTask(r.Context(), id, task.ID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.audit(r, "schedule.trigger", itoa(id), map[string]any{"task_id": task.ID})
	writeJSON(w, 201, task)
}
