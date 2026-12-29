package store

import (
	"context"
	"fmt"
	"time"

	"dsc-platform/server/internal/engine"
)

// --------------------------------------------------------------------------
// 资产快照
// --------------------------------------------------------------------------

type AssetTable struct {
	ID          int64  `json:"id"`
	TaskID      int64  `json:"task_id"`
	Instance    string `json:"instance"`
	DBName      string `json:"db_name"`
	TableName   string `json:"table_name"`
	Comment     string `json:"comment"`
	ColumnCount int    `json:"column_count"`
	DDLError    string `json:"ddl_error"`
}

type AssetColumn struct {
	ID           int64  `json:"id"`
	AssetTableID int64  `json:"asset_table_id"`
	Name         string `json:"name"`
	ColType      string `json:"col_type"`
	BaseType     string `json:"base_type"`
	Length       *int   `json:"length"`
	Nullable     bool   `json:"nullable"`
	Key          string `json:"key"`
	Comment      string `json:"comment"`
	Ordinal      int    `json:"ordinal"`
}

// SaveAssetTable 单表事务写入表+字段快照（重跑幂等）。
func (s *Store) SaveAssetTable(ctx context.Context, taskID int64, t engine.Table) (int64, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO asset_tables (task_id, instance, db_name, table_name, comment, column_count, ddl_error)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (task_id, instance, db_name, table_name)
		DO UPDATE SET comment=EXCLUDED.comment, column_count=EXCLUDED.column_count, ddl_error=EXCLUDED.ddl_error
		RETURNING id`,
		taskID, t.Instance, t.DBName, t.Name, t.Comment, len(t.Columns), t.DDLError).Scan(&id)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM asset_columns WHERE asset_table_id=$1`, id); err != nil {
		return 0, err
	}
	for i, c := range t.Columns {
		if _, err := tx.Exec(ctx, `
			INSERT INTO asset_columns (asset_table_id, name, col_type, base_type, length, nullable, key, comment, ordinal)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			id, c.Name, c.ColType, c.BaseType, c.Length, c.Nullable, c.Key, c.Comment, i); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit(ctx)
}

func (s *Store) ListAssetInstances(ctx context.Context, taskID int64) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT instance, count(DISTINCT db_name) AS dbs, count(*) AS tables, sum(column_count) AS cols
		FROM asset_tables WHERE task_id=$1 GROUP BY instance ORDER BY instance`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var inst string
		var dbs, tables, cols int64
		if err := rows.Scan(&inst, &dbs, &tables, &cols); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"instance": inst, "databases": dbs, "tables": tables, "columns": cols})
	}
	return out, rows.Err()
}

