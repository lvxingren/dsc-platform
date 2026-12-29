package engine

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// 与原型 selftest.py 同口径的离线闭环验证。
// 合成样本格式合法但非真实数据。

func synthLuhn(prefix15 string) string {
	total := 0
	for i := len(prefix15) - 1; i >= 0; i-- {
		n := int(prefix15[i] - '0')
		if (len(prefix15)-1-i)%2 == 0 {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		total += n
	}
	return prefix15 + strconv.Itoa((10-total%10)%10)
}

func synthID18(prefix17 string) string {
	total := 0
	for i := 0; i < 17; i++ {
		total += int(prefix17[i]-'0') * id18Weights[i]
	}
	return prefix17 + string(id18Check[total%11])
}

func synthThai(prefix12 string) string {
	total := 0
	for i := 0; i < 12; i++ {
		total += int(prefix12[i]-'0') * (13 - i)
	}
	return prefix12 + strconv.Itoa((11-(total%11))%10)
}

const testDDL = "CREATE TABLE `t_loan_apply` (\n" +
	"  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',\n" +
	"  `cust_name` varchar(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL DEFAULT '' COMMENT '客户姓名',\n" +
	"  `id_card_no` varchar(32) NOT NULL COMMENT '身份证号',\n" +
	"  `mobile` varchar(20) DEFAULT NULL COMMENT '手机号',\n" +
	"  `bank_card_no` varchar(32) DEFAULT NULL,\n" +
	"  `loan_amount` decimal(18,2) NOT NULL DEFAULT '0.00' COMMENT '借款金额,单位元',\n" +
	"  `client_ip` varchar(45) DEFAULT NULL COMMENT '注册IP',\n" +
	"  `pwd_hash` varchar(255) NOT NULL COMMENT '密码',\n" +
	"  `remark` text COMMENT '备注,含逗号,与''引号',\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  UNIQUE KEY `uk_idcard` (`id_card_no`),\n" +
	"  KEY `idx_mobile` (`mobile`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='借款申请表'"

func TestParseCreateTable(t *testing.T) {
	cols, tcmt := ParseCreateTable(testDDL)
	if len(cols) != 9 {
		t.Fatalf("字段数=9，实得 %d", len(cols))
	}
	wantNames := []string{"id", "cust_name", "id_card_no", "mobile", "bank_card_no",
		"loan_amount", "client_ip", "pwd_hash", "remark"}
	for i, n := range wantNames {
		if cols[i].Name != n {
			t.Errorf("字段顺序/名称不符：第%d个=%s 期望 %s", i, cols[i].Name, n)
		}
	}
	if tcmt != "借款申请表" {
		t.Errorf("表注释=%q", tcmt)
	}
	by := map[string]Column{}
	for _, c := range cols {
		by[c.Name] = c
	}
	if by["cust_name"].BaseType != "varchar" || by["cust_name"].Length == nil || *by["cust_name"].Length != 64 {
		t.Errorf("varchar(64) 解析错误: %+v", by["cust_name"])
	}
	if by["cust_name"].Nullable {
		t.Error("NOT NULL 解析错误")
	}
	if !by["mobile"].Nullable {
		t.Error("DEFAULT NULL 解析错误")
	}
	if by["id"].Key != "PRI" || by["id_card_no"].Key != "UNI" || by["mobile"].Key != "MUL" {
		t.Errorf("索引归位错误: id=%s id_card_no=%s mobile=%s",
			by["id"].Key, by["id_card_no"].Key, by["mobile"].Key)
	}
	if by["loan_amount"].ColType != "decimal(18,2)" || *by["loan_amount"].Length != 18 {
		t.Errorf("decimal(18,2) 解析错误: %s", by["loan_amount"].ColType)
	}
	if by["remark"].Comment != "备注,含逗号,与'引号" {
		t.Errorf("含逗号与转义引号的注释错误: %q", by["remark"].Comment)
	}
	if by["id"].Extra != "auto_increment" {
		t.Error("AUTO_INCREMENT 识别错误")
	}
	if by["cust_name"].Default == nil || *by["cust_name"].Default != "" {
		t.Error("空串默认值解析错误")
	}
}

func TestCheckdigits(t *testing.T) {
	card := synthLuhn("622202123456789")
	if len(card) != 16 || !LuhnOK(card) {
		t.Fatalf("Luhn 合成卡号不自洽: %s", card)
	}
	bad := card[:15] + strconv.Itoa((int(card[15]-'0')+1)%10)
	if LuhnOK(bad) {
		t.Error("Luhn 改一位应失效")
	}
	id18 := synthID18("11010119900307123")
	if len(id18) != 18 || !ISO7064Mod112OK(id18) {
		t.Fatalf("身份证校验位不自洽: %s", id18)
	}
	last := byte('0')
	if id18[17] == '0' {
		last = '1'
	}
	if ISO7064Mod112OK(id18[:17] + string(last)) {
		t.Error("身份证改一位应失效")
	}
	th := synthThai("110070000123")
	if len(th) != 13 || !THNationalIDOK(th) {
		t.Fatalf("泰国身份证校验位不自洽: %s", th)
	}
	badTH := th[:12] + strconv.Itoa((int(th[12]-'0')+1)%10)
	if THNationalIDOK(badTH) {
		t.Error("泰国身份证改一位应失效")
	}
}

func mkCol(name, colType string, length int, comment string) Column {
	base := strings.SplitN(colType, "(", 2)[0]
	return Column{Name: name, ColType: colType, BaseType: base, Length: &length,
		Nullable: true, Comment: comment}
}

func repeat(v string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func findHit(hits []Hit, ruleID string) *Hit {
	for i := range hits {
		if hits[i].Rule.RuleID == ruleID {
			return &hits[i]
		}
	}
	return nil
}

func TestIdentify(t *testing.T) {
	id18 := synthID18("11010119900307123")
	card := synthLuhn("622202123456789")

	// 名称+类型+内容+校验位 四信号全中
	h := IdentifyColumn(mkCol("id_card_no", "varchar(32)", 32, "身份证号"), repeat(id18, 20))
	if len(h) == 0 || h[0].Rule.RuleID != "R002" {
		t.Fatal("身份证号应命中 R002 居首")
	}
	if h[0].Confidence < 0.90 || h[0].Status != "自动判定" {
		t.Errorf("四信号全中应高置信自动判定: %.2f %s", h[0].Confidence, h[0].Status)
	}
	if h[0].CheckdigitRate == nil || *h[0].CheckdigitRate != 1.0 {
		t.Error("校验位通过率应为 100%")
	}

	// 内容强命中但名称/注释均未命中 → 降档待复核
	h = IdentifyColumn(mkCol("ext_field_07", "varchar(32)", 32, ""), repeat(id18, 20))
	if top := findHit(h, "R002"); top == nil || top.Confidence > 0.75 || top.Status != "待人工复核" {
		t.Errorf("内容发现应降档待人工复核: %+v", top)
	}

	// 名称命中但内容完全不符 → 低置信待复核
	h = IdentifyColumn(mkCol("mobile", "varchar(20)", 20, "手机号"), repeat("abc", 20))
	if top := findHit(h, "R001"); top == nil || top.Confidence > 0.45 || top.Status != "待人工复核" {
		t.Errorf("名称命中内容不符应低置信: %+v", top)
	}

	// 未采样：名称+类型 → 0.50 待采样验证
	h = IdentifyColumn(mkCol("bank_card_no", "varchar(32)", 32, ""), nil)
	if top := findHit(h, "R005"); top == nil || top.Confidence != 0.50 || top.Status != "待采样验证" {
		t.Errorf("未采样应 0.50 待采样验证: %+v", top)
	}

	// 无内容正则的规则：采样与否都只到 0.50，且必须待人工复核
	h = IdentifyColumn(mkCol("home_address", "varchar(255)", 255, "住址"), repeat("Jakarta", 20))
	if top := findHit(h, "R009"); top == nil || top.Confidence != 0.50 || top.Status != "待人工复核" {
		t.Errorf("无内容正则规则应 0.50 待人工复核: %+v", top)
	}

	// 长度约束否决：varchar(8) 装不下 18 位身份证
	h = IdentifyColumn(mkCol("id_card_no", "varchar(8)", 8, "身份证号"), repeat(id18, 20))
	if top := findHit(h, "R002"); top == nil || top.TypeHit {
		t.Error("长度约束不满足应 type_hit=false")
	}

	// 银行卡 Luhn
	h = IdentifyColumn(mkCol("bank_card_no", "varchar(32)", 32, ""), repeat(card, 20))
	if len(h) == 0 || h[0].Rule.RuleID != "R005" || h[0].CheckdigitRate == nil || *h[0].CheckdigitRate != 1.0 {
		t.Error("银行卡应命中 R005 且 Luhn 全通过")
	}

	// 口令类不落片段
	h = IdentifyColumn(mkCol("pwd_hash", "varchar(255)", 255, "密码"), repeat("x", 20))
	if top := findHit(h, "R010"); top == nil || len(top.Fragments) != 0 {
		t.Error("口令类规则不落任何片段")
	}
}

func TestMasking(t *testing.T) {
	if got := MaskValue("13800000000"); got != "138******00" {
		t.Errorf("11 位手机号脱敏错误: %s", got)
	}
	m := MaskValue(synthID18("11010119900307123"))
	if !strings.HasPrefix(m, "110") || strings.Count(m, "*") < 13 {
		t.Errorf("18 位身份证脱敏错误: %s", m)
	}
	if MaskValue("abc") != "***" {
		t.Error("短值应全掩码")
	}
	if MaskValue("a@b.co") != "******" {
		t.Error("短邮箱应全掩码")
	}
}

func TestGrading(t *testing.T) {
	g := GradeRule(RuleByID["R002"], false, false)
	if *g.GBGeneralLevel != 4 || !strings.Contains(g.FloorBasis, "敏感个人信息不低于4级") {
		t.Errorf("身份证=敏感个人信息→不低于4级: %+v", g)
	}
	g = GradeRule(RuleByID["R006"], false, false)
	if *g.GBGeneralLevel != 2 || !strings.Contains(g.FloorBasis, "一般个人信息不低于2级") {
		t.Errorf("邮箱=一般个人信息→不低于2级: %+v", g)
	}
	g = GradeRule(RuleByID["R006"], true, false)
	if *g.GBGeneralLevel != 2 || !strings.Contains(g.FloorBasis, "组织内部员工个人信息不低于2级") {
		t.Error("员工个人信息条款应被记录")
	}
	g = GradeRule(RuleByID["R022"], false, false)
	if *g.GBGeneralLevel != 2 || !strings.Contains(g.FloorBasis, "个人标签信息不低于2级") {
		t.Error("个人标签信息条款应被记录")
	}
	g = GradeRule(RuleByID["R002"], true, false)
	if *g.GBGeneralLevel != 4 || !strings.Contains(g.FloorBasis, "组织内部员工个人信息不低于2级") ||
		!strings.Contains(g.FloorBasis, "敏感个人信息不低于4级") {
		t.Error("多条款并存时应取最高级且全部记录")
	}
	g = GradeRule(RuleByID["R005"], false, false)
	if g.JRT0197Level != "4级" || !g.NeedsComplianceSignoff {
		t.Error("JR/T0197 应为建议值且强制标记待合规签字")
	}
	l1set := map[string]bool{}
	for _, c := range AppendixBL1 {
		l1set[c] = true
	}
	for i := range Rules {
		if !l1set[Rules[i].GBL1] {
			t.Errorf("规则 %s 的附录B一级类别不在 16 类内: %s", Rules[i].RuleID, Rules[i].GBL1)
		}
	}
	if len(AppendixBL1) != 16 {
		t.Error("附录B一级类别应为 16 类")
	}
}

func TestSampleSQL(t *testing.T) {
	sql := BuildSampleSQLMySQL("t_loan_apply", []string{"cust_name", "id_card_no"}, 200)
	want := "SELECT `cust_name`,`id_card_no` FROM `t_loan_apply` LIMIT 200"
	if sql != want {
		t.Errorf("采样 SQL 不符: %s", sql)
	}
	if strings.Contains(sql, "*") {
		t.Error("不应含 *（规避 Archery disable_star 拦截）")
	}
	sql = BuildSampleSQLMySQL("we`ird", []string{"c"}, 200)
	if !strings.Contains(sql, "``") {
		t.Error("标识符反引号应转义")
	}
}

func TestEndToEndManifest(t *testing.T) {
	cols, tcmt := ParseCreateTable(testDDL)
	tbl := Table{Instance: "inst_a", DBName: "db_loan", Name: "t_loan_apply",
		Comment: tcmt, Columns: cols}
	id18 := synthID18("11010119900307123")
	card := synthLuhn("622202123456789")
	samples := map[SampleKey]map[string][]string{
		{Instance: "inst_a", DB: "db_loan", Table: "t_loan_apply"}: {
			"cust_name":    repeat("张三", 21),
			"id_card_no":   repeat(id18, 20),
			"mobile":       repeat("13800000000", 20),
			"bank_card_no": repeat(card, 20),
			"client_ip":    repeat("10.0.0.1", 20),
			"pwd_hash":     repeat("deadbeef", 20),
			"loan_amount":  repeat("1000.00", 20),
			"remark":       repeat("无", 20),
		},
	}
	rows := BuildManifest([]Table{tbl}, samples, 0.30)
	if len(rows) == 0 {
		t.Fatal("清单为空")
	}
	hit := map[string]ManifestRow{}
	for _, r := range rows {
		hit[r.Column] = r
	}
	for _, col := range []string{"id_card_no", "mobile", "bank_card_no", "client_ip",
		"pwd_hash", "cust_name", "loan_amount"} {
		if _, ok := hit[col]; !ok {
			t.Errorf("%s 应进入清单", col)
		}
	}
	if *hit["id_card_no"].GBGeneralLevel != 4 {
		t.Error("身份证定级应=4级")
	}
	if *hit["mobile"].GBGeneralLevel != 2 {
		t.Error("手机号定级应=2级")
	}
	if *hit["bank_card_no"].GBGeneralLevel != 4 {
		t.Error("银行卡定级应=4级")
	}
	if strings.Count(hit["id_card_no"].Fragments, "*") < 13 {
		t.Error("清单中身份证片段应已脱敏")
	}
	var blob strings.Builder
	for _, r := range rows {
		blob.WriteString(fmt.Sprintf("%+v", r))
	}
	for _, raw := range []string{id18, card, "13800000000"} {
		if strings.Contains(blob.String(), raw) {
			t.Errorf("清单中不应含明文 %s", raw)
		}
	}
}
