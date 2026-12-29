// Package worker 分布式扫描 worker：从 PG 队列抢子任务，只读采集 + 识别 + 落结果。
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"regexp"
	"sync"
	"time"

	"dsc-platform/server/internal/connector"
	"dsc-platform/server/internal/engine"
	"dsc-platform/server/internal/secret"
	"dsc-platform/server/internal/store"
)

const (
	leaseDuration = 5 * time.Minute
	pollInterval  = 2 * time.Second
	maxConcurrent = 4 // 单 worker 并发处理子任务数
)

// 系统库默认排除（与原型 config.example.json 口径一致）。
var defaultExclude = map[string]string{
	"direct_mysql": `^(information_schema|performance_schema|mysql|sys|test)$`,
	"direct_pg":    `^(template0|template1)$`, // PG 库级排除；系统 schema 在 collector 列表时排除
	"archery":      `^(information_schema|performance_schema|mysql|sys|test)$`,
}

type Worker struct {
	ID    string
	Store *store.Store
	Box   *secret.Box

	sem chan struct{}

	mu         sync.Mutex
	collectors map[int64]connector.Collector // 数据源级连接复用
}

func New(id string, s *store.Store, box *secret.Box) *Worker {
	return &Worker{
		ID: id, Store: s, Box: box,
		sem:        make(chan struct{}, maxConcurrent),
		collectors: map[int64]connector.Collector{},
	}
}

// Run 主循环：抢任务 → 并发处理。ctx 取消时优雅退出。
func (w *Worker) Run(ctx context.Context) {
	log.Printf("[worker %s] 启动，并发=%d", w.ID, maxConcurrent)
	go w.runScheduler(ctx)
	var wg sync.WaitGroup
	for {
		if ctx.Err() != nil {
			break
		}
		job, err := w.Store.ClaimJob(ctx, w.ID, leaseDuration)
		if errors.Is(err, store.ErrNoJob) {
			select {
			case <-ctx.Done():
			case <-time.After(pollInterval):
			}
			continue
		}
		if err != nil {
			log.Printf("[worker %s] 抢任务失败: %v", w.ID, err)
			select {
			case <-ctx.Done():
			case <-time.After(pollInterval):
			}
			continue
		}
		w.sem <- struct{}{}
		wg.Add(1)
		go func(j *store.ScanJob) {
			defer wg.Done()
			defer func() { <-w.sem }()
			w.process(ctx, j)
		}(job)
	}
	wg.Wait()
	w.mu.Lock()
	for _, c := range w.collectors {
		c.Close()
	}
	w.mu.Unlock()
	log.Printf("[worker %s] 退出", w.ID)
}

func (w *Worker) process(ctx context.Context, j *store.ScanJob) {
	jobCtx, cancel := context.WithTimeout(ctx, leaseDuration-time.Minute)
	defer cancel()
	var err error
	switch j.Kind {
	case "expand":
		err = w.expand(jobCtx, j)
	case "table":
		err = w.scanTable(jobCtx, j)
	}
	if err != nil {
		log.Printf("[worker %s] job %d (%s %s/%s/%s) 失败: %v",
			w.ID, j.ID, j.Kind, j.Instance, j.DBName, j.TableName, err)
		_ = w.Store.FinishJob(ctx, j.ID, false, err.Error())
		w.maybeNotify(ctx, j.TaskID)
		return
	}
	_ = w.Store.FinishJob(ctx, j.ID, true, "")
	w.maybeNotify(ctx, j.TaskID)
}

// --------------------------------------------------------------------------
// 连接管理
// --------------------------------------------------------------------------

func (w *Worker) collector(ctx context.Context, ds *store.DataSource) (connector.Collector, error) {
	w.mu.Lock()
	if c, ok := w.collectors[ds.ID]; ok {
		w.mu.Unlock()
		return c, nil
	}
	w.mu.Unlock()

	password := ""
	if len(ds.CredentialEnc) > 0 {
		plain, err := w.Box.Open(ds.CredentialEnc)
		if err != nil {
			return nil, fmt.Errorf("凭据解密失败: %w", err)
		}
		password = string(plain)
	}
	var c connector.Collector
	var err error
	switch ds.Kind {
	case "direct_mysql":
		c, err = connector.NewMySQL(ctx, ds.Name, ds.Host, ds.Port, ds.Username, password)
	case "direct_pg":
		c, err = connector.NewPG(ctx, ds.Name, ds.Host, ds.Port, ds.Username, password, "")
	case "archery":
		ac := connector.NewArchery(ds.BaseURL, ds.Username, password, 480)
		if err := ac.Login(ctx); err != nil {
			return nil, err
		}
		c = ac
	default:
		return nil, fmt.Errorf("未知数据源类型: %s", ds.Kind)
	}
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	// 双检：并发下可能已有别的 goroutine 建好
	if existing, ok := w.collectors[ds.ID]; ok {
		w.mu.Unlock()
		c.Close()
		return existing, nil
	}
	w.collectors[ds.ID] = c
	w.mu.Unlock()
	return c, nil
}

