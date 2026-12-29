package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// --------------------------------------------------------------------------
// 扫描任务
// --------------------------------------------------------------------------

type ScanTask struct {
	ID             int64      `json:"id"`
	DataSourceID   int64      `json:"datasource_id"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	DBInclude      string     `json:"db_include"`
	DBExclude      string     `json:"db_exclude"`
	EnableSampling bool       `json:"enable_sampling"`
	SampleRows     int        `json:"sample_rows"`
	MinConfidence  float64    `json:"min_confidence"`
	TotalJobs      int        `json:"total_jobs"`
	DoneJobs       int        `json:"done_jobs"`
	FailedJobs     int        `json:"failed_jobs"`
	Error          string     `json:"error"`
	CreatedBy      *int64     `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	FinishedAt     *time.Time `json:"finished_at"`
}

const taskCols = `id, datasource_id, name, status, db_include, db_exclude, enable_sampling,
	sample_rows, min_confidence, total_jobs, done_jobs, failed_jobs, error, created_by, created_at, finished_at`

func scanTask(row interface{ Scan(...any) error }) (*ScanTask, error) {
	t := &ScanTask{}
	err := row.Scan(&t.ID, &t.DataSourceID, &t.Name, &t.Status, &t.DBInclude, &t.DBExclude,
		&t.EnableSampling, &t.SampleRows, &t.MinConfidence, &t.TotalJobs, &t.DoneJobs,
		&t.FailedJobs, &t.Error, &t.CreatedBy, &t.CreatedAt, &t.FinishedAt)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// CreateTask 建任务并放入一个 expand 子任务（worker 抢占后列库列表展开成表级 job）。
func (s *Store) CreateTask(ctx context.Context, t *ScanTask) (*ScanTask, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	created, err := scanTask(tx.QueryRow(ctx,
		`INSERT INTO scan_tasks (datasource_id, name, db_include, db_exclude, enable_sampling,
			sample_rows, min_confidence, created_by)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+taskCols,
		t.DataSourceID, t.Name, t.DBInclude, t.DBExclude, t.EnableSampling,
		t.SampleRows, t.MinConfidence, t.CreatedBy))
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO scan_jobs (task_id, kind) VALUES ($1,'expand')`, created.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

func (s *Store) GetTask(ctx context.Context, id int64) (*ScanTask, error) {
	return scanTask(s.Pool.QueryRow(ctx, `SELECT `+taskCols+` FROM scan_tasks WHERE id=$1`, id))
}

func (s *Store) ListTasks(ctx context.Context, limit int) ([]ScanTask, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+taskCols+` FROM scan_tasks ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScanTask
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) SetTaskStatus(ctx context.Context, id int64, status, errMsg string) error {
	if status == "done" || status == "failed" || status == "cancelled" {
		_, err := s.Pool.Exec(ctx,
			`UPDATE scan_tasks SET status=$2, error=$3, finished_at=now() WHERE id=$1`, id, status, errMsg)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE scan_tasks SET status=$2, error=$3 WHERE id=$1`, id, status, errMsg)
	return err
}

// CancelTask 取消任务及其全部未完成 job。
func (s *Store) CancelTask(ctx context.Context, id int64) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`UPDATE scan_jobs SET status='cancelled', finished_at=now()
		 WHERE task_id=$1 AND status IN ('pending','running')`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE scan_tasks SET status='cancelled', finished_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// --------------------------------------------------------------------------
// 子任务队列（SKIP LOCKED）
// --------------------------------------------------------------------------

type ScanJob struct {
	ID         int64      `json:"id"`
	TaskID     int64      `json:"task_id"`
	Kind       string     `json:"kind"`
	Instance   string     `json:"instance"`
	DBName     string     `json:"db_name"`
	TableName  string     `json:"table_name"`
	Status     string     `json:"status"`
	WorkerID   string     `json:"worker_id"`
	LeaseUntil *time.Time `json:"lease_until"`
	Attempts   int        `json:"attempts"`
	Error      string     `json:"error"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

const jobCols = `id, task_id, kind, instance, db_name, table_name, status, worker_id,
	lease_until, attempts, error, created_at, finished_at`

func scanJob(row interface{ Scan(...any) error }) (*ScanJob, error) {
	j := &ScanJob{}
	err := row.Scan(&j.ID, &j.TaskID, &j.Kind, &j.Instance, &j.DBName, &j.TableName, &j.Status,
		&j.WorkerID, &j.LeaseUntil, &j.Attempts, &j.Error, &j.CreatedAt, &j.FinishedAt)
	if err != nil {
		return nil, err
	}
	return j, nil
}

var ErrNoJob = errors.New("无可用子任务")

// ClaimJob 抢一个子任务：pending 优先，其次回收 lease 过期的 running（worker 崩溃重派）。
// 最多重试 3 次的失败任务不再重派。
func (s *Store) ClaimJob(ctx context.Context, workerID string, lease time.Duration) (*ScanJob, error) {
	row := s.Pool.QueryRow(ctx, `
		UPDATE scan_jobs SET status='running', worker_id=$1,
			lease_until=now() + make_interval(secs => $2), attempts=attempts+1
		WHERE id = (
			SELECT id FROM scan_jobs
			WHERE (status='pending' OR (status='running' AND lease_until < now()))
			  AND attempts < 3
			ORDER BY (status='pending') DESC, id
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING `+jobCols, workerID, lease.Seconds())
	j, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoJob
	}
	return j, err
}

// InsertTableJobs 批量插入表级 job，并把任务置为 running、记录总数。
func (s *Store) InsertTableJobs(ctx context.Context, taskID int64, jobs []ScanJob) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	batch := &pgx.Batch{}
	for _, j := range jobs {
		batch.Queue(`INSERT INTO scan_jobs (task_id, kind, instance, db_name, table_name)
			VALUES ($1,'table',$2,$3,$4)`, taskID, j.Instance, j.DBName, j.TableName)
	}
	batch.Queue(`UPDATE scan_tasks SET status='running', total_jobs=$2 WHERE id=$1`, taskID, len(jobs))
	br := tx.SendBatch(ctx, batch)
	for range jobs {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return err
		}
	}
	if _, err := br.Exec(); err != nil {
		br.Close()
		return err
	}
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// FinishJob 完成/失败一个 job，更新任务计数；全部结束时落任务终态。
func (s *Store) FinishJob(ctx context.Context, jobID int64, ok bool, errMsg string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	status := "done"
	if !ok {
		status = "failed"
	}
	var taskID int64
	var kind string
	err = tx.QueryRow(ctx, `
		UPDATE scan_jobs SET status=$2, error=$3, finished_at=now(), lease_until=NULL
		WHERE id=$1 AND status='running' RETURNING task_id, kind`, jobID, status, errMsg).Scan(&taskID, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // 已被取消或重复上报，幂等忽略
	}
	if err != nil {
		return err
	}
	if kind != "table" {
		return tx.Commit(ctx) // expand 不计入表级进度，任务状态由 expand 流程自行维护
	}
	col := "done_jobs"
	if !ok {
		col = "failed_jobs"
	}
	// col 只取两个编译期常量之一，非外部输入
	if _, err := tx.Exec(ctx,
		`UPDATE scan_tasks SET `+col+`=`+col+`+1 WHERE id=$1`, taskID); err != nil {
		return err
	}
	var total, done, failed int
	var tstatus string
	err = tx.QueryRow(ctx,
		`SELECT total_jobs, done_jobs, failed_jobs, status FROM scan_tasks WHERE id=$1`, taskID).
		Scan(&total, &done, &failed, &tstatus)
	if err != nil {
		return err
	}
	if tstatus == "running" && total > 0 && done+failed >= total {
		final := "done"
		if failed > 0 && done == 0 {
			final = "failed"
		}
		if _, err := tx.Exec(ctx,
			`UPDATE scan_tasks SET status=$2, finished_at=now() WHERE id=$1`, taskID, final); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) ListJobs(ctx context.Context, taskID int64, limit int) ([]ScanJob, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+jobCols+` FROM scan_jobs WHERE task_id=$1 ORDER BY id LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScanJob
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *j)
	}
	return out, rows.Err()
}
