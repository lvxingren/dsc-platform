package store

import (
	"context"
	"fmt"
	"time"
)

// Schedule 定时扫描计划：到点自动创建扫描任务。
// kind=interval 每 interval_minutes 分钟；kind=daily 每天 daily_time（HH:MM，服务器本地时区）。
type Schedule struct {
	ID              int64      `json:"id"`
	DataSourceID    int64      `json:"datasource_id"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	IntervalMinutes int        `json:"interval_minutes"`
	DailyTime       string     `json:"daily_time"`
	DBInclude       string     `json:"db_include"`
	DBExclude       string     `json:"db_exclude"`
	EnableSampling  bool       `json:"enable_sampling"`
	SampleRows      int        `json:"sample_rows"`
	MinConfidence   float64    `json:"min_confidence"`
	Enabled         bool       `json:"enabled"`
	LastRunAt       *time.Time `json:"last_run_at"`
	NextRunAt       time.Time  `json:"next_run_at"`
	LastTaskID      *int64     `json:"last_task_id"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

const scheduleCols = `id, datasource_id, name, kind, interval_minutes, daily_time,
	db_include, db_exclude, enable_sampling, sample_rows, min_confidence, enabled,
	last_run_at, next_run_at, last_task_id, created_by, created_at, updated_at`

func scanSchedule(row interface{ Scan(...any) error }) (*Schedule, error) {
	s := &Schedule{}
	err := row.Scan(&s.ID, &s.DataSourceID, &s.Name, &s.Kind, &s.IntervalMinutes, &s.DailyTime,
		&s.DBInclude, &s.DBExclude, &s.EnableSampling, &s.SampleRows, &s.MinConfidence, &s.Enabled,
		&s.LastRunAt, &s.NextRunAt, &s.LastTaskID, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// NextRun 计算下一次触发时间。
func (s *Schedule) NextRun(from time.Time) (time.Time, error) {
	if s.Kind == "interval" {
		if s.IntervalMinutes < 1 {
			return time.Time{}, fmt.Errorf("间隔分钟数必须 ≥ 1")
		}
		return from.Add(time.Duration(s.IntervalMinutes) * time.Minute), nil
	}
	t, err := time.Parse("15:04", s.DailyTime)
	if err != nil {
		return time.Time{}, fmt.Errorf("每日时间格式须为 HH:MM")
	}
	next := time.Date(from.Year(), from.Month(), from.Day(), t.Hour(), t.Minute(), 0, 0, from.Location())
	if !next.After(from) {
		next = next.Add(24 * time.Hour)
	}
	return next, nil
}

// Validate 创建/更新前校验。
func (s *Schedule) Validate() error {
	if s.Kind != "interval" && s.Kind != "daily" {
		return fmt.Errorf("kind 必须是 interval/daily")
	}
	if _, err := s.NextRun(time.Now()); err != nil {
		return err
	}
	if s.SampleRows < 1 || s.SampleRows > 1000 {
		return fmt.Errorf("采样行数须在 1-1000")
	}
	if s.MinConfidence < 0 || s.MinConfidence > 1 {
		return fmt.Errorf("最小置信度须在 0-1")
	}
	return nil
}

func (s *Store) ListSchedules(ctx context.Context) ([]Schedule, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+scheduleCols+` FROM scan_schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Schedule
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sc)
	}
	return out, rows.Err()
}

func (s *Store) GetSchedule(ctx context.Context, id int64) (*Schedule, error) {
	return scanSchedule(s.Pool.QueryRow(ctx, `SELECT `+scheduleCols+` FROM scan_schedules WHERE id=$1`, id))
}

func (s *Store) CreateSchedule(ctx context.Context, sc *Schedule) (*Schedule, error) {
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	next, _ := sc.NextRun(time.Now())
	return scanSchedule(s.Pool.QueryRow(ctx, `
INSERT INTO scan_schedules (datasource_id, name, kind, interval_minutes, daily_time,
  db_include, db_exclude, enable_sampling, sample_rows, min_confidence, enabled, next_run_at, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING `+scheduleCols,
		sc.DataSourceID, sc.Name, sc.Kind, sc.IntervalMinutes, sc.DailyTime,
		sc.DBInclude, sc.DBExclude, sc.EnableSampling, sc.SampleRows, sc.MinConfidence,
		sc.Enabled, next, sc.CreatedBy))
}

func (s *Store) UpdateSchedule(ctx context.Context, sc *Schedule) (*Schedule, error) {
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	next, _ := sc.NextRun(time.Now())
	return scanSchedule(s.Pool.QueryRow(ctx, `
UPDATE scan_schedules SET datasource_id=$2, name=$3, kind=$4, interval_minutes=$5, daily_time=$6,
  db_include=$7, db_exclude=$8, enable_sampling=$9, sample_rows=$10, min_confidence=$11,
  enabled=$12, next_run_at=$13, updated_at=now()
WHERE id=$1 RETURNING `+scheduleCols,
		sc.ID, sc.DataSourceID, sc.Name, sc.Kind, sc.IntervalMinutes, sc.DailyTime,
		sc.DBInclude, sc.DBExclude, sc.EnableSampling, sc.SampleRows, sc.MinConfidence,
		sc.Enabled, next))
}

func (s *Store) DeleteSchedule(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM scan_schedules WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("计划不存在")
	}
	return nil
}

// ClaimDueSchedules 原子抢占到点计划（FOR UPDATE SKIP LOCKED，多 worker 不重复触发）。
// 在事务内推进 next_run_at 并记录 last_run_at，返回抢占到的计划。
func (s *Store) ClaimDueSchedules(ctx context.Context) ([]Schedule, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
SELECT `+scheduleCols+` FROM scan_schedules
WHERE enabled AND next_run_at <= now()
ORDER BY next_run_at FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return nil, err
	}
	var due []Schedule
	for rows.Next() {
		sc, err := scanSchedule(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		due = append(due, *sc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := time.Now()
	for i := range due {
		next, err := due[i].NextRun(now)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE scan_schedules SET last_run_at=$2, next_run_at=$3 WHERE id=$1`,
			due[i].ID, now, next); err != nil {
			return nil, err
		}
		due[i].NextRunAt = next
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return due, nil
}

// SetScheduleLastTask 记录计划最近一次触发的任务。
func (s *Store) SetScheduleLastTask(ctx context.Context, id, taskID int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE scan_schedules SET last_task_id=$2 WHERE id=$1`, id, taskID)
	return err
}

// LatestDoneTask 数据源最近一次完成的扫描任务（资产目录按数据源展示用）。
func (s *Store) LatestDoneTask(ctx context.Context, datasourceID int64) (*ScanTask, error) {
	t, err := scanTask(s.Pool.QueryRow(ctx,
		`SELECT `+taskCols+` FROM scan_tasks WHERE datasource_id=$1 AND status='done' ORDER BY id DESC LIMIT 1`,
		datasourceID))
	if err != nil {
		return nil, err
	}
	return t, nil
}