// --------------------------------------------------------------------------
// expand：列实例/库/表 → 生成表级 job
// --------------------------------------------------------------------------

func (w *Worker) expand(ctx context.Context, j *store.ScanJob) error {
	task, err := w.Store.GetTask(ctx, j.TaskID)
	if err != nil {
		return err
	}
	if task.Status == "cancelled" {
		return nil
	}
	ds, err := w.Store.GetDataSource(ctx, task.DataSourceID)
	if err != nil {
		return err
	}
	col, err := w.collector(ctx, ds)
	if err != nil {
		_ = w.Store.SetTaskStatus(ctx, task.ID, "failed", err.Error())
		return err
	}
	_ = w.Store.SetTaskStatus(ctx, task.ID, "expanding", "")
	log.Printf("[worker %s] 任务 #%d「%s」开始展开数据源 #%d", w.ID, task.ID, task.Name, ds.ID)

	instances, err := col.ListInstances(ctx)
	if err != nil {
		_ = w.Store.SetTaskStatus(ctx, task.ID, "failed", "列实例: "+err.Error())
		return err
	}
	// Archery 通道支持 extra.instances 过滤
	if ds.Kind == "archery" && len(ds.Extra) > 0 {
		var extra struct {
			Instances []string `json:"instances"`
		}
		if json.Unmarshal(ds.Extra, &extra) == nil && len(extra.Instances) > 0 {
			want := map[string]bool{}
			for _, n := range extra.Instances {
				want[n] = true
			}
			var filtered []string
			for _, n := range instances {
				if want[n] {
					filtered = append(filtered, n)
				}
			}
			instances = filtered
		}
	}
	if len(instances) == 0 {
		_ = w.Store.SetTaskStatus(ctx, task.ID, "failed", "没有可扫描的实例")
		return fmt.Errorf("没有可扫描的实例")
	}

	exclude := task.DBExclude
	if exclude == "" {
		exclude = defaultExclude[ds.Kind]
	}
	var incRe, excRe *regexp.Regexp
	if task.DBInclude != "" {
		if incRe, err = regexp.Compile(task.DBInclude); err != nil {
			return fmt.Errorf("db_include 正则非法: %w", err)
		}
	}
	if exclude != "" {
		if excRe, err = regexp.Compile(exclude); err != nil {
			return fmt.Errorf("db_exclude 正则非法: %w", err)
		}
	}

	var jobs []store.ScanJob
	for _, inst := range instances {
		dbs, err := col.ListDatabases(ctx, inst)
		if err != nil {
			_ = w.Store.InsertGap(ctx, store.Gap{TaskID: task.ID, Instance: inst, Stage: "列库", Reason: err.Error()})
			continue
		}
		for _, db := range dbs {
			if incRe != nil && !incRe.MatchString(db) {
				_ = w.Store.InsertGap(ctx, store.Gap{TaskID: task.ID, Instance: inst, DBName: db,
					Stage: "过滤", Reason: "不匹配 db_include"})
				continue
			}
			if excRe != nil && excRe.MatchString(db) {
				continue // 系统库静默排除，与原型一致
			}
			tables, err := col.ListTables(ctx, inst, db)
			if err != nil {
				_ = w.Store.InsertGap(ctx, store.Gap{TaskID: task.ID, Instance: inst, DBName: db,
					Stage: "列表", Reason: err.Error()})
				continue
			}
			for _, tb := range tables {
				jobs = append(jobs, store.ScanJob{Instance: inst, DBName: db, TableName: tb})
			}
		}
	}
	if len(jobs) == 0 {
		_ = w.Store.SetTaskStatus(ctx, task.ID, "done", "")
		return nil
	}
	return w.Store.InsertTableJobs(ctx, task.ID, jobs)
}

// --------------------------------------------------------------------------
// table：结构 → 采样 → 识别 → 落资产与结果
// --------------------------------------------------------------------------

