package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// GetSetting 读取平台设置（不存在返回空串）。
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.Pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

// SetSetting 写入平台设置（upsert）。
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO app_settings (key, value, updated_at) VALUES ($1,$2,now())
ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, value)
	return err
}

// ClaimTaskNotify 原子认领"已到终态但尚未通知"的任务；认领成功返回 true。
// 多 worker 并发下只有一个能认领，避免重复推送。
func (s *Store) ClaimTaskNotify(ctx context.Context, taskID int64) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
UPDATE scan_tasks SET notified_at=now()
WHERE id=$1 AND status IN ('done','failed') AND notified_at IS NULL`, taskID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// TaskNotifyInfo 通知载荷所需的任务概览。
type TaskNotifyInfo struct {
	Task      *ScanTask
	DSName    string
	Findings  int64
	HighRisk  int64
	Pending   int64
	DurationS float64
}

// GetTaskNotifyInfo 任务 + 数据源名 + 结果统计。
func (s *Store) GetTaskNotifyInfo(ctx context.Context, taskID int64) (*TaskNotifyInfo, error) {
	t, err := s.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	info := &TaskNotifyInfo{Task: t}
	if err := s.Pool.QueryRow(ctx, `SELECT name FROM datasources WHERE id=$1`, t.DataSourceID).Scan(&info.DSName); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE gb_general_level>=3), count(*) FILTER (WHERE review_status='pending')
FROM findings WHERE task_id=$1`, taskID).Scan(&info.Findings, &info.HighRisk, &info.Pending); err != nil {
		return nil, err
	}
	if t.FinishedAt != nil {
		info.DurationS = t.FinishedAt.Sub(t.CreatedAt).Seconds()
	}
	return info, nil
}

// BatchReview 批量确认/驳回：事务内逐条更新状态并写复核留痕。
func (s *Store) BatchReview(ctx context.Context, ids []int64, action, note string, reviewerID int64) (int64, error) {
	status := "confirmed"
	if action == "reject" {
		status = "rejected"
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var n int64
	for _, id := range ids {
		tag, err := tx.Exec(ctx, `UPDATE findings SET review_status=$2 WHERE id=$1`, id, status)
		if err != nil {
			return 0, err
		}
		if tag.RowsAffected() == 0 {
			continue // 不存在的 id 跳过
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO reviews (finding_id, reviewer_id, action, note) VALUES ($1,$2,$3,$4)`,
			id, reviewerID, action, note); err != nil {
			return 0, err
		}
		n++
	}
	return n, tx.Commit(ctx)
}

// --------------------------------------------------------------------------
// 任务结果对比（增量变化监测）
// --------------------------------------------------------------------------

type DiffItem struct {
	Instance   string  `json:"instance"`
	DBName     string  `json:"db_name"`
	TableName  string  `json:"table_name"`
	ColumnName string  `json:"column_name"`
	RuleID     string  `json:"rule_id"`
	RuleName   string  `json:"rule_name"`
	GBL1       string  `json:"gb_l1"`
	Level      *int    `json:"level"`
	Confidence float64 `json:"confidence"`
}

type DiffChange struct {
	DiffItem
	OldRuleID string   `json:"old_rule_id"`
	OldGBL1   string   `json:"old_gb_l1"`
	OldLevel  *int     `json:"old_level"`
	Changes   []string `json:"changes"` // level / category / rule
}

type TaskDiff struct {
	BaseTaskID     int64        `json:"base_task_id"`
	TargetTaskID   int64        `json:"target_task_id"`
	Added          []DiffItem   `json:"added"`
	Removed        []DiffItem   `json:"removed"`
	Changed        []DiffChange `json:"changed"`
	AddedCount     int          `json:"added_count"`
	RemovedCount   int          `json:"removed_count"`
	ChangedCount   int          `json:"changed_count"`
	BaseFindings   int64        `json:"base_findings"`
	TargetFindings int64        `json:"target_findings"`
}

type diffRow struct {
	inst, db, table, col, ruleID, ruleName, l1 string
	level                                      *int
	conf                                       float64
}

func (s *Store) diffRows(ctx context.Context, taskID int64) (map[string]diffRow, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT instance, db_name, table_name, column_name, rule_id, rule_name, gb_l1, gb_general_level, confidence
FROM findings WHERE task_id=$1`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]diffRow{}
	for rows.Next() {
		var r diffRow
		if err := rows.Scan(&r.inst, &r.db, &r.table, &r.col, &r.ruleID, &r.ruleName, &r.l1, &r.level, &r.conf); err != nil {
			return nil, err
		}
		out[r.inst+"\x00"+r.db+"\x00"+r.table+"\x00"+r.col] = r
	}
	return out, rows.Err()
}

func (r diffRow) item() DiffItem {
	return DiffItem{Instance: r.inst, DBName: r.db, TableName: r.table, ColumnName: r.col,
		RuleID: r.ruleID, RuleName: r.ruleName, GBL1: r.l1, Level: r.level, Confidence: r.conf}
}

func levelEq(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// DiffTasks 对比两次扫描的识别结果：新增/消失/级别或类别或规则变化。
func (s *Store) DiffTasks(ctx context.Context, baseID, targetID int64) (*TaskDiff, error) {
	base, err := s.diffRows(ctx, baseID)
	if err != nil {
		return nil, err
	}
	target, err := s.diffRows(ctx, targetID)
	if err != nil {
		return nil, err
	}
	d := &TaskDiff{BaseTaskID: baseID, TargetTaskID: targetID,
		BaseFindings: int64(len(base)), TargetFindings: int64(len(target)),
		Added: []DiffItem{}, Removed: []DiffItem{}, Changed: []DiffChange{}}
	for k, t := range target {
		b, ok := base[k]
		if !ok {
			d.Added = append(d.Added, t.item())
			continue
		}
		var changes []string
		if !levelEq(b.level, t.level) {
			changes = append(changes, "level")
		}
		if b.l1 != t.l1 {
			changes = append(changes, "category")
		}
		if b.ruleID != t.ruleID {
			changes = append(changes, "rule")
		}
		if len(changes) > 0 {
			d.Changed = append(d.Changed, DiffChange{DiffItem: t.item(),
				OldRuleID: b.ruleID, OldGBL1: b.l1, OldLevel: b.level, Changes: changes})
		}
	}
	for k, b := range base {
		if _, ok := target[k]; !ok {
			d.Removed = append(d.Removed, b.item())
		}
	}
	d.AddedCount, d.RemovedCount, d.ChangedCount = len(d.Added), len(d.Removed), len(d.Changed)
	// 每类至多返回 500 条明细，计数保留全量
	if len(d.Added) > 500 {
		d.Added = d.Added[:500]
	}
	if len(d.Removed) > 500 {
		d.Removed = d.Removed[:500]
	}
	if len(d.Changed) > 500 {
		d.Changed = d.Changed[:500]
	}
	return d, nil
}

// PrevDoneTask 同数据源上一次完成的扫描任务（id 小于当前）。
func (s *Store) PrevDoneTask(ctx context.Context, datasourceID, beforeID int64) (*ScanTask, error) {
	return scanTask(s.Pool.QueryRow(ctx,
		`SELECT `+taskCols+` FROM scan_tasks
WHERE datasource_id=$1 AND status='done' AND id<$2 ORDER BY id DESC LIMIT 1`, datasourceID, beforeID))
}
