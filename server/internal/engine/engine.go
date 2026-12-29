package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// --------------------------------------------------------------------------
// 元数据模型（与原型 collect.py 的 Column/Table 对齐）
// --------------------------------------------------------------------------

// Column 字段元数据。
type Column struct {
	Name     string
	ColType  string // 原始类型，如 varchar(64)
	BaseType string // 归一化，如 varchar
	Length   *int
	Nullable bool
	Default  *string
	Key      string // PRI / UNI / MUL / ''
	Extra    string
	Comment  string
}

// Table 表元数据。
type Table struct {
	Instance string
	DBName   string
	Name     string
	Comment  string
	Columns  []Column
	DDLError string
}

// SampleKey 采样索引键。
type SampleKey struct {
	Instance, DB, Table string
}

// --------------------------------------------------------------------------
// 识别
// --------------------------------------------------------------------------

// 落盘时禁止保留任何片段的规则。
var noFragmentRuleIDs = map[string]bool{"R010": true, "R017": true}

const maxFragmentsPerColumn = 2

// MaskValue 保留首 3 尾 2，中间全掩码；6 字符及以下全掩码。按 rune 计长。
func MaskValue(value string) string {
	rs := []rune(value)
	n := len(rs)
	if n <= 6 {
		return strings.Repeat("*", n)
	}
	head := minInt(3, n/3)
	tail := minInt(2, n/4)
	return string(rs[:head]) + strings.Repeat("*", n-head-tail) + string(rs[n-tail:])
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Hit 单规则命中结果。
type Hit struct {
	Rule              *Rule
	NameHit           bool
	CommentHit        bool
	TypeHit           bool
	SampleRows        int
	ContentHits       int
	ContentRate       float64
	CheckdigitChecked int
	CheckdigitPassed  int
	CheckdigitRate    *float64
	Confidence        float64
	Status            string
	Fragments         []string
	Grade             *Grade
}

// Evidence 证据串，与原型口径一致。
func (h *Hit) Evidence() string {
	bits := []string{"规则" + h.Rule.RuleID}
	bits = append(bits, hitLabel(h.NameHit, "名称命中", "名称未命中"))
	bits = append(bits, hitLabel(h.CommentHit, "注释命中", "注释未命中"))
	bits = append(bits, hitLabel(h.TypeHit, "类型命中", "类型不符"))
	if h.SampleRows > 0 {
		bits = append(bits, fmt.Sprintf("采样%d行/内容命中%d行(%.0f%%)",
			h.SampleRows, h.ContentHits, h.ContentRate*100))
		if h.CheckdigitRate != nil {
			bits = append(bits, fmt.Sprintf("校验位%d/%d(%.0f%%)",
				h.CheckdigitPassed, h.CheckdigitChecked, *h.CheckdigitRate*100))
		}
	} else {
		bits = append(bits, "未采样")
	}
	return strings.Join(bits, "；")
}

func hitLabel(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

func nameHit(r *Rule, columnName string) bool {
	low := strings.ToLower(columnName)
	for _, re := range r.nameRes {
		if re.MatchString(low) {
			return true
		}
	}
	return false
}

func commentHit(r *Rule, comment string) bool {
	if comment == "" {
		return false
	}
	low := strings.ToLower(comment)
	for _, k := range r.commentLow {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

// typeHit 列类型与容量是否可能承载该类数据。
//
// 只做下限（容量）判断：列声明长度必须装得下最短合法值。
// 不做上限判断——业务库普遍把 varchar 开得比实际内容宽（varchar(32) 存 16 位卡号），
// 用上限否决会把真阳性全部筛掉。
func typeHit(r *Rule, col Column) bool {
	if len(r.TypePrefixes) > 0 && !r.typeSet[col.BaseType] {
		return false
	}
	if r.MinLen != nil && col.Length != nil && *col.Length < *r.MinLen {
		return false
	}
	return true
}

// score 返回 (置信度, 状态)。阈值与原型 _score 完全一致。
func score(h *Hit) (float64, string) {
	meta := h.NameHit || h.CommentHit
	if h.SampleRows == 0 {
		switch {
		case h.NameHit && h.TypeHit:
			return 0.50, "待采样验证"
		case h.NameHit:
			return 0.35, "待采样验证"
		case h.CommentHit && h.TypeHit:
			return 0.30, "待采样验证"
		}
		return 0.0, "不采信"
	}

	if h.Rule.contentRe == nil {
		// 无内容正则的规则只能靠元数据，采样与否不改变结论
		switch {
		case h.NameHit && h.TypeHit:
			return 0.50, "待人工复核"
		case h.NameHit || h.CommentHit:
			return 0.35, "待人工复核"
		}
		return 0.0, "不采信"
	}

	rate := h.ContentRate
	cdOK := h.CheckdigitRate == nil || *h.CheckdigitRate >= 0.8
	var conf float64
	var status string
	switch {
	case rate >= 0.8 && cdOK:
		conf, status = 0.90, "自动判定"
	case rate >= 0.3:
		conf, status = 0.70, "自动判定"
	case rate > 0:
		conf, status = 0.45, "待人工复核"
	default:
		conf, status = 0.20, "待人工复核"
	}

	if meta {
		conf = minFloat(0.98, conf+0.08)
	} else if rate >= 0.8 {
		// 内容强命中但名称/注释均未命中：降一档，必须人工确认
		conf, status = minFloat(conf, 0.75), "待人工复核"
	}
	return conf, status
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// IdentifyColumn 对单字段跑全部内置规则，返回按置信度降序的候选。
// values 为已转字符串的非空采样值。
func IdentifyColumn(col Column, values []string) []Hit {
	return IdentifyColumnWith(Rules, col, values)
}

// IdentifyColumnWith 同 IdentifyColumn，但规则集可注入（内置 + 自定义）。
func IdentifyColumnWith(rules []Rule, col Column, values []string) []Hit {
	var hits []Hit
	for i := range rules {
		r := &rules[i]
		nh := nameHit(r, col.Name)
		ch := commentHit(r, col.Comment)
		th := typeHit(r, col)
		if !nh && !ch {
			// 无元数据信号时，只有内容正则才允许继续（内容发现）
			if r.contentRe == nil || len(values) == 0 {
				continue
			}
		}
		h := Hit{Rule: r, NameHit: nh, CommentHit: ch, TypeHit: th, SampleRows: len(values)}
		if r.contentRe != nil && len(values) > 0 {
			var cd func(string) bool
			if r.Checkdigit != "" {
				cd = Checkdigits[r.Checkdigit]
			}
			var frags []string
			for _, v := range values {
				if !r.contentRe.MatchString(v) {
					continue
				}
				h.ContentHits++
				if cd != nil {
					h.CheckdigitChecked++
					if cd(v) {
						h.CheckdigitPassed++
					}
				}
				if !noFragmentRuleIDs[r.RuleID] && len(frags) < maxFragmentsPerColumn {
					frags = append(frags, MaskValue(v))
				}
			}
			h.ContentRate = float64(h.ContentHits) / float64(h.SampleRows)
			if h.CheckdigitChecked > 0 {
				rate := float64(h.CheckdigitPassed) / float64(h.CheckdigitChecked)
				h.CheckdigitRate = &rate
			}
			h.Fragments = frags
		}
		h.Confidence, h.Status = score(&h)
		if h.Confidence > 0 {
			g := GradeRule(r, false, false)
			h.Grade = &g
			hits = append(hits, h)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Confidence != hits[j].Confidence {
			return hits[i].Confidence > hits[j].Confidence
		}
		return hits[i].Rule.RuleID < hits[j].Rule.RuleID
	})
	return hits
}

// --------------------------------------------------------------------------
// 清单
// --------------------------------------------------------------------------

// ManifestRow 分级清单行，25 列口径与原型 report.py 明细一致。
type ManifestRow struct {
	Instance       string
	DBName         string
	Table          string
	TableComment   string
	Column         string
	ColType        string
	Length         *int
	Nullable       bool
	Key            string
	Comment        string
	RuleID         string
	RuleName       string
	GBL1           string
	GBL2           string
	SensitivePI    bool
	GBLevel        string
	GBGeneralLevel *int
	JRT0197Level   string
	FloorBasis     string
	Confidence     float64
	Status         string
	Evidence       string
	Fragments      string
	Alternatives   string
	Basis          string
}

// BuildManifest 汇总全部表的识别结果。samples 键为 (instance, db, table)。
func BuildManifest(tables []Table, samples map[SampleKey]map[string][]string,
	minConfidence float64) []ManifestRow {
	return BuildManifestWithRules(Rules, tables, samples, minConfidence)
}

// BuildManifestWithRules 同 BuildManifest，规则集可注入（内置 + 自定义）。
func BuildManifestWithRules(rules []Rule, tables []Table, samples map[SampleKey]map[string][]string,
	minConfidence float64) []ManifestRow {
	var rows []ManifestRow
	for _, t := range tables {
		tblSamples := samples[SampleKey{t.Instance, t.DBName, t.Name}]
		for _, col := range t.Columns {
			hits := IdentifyColumnWith(rules, col, tblSamples[col.Name])
			var kept []Hit
			for _, h := range hits {
				if h.Confidence >= minConfidence {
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
			alt := make([]string, 0, len(rest))
			for _, h := range rest {
				alt = append(alt, fmt.Sprintf("%s %s %.2f", h.Rule.RuleID, h.Rule.Name, h.Confidence))
			}
			rows = append(rows, ManifestRow{
				Instance: t.Instance, DBName: t.DBName, Table: t.Name,
				TableComment: t.Comment, Column: col.Name, ColType: col.ColType,
				Length: col.Length, Nullable: col.Nullable, Key: col.Key, Comment: col.Comment,
				RuleID: top.Rule.RuleID, RuleName: top.Rule.Name,
				GBL1: top.Rule.GBL1, GBL2: top.Rule.GBL2, SensitivePI: top.Rule.SensitivePI,
				GBLevel: top.Grade.GBLevel, GBGeneralLevel: top.Grade.GBGeneralLevel,
				JRT0197Level: top.Grade.JRT0197Level, FloorBasis: top.Grade.FloorBasis,
				Confidence:   math.RoundToEven(top.Confidence*100) / 100,
				Status:       top.Status,
				Evidence:     top.Evidence(),
				Fragments:    strings.Join(top.Fragments, " | "),
				Alternatives: strings.Join(alt, "；"),
				Basis:        top.Rule.Basis + "；" + top.Grade.Basis,
			})
		}
	}
	return rows
}
