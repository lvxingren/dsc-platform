package engine

import "testing"

func TestCustomRuleValidate(t *testing.T) {
	base := CustomRuleDef{Name: "测试", Category: "个人身份信息", Level: 3, NameRegex: `^test_`}
	if _, err := CompileCustomRule(base); err != nil {
		t.Fatalf("合法定义被拒: %v", err)
	}
	bad := base
	bad.NameRegex = `([`
	if _, err := CompileCustomRule(bad); err == nil {
		t.Fatal("非法正则应被拒绝")
	}
	bad = base
	bad.NameRegex, bad.ValueRegex, bad.CommentKeywords = "", "", nil
	if _, err := CompileCustomRule(bad); err == nil {
		t.Fatal("无任何信号应被拒绝")
	}
	bad = base
	bad.Category = "不存在的类别"
	if _, err := CompileCustomRule(bad); err == nil {
		t.Fatal("非法类别应被拒绝")
	}
	bad = base
	bad.Level = 5
	if _, err := CompileCustomRule(bad); err == nil {
		t.Fatal("级别越界应被拒绝")
	}
}

func TestCustomRuleLevelFloor(t *testing.T) {
	// 敏感个人信息：H.4 下限 4，自定义建议 3 不可调低
	r, err := CompileCustomRule(CustomRuleDef{
		Name: "x", Category: "个人身份信息", Level: 3, SensitivePI: true, NameRegex: `x`,
	})
	if err != nil {
		t.Fatal(err)
	}
	g := GradeRule(r, false, false)
	if g.GBGeneralLevel == nil || *g.GBGeneralLevel != 4 {
		t.Fatalf("敏感个人信息应不低于4级, got %v", g.GBGeneralLevel)
	}
	// 非敏感：自定义建议 4 高于 H.4 下限 2，取 4
	r2, _ := CompileCustomRule(CustomRuleDef{
		Name: "y", Category: "其他个人信息", Level: 4, NameRegex: `y`,
	})
	g2 := GradeRule(r2, false, false)
	if g2.GBGeneralLevel == nil || *g2.GBGeneralLevel != 4 {
		t.Fatalf("自定义建议4级应生效, got %v", g2.GBGeneralLevel)
	}
	// 内置规则行为不变（CustomLevel=0）
	builtin := &Rules[0]
	gb := GradeRule(builtin, false, false)
	if gb.GBGeneralLevel == nil {
		t.Fatal("内置规则分级不应为空")
	}
}

func TestCustomRuleMatch(t *testing.T) {
	def := CustomRuleDef{
		Name: "内部工号", Category: "个人教育工作信息", Level: 2,
		NameRegex: `^(emp_no|staff_id)$`, CommentKeywords: []string{"工号"},
		ValueRegex: `EMP\d{6}`,
	}
	res, err := TestCustomRule(CustomTestInput{
		Rule: def, FieldName: "emp_no", Comment: "员工工号",
		Samples: []string{"EMP000001", "EMP000002", "EMP000003", "EMP000004"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched || !res.NameHit || !res.CommentHit {
		t.Fatalf("应命中名称+注释信号: %+v", res)
	}
	if res.ContentHits != 4 || res.ContentRate != 1.0 {
		t.Fatalf("内容应 4/4 命中: %+v", res)
	}
	if res.Confidence < 0.9 {
		t.Fatalf("三信号强命中置信度应>=0.9, got %v", res.Confidence)
	}
	if res.GeneralLevel == nil || *res.GeneralLevel != 2 {
		t.Fatalf("级别应为2, got %v", res.GeneralLevel)
	}
	// 不匹配样本
	res2, _ := TestCustomRule(CustomTestInput{
		Rule: def, FieldName: "remark", Comment: "备注",
		Samples: []string{"hello", "world"},
	})
	if res2.Matched {
		t.Fatal("无关字段不应命中")
	}
	// 仅内容正则（无元数据信号）也可发现，但需人工复核
	res3, _ := TestCustomRule(CustomTestInput{
		Rule:      CustomRuleDef{Name: "z", Category: "其他个人信息", Level: 2, ValueRegex: `EMP\d{6}`},
		FieldName: "misc", Samples: []string{"EMP000001", "EMP000002", "EMP000003", "EMP000004"},
	})
	if !res3.Matched || res3.Status != "待人工复核" {
		t.Fatalf("纯内容命中应待人工复核: %+v", res3)
	}
}
