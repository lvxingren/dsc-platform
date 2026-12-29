package engine

import (
	"fmt"
	"regexp"
	"strings"
)

// CustomRuleDef 用户自定义规则定义（可持久化、可编辑）。
// 三类信号与内置规则同口径：字段名正则 / 注释关键词（语义）/ 内容正则。
type CustomRuleDef struct {
	RuleID          string   `json:"rule_id"`
	Name            string   `json:"name"`
	Category        string   `json:"category"` // 附录B 一级类别
	SensitivePI     bool     `json:"sensitive_pi"`
	Level           int      `json:"level"` // 建议级别 1-4（最终与 H.4 下限取最大值）
	NameRegex       string   `json:"name_regex"`
	CommentKeywords []string `json:"comment_keywords"`
	ValueRegex      string   `json:"value_regex"`
}

// Validate 校验定义合法性（不编译，供存储前快速检查）。
func (d *CustomRuleDef) Validate() error {
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("规则名称不能为空")
	}
	valid := false
	for _, c := range AppendixBL1 {
		if c == d.Category {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("类别必须是附录B 16 类之一")
	}
	if d.Level < 1 || d.Level > 4 {
		return fmt.Errorf("建议级别必须在 1-4 之间")
	}
	if d.NameRegex == "" && len(d.CommentKeywords) == 0 && d.ValueRegex == "" {
		return fmt.Errorf("至少配置一种匹配信号：字段名正则 / 注释关键词 / 内容正则")
	}
	return nil
}

// CompileCustomRule 校验并编译为引擎规则。正则语法错误在此拒绝（RE2 语法）。
func CompileCustomRule(d CustomRuleDef) (*Rule, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	r := &Rule{
		RuleID:          d.RuleID,
		Name:            d.Name,
		GBL1:            d.Category,
		GBL2:            "自定义",
		SensitivePI:     d.SensitivePI,
		CommentKeywords: d.CommentKeywords,
		ContentRegex:    d.ValueRegex,
		CustomLevel:     d.Level,
		IsCustom:        true,
		Basis:           "自定义规则（用户定义）",
		Note:            "自定义规则命中结果建议人工复核确认后采信",
	}
	if d.NameRegex != "" {
		re, err := regexp.Compile(`(?i)` + d.NameRegex)
		if err != nil {
			return nil, fmt.Errorf("字段名正则非法: %w", err)
		}
		r.nameRes = []*regexp.Regexp{re}
		r.NamePatterns = []string{d.NameRegex}
	}
	if d.ValueRegex != "" {
		// 与内置规则同口径：全串匹配
		re, err := regexp.Compile(`(?i)\A(?:` + d.ValueRegex + `)\z`)
		if err != nil {
			return nil, fmt.Errorf("内容正则非法: %w", err)
		}
		r.contentRe = re
	}
	for _, k := range d.CommentKeywords {
		r.commentLow = append(r.commentLow, strings.ToLower(k))
	}
	r.typeSet = map[string]bool{}
	return r, nil
}

// CustomTestInput 匹配验证输入：规则定义 + 待测字段元数据与样本值。
type CustomTestInput struct {
	Rule      CustomRuleDef `json:"rule"`
	FieldName string        `json:"field_name"`
	Comment   string        `json:"comment"`
	ColType   string        `json:"col_type"`
	Samples   []string      `json:"samples"`
}

// CustomTestResult 匹配验证输出：逐信号命中情况 + 引擎真实评分。
type CustomTestResult struct {
	Compiled     bool     `json:"compiled"`
	NameHit      bool     `json:"name_hit"`
	CommentHit   bool     `json:"comment_hit"`
	TypeHit      bool     `json:"type_hit"`
	SampleRows   int      `json:"sample_rows"`
	ContentHits  int      `json:"content_hits"`
	ContentRate  float64  `json:"content_rate"`
	Confidence   float64  `json:"confidence"`
	Status       string   `json:"status"`
	GBLevel      string   `json:"gb_level"`
	GeneralLevel *int     `json:"general_level"`
	FloorBasis   string   `json:"floor_basis"`
	Fragments    []string `json:"fragments"`
	Matched      bool     `json:"matched"`
	Reason       string   `json:"reason"`
}

// TestCustomRule 用真实引擎对给定字段/样本做匹配验证（与扫描同一评分逻辑）。
func TestCustomRule(in CustomTestInput) (*CustomTestResult, error) {
	r, err := CompileCustomRule(in.Rule)
	if err != nil {
		return nil, err
	}
	col := Column{Name: in.FieldName, Comment: in.Comment, ColType: in.ColType, BaseType: "varchar"}
	if in.ColType == "" {
		col.ColType = "varchar(255)"
	}
	var values []string
	for _, v := range in.Samples {
		if strings.TrimSpace(v) != "" {
			values = append(values, v)
		}
	}
	hits := IdentifyColumnWith([]Rule{*r}, col, values)
	out := &CustomTestResult{Compiled: true, SampleRows: len(values)}
	if len(hits) == 0 {
		out.Reason = "未命中：字段名/注释无信号且内容无命中，或置信度为 0"
		return out, nil
	}
	h := hits[0]
	out.NameHit, out.CommentHit, out.TypeHit = h.NameHit, h.CommentHit, h.TypeHit
	out.ContentHits, out.ContentRate = h.ContentHits, h.ContentRate
	out.Confidence, out.Status = h.Confidence, h.Status
	out.Fragments = h.Fragments
	// 与扫描默认采信阈值同口径：低于 0.30 视为未命中
	out.Matched = h.Confidence >= 0.30
	if !out.Matched {
		out.Reason = "置信度低于默认采信阈值 0.30，扫描时不会产生发现"
	}
	if h.Grade != nil {
		out.GBLevel = h.Grade.GBLevel
		out.GeneralLevel = h.Grade.GBGeneralLevel
		out.FloorBasis = h.Grade.FloorBasis
	}
	return out, nil
}