func (w *Worker) scanTable(ctx context.Context, j *store.ScanJob) error {
	task, err := w.Store.GetTask(ctx, j.TaskID)
	if err != nil {
		return err
	}
	if task.Status == "cancelled" {
		return nil
	}
	ds, err := w.Store.GetDataSource(ctx, task.DataSourceID)
	if err != nil {
		return err
	}
	col, err := w.collector(ctx, ds)
	if err != nil {
		return err
	}

	t, err := col.DescribeTable(ctx, j.Instance, j.DBName, j.TableName)
	if err != nil {
		t.DDLError = err.Error()
		_ = w.Store.InsertGap(ctx, store.Gap{TaskID: task.ID, Instance: j.Instance,
			DBName: j.DBName, TableName: j.TableName, Stage: "表结构", Reason: err.Error()})
	}
	if _, err := w.Store.SaveAssetTable(ctx, task.ID, t); err != nil {
		return fmt.Errorf("写资产快照: %w", err)
	}
	if t.DDLError != "" || len(t.Columns) == 0 {
		return nil
	}

	var samples map[string][]string
	if task.EnableSampling {
		samples, err = col.SampleTable(ctx, t, task.SampleRows)
		if err != nil {
			_ = w.Store.InsertGap(ctx, store.Gap{TaskID: task.ID, Instance: j.Instance,
				DBName: j.DBName, TableName: j.TableName, Stage: "采样", Reason: err.Error()})
			samples = nil // 降级为仅元数据信号
		}
	}

	disabled, err := w.Store.DisabledRuleIDs(ctx)
	if err != nil {
		return err
	}
	customs, err := w.Store.EnabledCustomRules(ctx)
	if err != nil {
		return err
	}
	rows := identifyTable(t, samples, task.MinConfidence, disabled, customs)
	if err := w.Store.InsertFindings(ctx, task.ID, rows); err != nil {
		return fmt.Errorf("写识别结果: %w", err)
	}
	// 采样值到此离开作用域，全程不落明文
	return nil
}

// runScheduler 定时计划调度：每 30s 抢占到点计划（行锁，多 worker 不重复），
// 创建扫描任务投入既有队列。计划触发与表级扫描共用 worker 集群。
func (w *Worker) runScheduler(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		due, err := w.Store.ClaimDueSchedules(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("[worker %s] 定时计划抢占失败: %v", w.ID, err)
			}
			continue
		}
		for _, sc := range due {
			task, err := w.Store.CreateTask(ctx, &store.ScanTask{
				DataSourceID:   sc.DataSourceID,
				Name:           "定时·" + sc.Name,
				DBInclude:      sc.DBInclude,
				DBExclude:      sc.DBExclude,
				EnableSampling: sc.EnableSampling,
				SampleRows:     sc.SampleRows,
				MinConfidence:  sc.MinConfidence,
			})
			if err != nil {
				log.Printf("[worker %s] 定时计划 #%d 建任务失败: %v", w.ID, sc.ID, err)
				continue
			}
			if err := w.Store.SetScheduleLastTask(ctx, sc.ID, task.ID); err != nil {
				log.Printf("[worker %s] 定时计划 #%d 记录任务失败: %v", w.ID, sc.ID, err)
			}
			log.Printf("[worker %s] 定时计划 #%d「%s」触发任务 #%d", w.ID, sc.ID, sc.Name, task.ID)
		}
	}
}

// identifyTable 表级识别（等价原型 build_manifest 的单表切片），支持规则停用与自定义规则。
func identifyTable(t engine.Table, samples map[string][]string, minConf float64, disabled map[string]bool, customs []engine.Rule) []engine.ManifestRow {
	rules := engine.Rules
	if len(customs) > 0 {
		rules = append(append([]engine.Rule{}, engine.Rules...), customs...)
	}
	if len(disabled) == 0 {
		return engine.BuildManifestWithRules(rules, []engine.Table{t}, map[engine.SampleKey]map[string][]string{
			{Instance: t.Instance, DB: t.DBName, Table: t.Name}: samples,
		}, minConf)
	}
	var rows []engine.ManifestRow
	for _, c := range t.Columns {
		hits := engine.IdentifyColumnWith(rules, c, samples[c.Name])
		var kept []engine.Hit
		for _, h := range hits {
			if h.Confidence >= minConf && !disabled[h.Rule.RuleID] {
				kept = append(kept, h)
			}
		}
		if len(kept) == 0 {
			continue
		}
		top := kept[0]
		rest := kept[1:]
		if len(rest) > 3 {
			rest = rest[:3]
		}
		alts := ""
		for i, h := range rest {
			if i > 0 {
				alts += "；"
			}
			alts += fmt.Sprintf("%s %s %.2f", h.Rule.RuleID, h.Rule.Name, h.Confidence)
		}
		frags := ""
		for i, f := range top.Fragments {
			if i > 0 {
				frags += " | "
			}
			frags += f
		}
		rows = append(rows, engine.ManifestRow{
			Instance: t.Instance, DBName: t.DBName, Table: t.Name, TableComment: t.Comment,
			Column: c.Name, ColType: c.ColType, Length: c.Length, Nullable: c.Nullable,
			Key: c.Key, Comment: c.Comment,
			RuleID: top.Rule.RuleID, RuleName: top.Rule.Name,
			GBL1: top.Rule.GBL1, GBL2: top.Rule.GBL2, SensitivePI: top.Rule.SensitivePI,
			GBLevel: top.Grade.GBLevel, GBGeneralLevel: top.Grade.GBGeneralLevel,
			JRT0197Level: top.Grade.JRT0197Level, FloorBasis: top.Grade.FloorBasis,
			Confidence: math.RoundToEven(top.Confidence*100) / 100, Status: top.Status, Evidence: top.Evidence(),
			Fragments: frags, Alternatives: alts,
			Basis: top.Rule.Basis + "；" + top.Grade.Basis,
		})
	}
	return rows
}