func (s *Store) ListAssetDBs(ctx context.Context, taskID int64, instance string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT db_name, count(*) AS tables, sum(column_count) AS cols
		FROM asset_tables WHERE task_id=$1 AND instance=$2 GROUP BY db_name ORDER BY db_name`, taskID, instance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var db string
		var tables, cols int64
		if err := rows.Scan(&db, &tables, &cols); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"db_name": db, "tables": tables, "columns": cols})
	}
	return out, rows.Err()
}

func (s *Store) ListAssetTables(ctx context.Context, taskID int64, instance, db string) ([]AssetTable, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, task_id, instance, db_name, table_name, comment, column_count, ddl_error
		FROM asset_tables WHERE task_id=$1 AND instance=$2 AND db_name=$3 ORDER BY table_name`,
		taskID, instance, db)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssetTable
	for rows.Next() {
		var t AssetTable
		if err := rows.Scan(&t.ID, &t.TaskID, &t.Instance, &t.DBName, &t.TableName,
			&t.Comment, &t.ColumnCount, &t.DDLError); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) ListAssetColumns(ctx context.Context, assetTableID int64) ([]AssetColumn, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, asset_table_id, name, col_type, base_type, length, nullable, key, comment, ordinal
		FROM asset_columns WHERE asset_table_id=$1 ORDER BY ordinal`, assetTableID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AssetColumn
	for rows.Next() {
		var c AssetColumn
		if err := rows.Scan(&c.ID, &c.AssetTableID, &c.Name, &c.ColType, &c.BaseType,
			&c.Length, &c.Nullable, &c.Key, &c.Comment, &c.Ordinal); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------------------
// 识别结果
// --------------------------------------------------------------------------

type Finding struct {
	ID             int64      `json:"id"`
	TaskID         int64      `json:"task_id"`
	Instance       string     `json:"instance"`
	DBName         string     `json:"db_name"`
	TableName      string     `json:"table_name"`
	TableComment   string     `json:"table_comment"`
	ColumnName     string     `json:"column_name"`
	ColType        string     `json:"col_type"`
	Length         *int       `json:"length"`
	Nullable       bool       `json:"nullable"`
	Key            string     `json:"key"`
	Comment        string     `json:"comment"`
	RuleID         string     `json:"rule_id"`
	RuleName       string     `json:"rule_name"`
	GBL1           string     `json:"gb_l1"`
	GBL2           string     `json:"gb_l2"`
	SensitivePI    bool       `json:"sensitive_pi"`
	GBLevel        string     `json:"gb_level"`
	GBGeneralLevel *int       `json:"gb_general_level"`
	JRT0197Level   string     `json:"jrt0197_level"`
	FloorBasis     string     `json:"floor_basis"`
	Confidence     float64    `json:"confidence"`
	Status         string     `json:"status"`
	Evidence       string     `json:"evidence"`
	Fragments      string     `json:"fragments"`
	Alternatives   string     `json:"alternatives"`
	Basis          string     `json:"basis"`
	ReviewStatus   string     `json:"review_status"`
	UpdatedBy      string     `json:"updated_by"`
	UpdatedAt      *time.Time `json:"updated_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

const findingCols = `id, task_id, instance, db_name, table_name, table_comment, column_name,
	col_type, length, nullable, key, comment, rule_id, rule_name, gb_l1, gb_l2, sensitive_pi,
	gb_level, gb_general_level, jrt0197_level, floor_basis, confidence, status, evidence,
	fragments, alternatives, basis, review_status, updated_by, updated_at, created_at`

func scanFinding(row interface{ Scan(...any) error }) (*Finding, error) {
	f := &Finding{}
	err := row.Scan(&f.ID, &f.TaskID, &f.Instance, &f.DBName, &f.TableName, &f.TableComment,
		&f.ColumnName, &f.ColType, &f.Length, &f.Nullable, &f.Key, &f.Comment, &f.RuleID,
		&f.RuleName, &f.GBL1, &f.GBL2, &f.SensitivePI, &f.GBLevel, &f.GBGeneralLevel,
		&f.JRT0197Level, &f.FloorBasis, &f.Confidence, &f.Status, &f.Evidence, &f.Fragments,
		&f.Alternatives, &f.Basis, &f.ReviewStatus, &f.UpdatedBy, &f.UpdatedAt, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// InsertFindings 批量写入识别结果。"待人工复核/待采样验证"状态自动进入待复核队列。
func (s *Store) InsertFindings(ctx context.Context, taskID int64, rows []engine.ManifestRow) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, m := range rows {
		review := "none"
		if m.Status == "待人工复核" || m.Status == "待采样验证" {
			review = "pending"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO findings (task_id, instance, db_name, table_name, table_comment, column_name,
				col_type, length, nullable, key, comment, rule_id, rule_name, gb_l1, gb_l2,
				sensitive_pi, gb_level, gb_general_level, jrt0197_level, floor_basis, confidence,
				status, evidence, fragments, alternatives, basis, review_status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27)`,
			taskID, m.Instance, m.DBName, m.Table, m.TableComment, m.Column, m.ColType, m.Length,
			m.Nullable, m.Key, m.Comment, m.RuleID, m.RuleName, m.GBL1, m.GBL2, m.SensitivePI,
			m.GBLevel, m.GBGeneralLevel, m.JRT0197Level, m.FloorBasis, m.Confidence, m.Status,
			m.Evidence, m.Fragments, m.Alternatives, m.Basis, review); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// FindingFilter 清单筛选条件。
type FindingFilter struct {
	TaskID       *int64
	RuleID       string
	GBL1         string
	GBLevel      int // 一般数据级 1-4，0=不限
	Status       string
	ReviewStatus string
	Keyword      string // 表名/字段名模糊
	Instance     string // Open API 精确过滤
	DBName       string
	Table        string
	Column       string
	Limit        int
	Offset       int
}

// ListFindings 动态 WHERE 全部走占位符；排序固定为 id。
func (s *Store) ListFindings(ctx context.Context, f FindingFilter) ([]Finding, int64, error) {
	where := "WHERE TRUE"
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where += fmt.Sprintf(" AND %s$%d", cond, len(args))
	}
	if f.TaskID != nil {
		add("task_id=", *f.TaskID)
	}
	if f.RuleID != "" {
		add("rule_id=", f.RuleID)
	}
	if f.GBL1 != "" {
		add("gb_l1=", f.GBL1)
	}
	if f.GBLevel > 0 {
		add("gb_general_level=", f.GBLevel)
	}
	if f.Status != "" {
		add("status=", f.Status)
	}
	if f.ReviewStatus != "" {
		add("review_status=", f.ReviewStatus)
	}
	if f.Keyword != "" {
		args = append(args, "%"+f.Keyword+"%")
		n := len(args)
		where += fmt.Sprintf(" AND (table_name ILIKE $%d OR column_name ILIKE $%d)", n, n)
	}
	if f.Instance != "" {
		add("instance=", f.Instance)
	}
	if f.DBName != "" {
		add("db_name=", f.DBName)
	}
	if f.Table != "" {
		add("table_name=", f.Table)
	}
	if f.Column != "" {
		add("column_name=", f.Column)
	}
	var total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM findings `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.Limit, f.Offset)
	query := fmt.Sprintf(`SELECT %s FROM findings %s ORDER BY id LIMIT $%d OFFSET $%d`,
		findingCols, where, len(args)-1, len(args))
	rows, err := s.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Finding
	for rows.Next() {
		fd, err := scanFinding(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *fd)
	}
	return out, total, rows.Err()
}

func (s *Store) GetFinding(ctx context.Context, id int64) (*Finding, error) {
	return scanFinding(s.Pool.QueryRow(ctx, `SELECT `+findingCols+` FROM findings WHERE id=$1`, id))
}

func (s *Store) SetFindingReviewStatus(ctx context.Context, id int64, status string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE findings SET review_status=$2 WHERE id=$1`, id, status)
	return err
}

// --------------------------------------------------------------------------
// 复核留痕
// --------------------------------------------------------------------------

type Review struct {
	ID           int64     `json:"id"`
	FindingID    int64     `json:"finding_id"`
	ReviewerID   *int64    `json:"reviewer_id"`
	ReviewerName string    `json:"reviewer_name"`
	Action       string    `json:"action"`
	NewLevel     *int      `json:"new_level"`
	Note         string    `json:"note"`
	Changes      string    `json:"changes"` // edit 动作的改前→改后 JSON
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Store) InsertReview(ctx context.Context, r Review) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO reviews (finding_id, reviewer_id, action, new_level, note, changes) VALUES ($1,$2,$3,$4,$5,$6)`,
		r.FindingID, r.ReviewerID, r.Action, r.NewLevel, r.Note, r.Changes)
	return err
}

func (s *Store) ListReviews(ctx context.Context, findingID int64) ([]Review, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT r.id, r.finding_id, r.reviewer_id, COALESCE(u.username,''), r.action, r.new_level, r.note, r.changes, r.created_at
		 FROM reviews r LEFT JOIN users u ON u.id=r.reviewer_id
		 WHERE r.finding_id=$1 ORDER BY r.id`, findingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Review
	for rows.Next() {
		var r Review
		if err := rows.Scan(&r.ID, &r.FindingID, &r.ReviewerID, &r.ReviewerName, &r.Action, &r.NewLevel, &r.Note, &r.Changes, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------------------
// 未覆盖与错误
// --------------------------------------------------------------------------

type Gap struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	Instance  string `json:"instance"`
	DBName    string `json:"db_name"`
	TableName string `json:"table_name"`
	Stage     string `json:"stage"`
	Reason    string `json:"reason"`
}

func (s *Store) InsertGap(ctx context.Context, g Gap) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO gaps (task_id, instance, db_name, table_name, stage, reason) VALUES ($1,$2,$3,$4,$5,$6)`,
		g.TaskID, g.Instance, g.DBName, g.TableName, g.Stage, g.Reason)
	return err
}

func (s *Store) ListGaps(ctx context.Context, taskID int64) ([]Gap, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, task_id, instance, db_name, table_name, stage, reason FROM gaps WHERE task_id=$1 ORDER BY id`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Gap
	for rows.Next() {
		var g Gap
		if err := rows.Scan(&g.ID, &g.TaskID, &g.Instance, &g.DBName, &g.TableName, &g.Stage, &g.Reason); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// --------------------------------------------------------------------------
// Dashboard 统计
// --------------------------------------------------------------------------

type DashboardStats struct {
	DataSources     int64            `json:"datasources"`
	Tasks           int64            `json:"tasks"`
	RunningTasks    int64            `json:"running_tasks"`
	Tables          int64            `json:"tables"`
	Columns         int64            `json:"columns"`
	Findings        int64            `json:"findings"`
	PendingReview   int64            `json:"pending_review"`
	HighRiskPending int64            `json:"high_risk_pending"`
	SensitivePI     int64            `json:"sensitive_pi"`
	ByL1            []NameCount      `json:"by_l1"`
	ByLevel         []NameCount      `json:"by_level"`
	ByStatus        []NameCount      `json:"by_status"`
	ByReview        []NameCount      `json:"by_review"`
	L1Coverage      []map[string]any `json:"l1_coverage"`
}

type NameCount struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

func (s *Store) Stats(ctx context.Context) (*DashboardStats, error) {
	st := &DashboardStats{}
	q := func(dst *int64, sql string) error {
		return s.Pool.QueryRow(ctx, sql).Scan(dst)
	}
	if err := q(&st.DataSources, `SELECT count(*) FROM datasources`); err != nil {
		return nil, err
	}
	if err := q(&st.Tasks, `SELECT count(*) FROM scan_tasks`); err != nil {
		return nil, err
	}
	if err := q(&st.RunningTasks, `SELECT count(*) FROM scan_tasks WHERE status IN ('pending','expanding','running')`); err != nil {
		return nil, err
	}
	if err := q(&st.Tables, `SELECT count(*) FROM asset_tables`); err != nil {
		return nil, err
	}
	if err := q(&st.Columns, `SELECT count(*) FROM asset_columns`); err != nil {
		return nil, err
	}
	if err := q(&st.Findings, `SELECT count(*) FROM findings`); err != nil {
		return nil, err
	}
	if err := q(&st.PendingReview, `SELECT count(*) FROM findings WHERE review_status='pending'`); err != nil {
		return nil, err
	}
	if err := q(&st.HighRiskPending, `SELECT count(*) FROM findings WHERE gb_general_level>=3 AND review_status IN ('none','pending')`); err != nil {
		return nil, err
	}
	if err := q(&st.SensitivePI, `SELECT count(*) FROM findings WHERE sensitive_pi=TRUE`); err != nil {
		return nil, err
	}
	groupScan := func(sql string) ([]NameCount, error) {
		rows, err := s.Pool.Query(ctx, sql)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []NameCount
		for rows.Next() {
			var nc NameCount
			if err := rows.Scan(&nc.Name, &nc.Count); err != nil {
				return nil, err
			}
			out = append(out, nc)
		}
		return out, rows.Err()
	}
	var err error
	if st.ByL1, err = groupScan(`SELECT gb_l1, count(*) FROM findings GROUP BY gb_l1 ORDER BY count(*) DESC`); err != nil {
		return nil, err
	}
	if st.ByLevel, err = groupScan(`SELECT coalesce('一般数据-'||gb_general_level||'级', gb_level), count(*) FROM findings GROUP BY 1 ORDER BY 1`); err != nil {
		return nil, err
	}
	if st.ByStatus, err = groupScan(`SELECT status, count(*) FROM findings GROUP BY status ORDER BY count(*) DESC`); err != nil {
		return nil, err
	}
	if st.ByReview, err = groupScan(`SELECT review_status, count(*) FROM findings GROUP BY review_status ORDER BY count(*) DESC`); err != nil {
		return nil, err
	}
	// 附录B 16 类覆盖
	l1count := map[string]int64{}
	for _, nc := range st.ByL1 {
		l1count[nc.Name] = nc.Count
	}
	for _, l1 := range engine.AppendixBL1 {
		st.L1Coverage = append(st.L1Coverage, map[string]any{
			"l1": l1, "count": l1count[l1], "covered": l1count[l1] > 0,
		})
	}
	return st, nil
}
