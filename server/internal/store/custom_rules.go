package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"dsc-platform/server/internal/engine"
)

// CustomRule 用户自定义规则（持久化定义 + 启停）。
type CustomRule struct {
	ID          int64    `json:"id"`
	RuleID      string   `json:"rule_id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	SensitivePI bool     `json:"sensitive_pi"`
	Level       int      `json:"level"`
	NameRegex   string   `json:"name_regex"`
	CommentKws  []string `json:"comment_keywords"`
	ValueRegex  string   `json:"value_regex"`
	Enabled     bool     `json:"enabled"`
	CreatedBy   string   `json:"created_by"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// Def 转引擎定义。
func (c *CustomRule) Def() engine.CustomRuleDef {
	return engine.CustomRuleDef{
		RuleID: c.RuleID, Name: c.Name, Category: c.Category,
		SensitivePI: c.SensitivePI, Level: c.Level,
		NameRegex: c.NameRegex, CommentKeywords: c.CommentKws, ValueRegex: c.ValueRegex,
	}
}

func newCustomRuleID() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return "CR-" + hex.EncodeToString(b)
}

const customRuleCols = `id, rule_id, name, category, sensitive_pi, level, name_regex,
	comment_keywords, value_regex, enabled, created_by,
	created_at::text, updated_at::text`

func scanCustomRule(row interface{ Scan(...any) error }) (CustomRule, error) {
	var c CustomRule
	err := row.Scan(&c.ID, &c.RuleID, &c.Name, &c.Category, &c.SensitivePI, &c.Level,
		&c.NameRegex, &c.CommentKws, &c.ValueRegex, &c.Enabled, &c.CreatedBy,
		&c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Store) ListCustomRules(ctx context.Context) ([]CustomRule, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+customRuleCols+` FROM custom_rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CustomRule
	for rows.Next() {
		c, err := scanCustomRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetCustomRule(ctx context.Context, id int64) (CustomRule, error) {
	return scanCustomRule(s.Pool.QueryRow(ctx, `SELECT `+customRuleCols+` FROM custom_rules WHERE id=$1`, id))
}

// CreateCustomRule 校验定义后入库，RuleID 自动生成（CR-xxxxxx）。
func (s *Store) CreateCustomRule(ctx context.Context, def engine.CustomRuleDef, createdBy string) (CustomRule, error) {
	def.RuleID = newCustomRuleID()
	if _, err := engine.CompileCustomRule(def); err != nil {
		return CustomRule{}, err
	}
	if def.CommentKeywords == nil {
		def.CommentKeywords = []string{}
	}
	return scanCustomRule(s.Pool.QueryRow(ctx, `
INSERT INTO custom_rules (rule_id, name, category, sensitive_pi, level, name_regex, comment_keywords, value_regex, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+customRuleCols,
		def.RuleID, def.Name, def.Category, def.SensitivePI, def.Level,
		def.NameRegex, def.CommentKeywords, def.ValueRegex, createdBy))
}

// UpdateCustomRule 全量更新定义与启停。
func (s *Store) UpdateCustomRule(ctx context.Context, id int64, def engine.CustomRuleDef, enabled bool) (CustomRule, error) {
	cur, err := s.GetCustomRule(ctx, id)
	if err != nil {
		return CustomRule{}, fmt.Errorf("规则不存在")
	}
	def.RuleID = cur.RuleID // RuleID 不可变，历史结果引用保持稳定
	if _, err := engine.CompileCustomRule(def); err != nil {
		return CustomRule{}, err
	}
	if def.CommentKeywords == nil {
		def.CommentKeywords = []string{}
	}
	return scanCustomRule(s.Pool.QueryRow(ctx, `
UPDATE custom_rules SET name=$2, category=$3, sensitive_pi=$4, level=$5,
  name_regex=$6, comment_keywords=$7, value_regex=$8, enabled=$9, updated_at=now()
WHERE id=$1 RETURNING `+customRuleCols,
		id, def.Name, def.Category, def.SensitivePI, def.Level,
		def.NameRegex, def.CommentKeywords, def.ValueRegex, enabled))
}

// SetCustomRuleEnabled 仅启停。
func (s *Store) SetCustomRuleEnabled(ctx context.Context, id int64, enabled bool) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE custom_rules SET enabled=$2, updated_at=now() WHERE id=$1`, id, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("规则不存在")
	}
	return nil
}

func (s *Store) DeleteCustomRule(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM custom_rules WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("规则不存在")
	}
	return nil
}

// EnabledCustomRules 供 worker 加载：仅启用且可编译的规则。
func (s *Store) EnabledCustomRules(ctx context.Context) ([]engine.Rule, error) {
	list, err := s.ListCustomRules(ctx)
	if err != nil {
		return nil, err
	}
	var out []engine.Rule
	for _, c := range list {
		if !c.Enabled {
			continue
		}
		r, err := engine.CompileCustomRule(c.Def())
		if err != nil {
			continue // 定义非法（如正则被外部改坏）：跳过，不影响扫描
		}
		out = append(out, *r)
	}
	return out, nil
}
