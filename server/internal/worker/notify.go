package worker

import (
	"context"
	"log"

	"dsc-platform/server/internal/notify"
)

// maybeNotify 任务到终态后尝试推送 webhook。
// 通过 notified_at 原子认领，多 worker 只推送一次；同时打任务级生命周期日志。
func (w *Worker) maybeNotify(ctx context.Context, taskID int64) {
	claimed, err := w.Store.ClaimTaskNotify(ctx, taskID)
	if err != nil || !claimed {
		return
	}
	info, err := w.Store.GetTaskNotifyInfo(ctx, taskID)
	if err != nil {
		log.Printf("[worker %s] 任务 #%d 通知信息读取失败: %v", w.ID, taskID, err)
		return
	}
	t := info.Task
	log.Printf("[worker %s] 任务 #%d「%s」%s：表 %d 成功/%d 失败，识别 %d 条（高危 %d），耗时 %.1fs",
		w.ID, t.ID, t.Name, t.Status, t.DoneJobs, t.FailedJobs, info.Findings, info.HighRisk, info.DurationS)

	cfg, err := notify.Load(ctx, w.Store)
	if err != nil || !cfg.Enabled || cfg.URL == "" {
		return
	}
	if t.Status == "done" && !cfg.OnDone {
		return
	}
	if t.Status == "failed" && !cfg.OnFailed {
		return
	}
	payload := map[string]any{
		"event": "scan." + t.Status,
		"task": map[string]any{
			"id": t.ID, "name": t.Name, "status": t.Status,
			"datasource": info.DSName, "total_jobs": t.TotalJobs,
			"done_jobs": t.DoneJobs, "failed_jobs": t.FailedJobs,
			"duration_seconds": info.DurationS, "finished_at": t.FinishedAt,
		},
		"stats": map[string]any{
			"findings": info.Findings, "high_risk": info.HighRisk, "pending_review": info.Pending,
		},
	}
	if err := notify.Send(ctx, cfg.URL, payload); err != nil {
		log.Printf("[worker %s] 任务 #%d webhook 推送失败: %v", w.ID, taskID, err)
		return
	}
	log.Printf("[worker %s] 任务 #%d webhook 已推送（%s）", w.ID, taskID, t.Status)
}
