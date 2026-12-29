// Package engine 敏感数据识别与分级引擎。
//
// 从 archery_dsc/rules.py + engine.py 等价移植。
// 依据（全部为已核对原文）：
//
//	GB/T 43697-2024《数据安全技术 数据分类分级规则》
//	  6.1   三级框架：核心数据 / 重要数据 / 一般数据
//	  附录B 表B.1 个人信息分类参考示例（16 个一级类别，引自 GB/T 35273-2020）
//	  附录H H.1 一般数据分 4 级参考；H.4 特定类型一般数据最低参考级别
//	JR/T 0197-2020《金融数据安全 数据安全分级指南》——只给映射建议，未采信为定论
//
// 口径纪律：
//  1. 表B.1 标注"具体参见敏感个人信息国家标准"的两处（特定身份信息、金融账户信息）
//     按敏感个人信息处理（SensitivePI=true）。
//  2. 附录H 的 4 级是"一般数据"内部细分，核心/重要数据不走 1-4 级。
//  3. H.4 是"最低参考级别"，即下限，不是判定结果。
package engine

import (
	"fmt"
	"regexp"
	"strings"
)

// --------------------------------------------------------------------------
// 规则定义
// --------------------------------------------------------------------------

type Rule struct {
	RuleID          string
	Name            string
	GBL1            string // 附录B 一级类别
	GBL2            string // 附录B 二级类别
	SensitivePI     bool   // 是否按敏感个人信息处理（决定 H.4 下限）
	NamePatterns    []string
	CommentKeywords []string
	TypePrefixes    []string
	MinLen          *int // 列声明长度下限（必须装得下最短合法值）
	ContentRegex    string
	Checkdigit      string
	Basis           string
	Note            string
	CustomLevel     int  // 自定义规则建议级别（1-4）；0=内置规则，仅按 H.4 下限
	IsCustom        bool // 用户自定义规则

	nameRes    []*regexp.Regexp
	contentRe  *regexp.Regexp
	typeSet    map[string]bool
	commentLow []string
}

func intPtr(n int) *int { return &n }

var textTypes = []string{"char", "varchar", "text", "tinytext", "mediumtext", "longtext", "string"}
var intTypes = []string{"bigint", "int", "integer", "decimal", "numeric", "bigserial"}

func concat(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	out = append(out, a...)
	return append(out, b...)
}

// Rules 22 条规则 R001-R022，与原型 rules.py 逐条对应。
var Rules = []Rule{
	{
		RuleID: "R001", Name: "手机号码", GBL1: "个人基本资料", GBL2: "个人基本资料", SensitivePI: false,
		NamePatterns: []string{`^(mobile|phone|tel|telephone|cellphone|msisdn|handphone|hp|no_hp|sdt)$`,
			`(mobile|phone|tel|cellphone|msisdn|handphone|no_hp)`,
			`(手机|手机号|电话|联系电话|联系方式)`},
		CommentKeywords: []string{"手机", "电话", "联系方式", "mobile", "phone"},
		TypePrefixes:    textTypes, MinLen: intPtr(8),
		ContentRegex: `^(\+?84|0)(3|5|7|8|9)\d{8}$|^(\+?62|0)8\d{7,11}$|^(\+?66|0)[689]\d{7,8}$|^(\+?86|0)?1[3-9]\d{9}$`,
		Basis:        "GB/T 43697-2024 表B.1「个人基本资料」典型示例含「个人电话号码」",
		Note:         "正则覆盖越南(84)/印尼(62)/泰国(66)/中国大陆(86)常见号段；其他号段需按实际业务补录",
	},
	{
		RuleID: "R002", Name: "身份证号（中国大陆）", GBL1: "个人身份信息", GBL2: "个人身份信息", SensitivePI: true,
		NamePatterns: []string{`(id_?card|idcard|id_?no|idno|identity_?no|citizen_?id|cert_?no|nik|ktp|cccd)`,
			`(身份证|证件号|身份证号)`},
		CommentKeywords: []string{"身份证", "证件号", "id card", "identity"},
		TypePrefixes:    textTypes, MinLen: intPtr(15),
		ContentRegex: `^\d{17}[\dXx]$|^\d{15}$`, Checkdigit: "iso7064_mod11_2",
		Basis: "GB/T 43697-2024 表B.1「个人身份信息」；表B.1 注明特定身份信息属敏感个人信息",
		Note:  "18 位走 ISO 7064 MOD 11-2 校验位；15 位老证号无校验位，只做格式判定",
	},
	{
		RuleID: "R003", Name: "身份证号（印尼 NIK）", GBL1: "个人身份信息", GBL2: "个人身份信息", SensitivePI: true,
		NamePatterns: []string{`(nik|ktp|no_?ktp)`}, CommentKeywords: []string{"nik", "ktp"},
		TypePrefixes: textTypes, MinLen: intPtr(16), ContentRegex: `^\d{16}$`,
		Basis: "GB/T 43697-2024 表B.1「个人身份信息」",
		Note:  "印尼 NIK 16 位，无校验位；仅格式判定，误报率高于 R002",
	},
	{
		RuleID: "R004", Name: "身份证号（泰国）", GBL1: "个人身份信息", GBL2: "个人身份信息", SensitivePI: true,
		NamePatterns: []string{`(thai_?id|th_?id|national_?id)`}, CommentKeywords: []string{"thai id", "national id"},
		TypePrefixes: textTypes, MinLen: intPtr(13), ContentRegex: `^\d{13}$`, Checkdigit: "th_national_id",
		Basis: "GB/T 43697-2024 表B.1「个人身份信息」",
	},
	{
		RuleID: "R005", Name: "银行卡号", GBL1: "个人财产信息", GBL2: "金融账户信息", SensitivePI: true,
		NamePatterns:    []string{`(bank_?card|card_?no|card_?num|bank_?no|bank_?account|acct_?no|account_?no|pan)`},
		CommentKeywords: []string{"银行卡", "卡号", "账号", "bank card", "account"},
		TypePrefixes:    concat(textTypes, intTypes), MinLen: intPtr(13),
		ContentRegex: `^\d{13,19}$`, Checkdigit: "luhn",
		Basis: "GB/T 43697-2024 表B.1「个人财产信息／金融账户信息」；表B.1 注明金融账户信息属敏感个人信息",
	},
	{
		RuleID: "R006", Name: "电子邮箱", GBL1: "个人基本资料", GBL2: "个人基本资料", SensitivePI: false,
		NamePatterns: []string{`(e?_?mail)`}, CommentKeywords: []string{"邮箱", "邮件", "email", "mail"},
		TypePrefixes: textTypes,
		ContentRegex: `^[^@\s]{1,64}@[^@\s.]{1,63}(\.[^@\s.]{1,63})+$`,
		Basis:        "GB/T 43697-2024 表B.1「个人基本资料」典型示例含「电子邮箱地址」",
	},
	{
		RuleID: "R007", Name: "姓名", GBL1: "个人基本资料", GBL2: "个人基本资料", SensitivePI: false,
		NamePatterns: []string{`^(name|full_?name|real_?name|user_?name|customer_?name|fname|lname|first_?name|last_?name|sur_?name)$`,
			`(姓名|真实姓名|客户姓名)`},
		CommentKeywords: []string{"姓名", "name", "客户名"},
		TypePrefixes:    textTypes, MinLen: intPtr(2),
		ContentRegex: `^[\x{4e00}-\x{9fff}]{2,4}$|^[\x{0e00}-\x{0e7f}]{2,40}$|^[A-Za-z][A-Za-z\s.'-]{1,63}$`,
		Basis:        "GB/T 43697-2024 表B.1「个人基本资料」典型示例含「个人姓名」",
		Note:         "姓名正则区分度低，必须与列名/注释信号联合判定，单靠内容不单独定性",
	},
	{
		RuleID: "R008", Name: "出生日期", GBL1: "个人基本资料", GBL2: "个人基本资料", SensitivePI: false,
		NamePatterns:    []string{`(birth|dob|date_?of_?birth|birthday|born)`},
		CommentKeywords: []string{"出生", "生日", "birth", "dob"},
		TypePrefixes:    concat([]string{"date", "datetime", "timestamp"}, textTypes),
		ContentRegex:    `^(19|20)\d{2}[-/]?(0[1-9]|1[0-2])[-/]?(0[1-9]|[12]\d|3[01])$`,
		Basis:           "GB/T 43697-2024 表B.1「个人基本资料」典型示例含「生日、年龄」",
	},
	{
		RuleID: "R009", Name: "住址", GBL1: "个人基本资料", GBL2: "个人基本资料", SensitivePI: false,
		NamePatterns:    []string{`(address|addr|home_?address|residence|street)`},
		CommentKeywords: []string{"地址", "住址", "居住", "address"},
		TypePrefixes:    textTypes, MinLen: intPtr(4),
		Basis: "GB/T 43697-2024 表B.1「个人基本资料」典型示例含「住址」",
		Note:  "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R010", Name: "口令/密钥", GBL1: "身份鉴别信息", GBL2: "身份鉴别信息", SensitivePI: true,
		NamePatterns:    []string{`(passwd|password|pwd|secret|api_?key|token|private_?key|salt|hash)`},
		CommentKeywords: []string{"密码", "口令", "密钥", "password", "secret", "token"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「身份鉴别信息」典型示例含「口令、数字证书、密钥标识」",
		Note:            "不设内容正则（内容形态不可枚举）；命中即按敏感处理，禁止采样落盘",
	},
	{
		RuleID: "R011", Name: "交易金额", GBL1: "个人财产信息", GBL2: "个人交易信息", SensitivePI: false,
		NamePatterns:    []string{`(amount|amt|money|pay_?amount|loan_?amount|principal|balance|price|fee)`},
		CommentKeywords: []string{"金额", "余额", "本金", "amount", "balance"},
		TypePrefixes:    intTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人财产信息／个人交易信息」典型示例含「交易金额、支付记录」",
		Note:            "金额本身敏感度取决于业务口径；本规则给出识别，定级需业务方确认",
	},
	{
		RuleID: "R012", Name: "设备识别码", GBL1: "个人设备信息", GBL2: "不可变更的唯一设备识别码", SensitivePI: true,
		NamePatterns:    []string{`(imei|imsi|meid|mac|idfa|idfv|android_?id|device_?id|udid|serial_?no)`},
		CommentKeywords: []string{"imei", "imsi", "mac", "idfa", "设备", "device"},
		TypePrefixes:    textTypes, MinLen: intPtr(6),
		ContentRegex: `^\d{14,17}$|^([0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}$|^[0-9a-fA-F-]{8,64}$`,
		Basis:        "GB/T 43697-2024 表B.1「个人设备信息」",
	},
	{
		RuleID: "R013", Name: "IP 地址", GBL1: "网络身份标识信息", GBL2: "网络身份标识信息", SensitivePI: false,
		NamePatterns:    []string{`(^ip$|ip_?addr|client_?ip|remote_?ip|login_?ip|reg_?ip)`},
		CommentKeywords: []string{"ip", "ip地址", "登录ip", "注册ip"},
		TypePrefixes:    textTypes, MinLen: intPtr(7),
		ContentRegex: `^((25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(25[0-5]|2[0-4]\d|[01]?\d\d?)$|^[0-9a-fA-F:]{2,45}$`,
		Basis:        "GB/T 43697-2024 表B.1「网络身份标识信息」典型示例明确含「互联网协议地址（IP地址）」",
	},
	{
		RuleID: "R014", Name: "位置信息", GBL1: "个人位置信息", GBL2: "行踪轨迹信息", SensitivePI: true,
		NamePatterns:    []string{`(lat|lng|lon|latitude|longitude|gps|geo|coordinate|location)`},
		CommentKeywords: []string{"经度", "纬度", "定位", "位置", "gps", "latitude", "longitude"},
		TypePrefixes:    concat(intTypes, textTypes),
		ContentRegex:    `^-?\d{1,3}\.\d{3,15}$`,
		Basis:           "GB/T 43697-2024 表B.1「个人位置信息／行踪轨迹信息」",
	},
	{
		RuleID: "R015", Name: "学历/职业", GBL1: "个人教育工作信息", GBL2: "个人教育信息", SensitivePI: false,
		NamePatterns:    []string{`(education|degree|school|university|major|occupation|job|profession|employer|company)`},
		CommentKeywords: []string{"学历", "学位", "学校", "职业", "工作单位", "education", "occupation"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人教育工作信息」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R016", Name: "健康生理信息", GBL1: "个人健康生理信息", GBL2: "健康状况信息", SensitivePI: true,
		NamePatterns:    []string{`(health|medical|disease|diagnosis|weight|height|blood|allergy)`},
		CommentKeywords: []string{"健康", "疾病", "病历", "诊断", "身高", "体重", "health", "medical"},
		TypePrefixes:    concat(textTypes, intTypes),
		Basis:           "GB/T 43697-2024 表B.1「个人健康生理信息」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R017", Name: "生物识别信息", GBL1: "个人生物识别信息", GBL2: "生物识别信息", SensitivePI: true,
		NamePatterns:    []string{`(fingerprint|face_?img|face_?feature|iris|voiceprint|biometric|palm)`},
		CommentKeywords: []string{"指纹", "人脸", "虹膜", "声纹", "生物识别", "biometric"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人生物识别信息」",
		Note:            "通常为二进制/特征串，禁止采样落盘；命中即按敏感处理",
	},
	{
		RuleID: "R018", Name: "联系人信息", GBL1: "联系人信息", GBL2: "联系人信息", SensitivePI: false,
		NamePatterns:    []string{`(contact|emergency|relative|guarantor|co_?borrower|reference)`},
		CommentKeywords: []string{"联系人", "紧急联系人", "担保人", "共借人", "contact"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「联系人信息」典型示例含「通讯录、好友列表、群列表」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R019", Name: "借贷记录", GBL1: "个人财产信息", GBL2: "个人借贷信息", SensitivePI: false,
		NamePatterns:    []string{`(loan|borrow|repay|overdue|installment|credit|dpd|due_?date)`},
		CommentKeywords: []string{"借款", "贷款", "还款", "逾期", "分期", "授信", "loan", "repay"},
		TypePrefixes:    concat(textTypes, intTypes),
		Basis:           "GB/T 43697-2024 表B.1「个人财产信息／个人借贷信息」典型示例含「个人借贷信息、还款信息、欠款信息」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R020", Name: "通信记录", GBL1: "个人通信信息", GBL2: "个人通信信息", SensitivePI: false,
		NamePatterns:    []string{`(sms|msg|message|call_?log|call_?record|chat|conversation|notify_?content)`},
		CommentKeywords: []string{"短信", "通话", "通信", "消息", "sms", "call log"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人通信信息」典型示例含「通信记录、短信、彩信、语音、电子邮件」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R021", Name: "上网记录", GBL1: "个人上网记录", GBL2: "个人操作记录", SensitivePI: false,
		NamePatterns:    []string{`(browse|visit|click|search|history|page_?view|pv|uv|event_?log|track)`},
		CommentKeywords: []string{"浏览", "点击", "搜索", "访问", "操作记录", "browse", "click"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人上网记录／个人操作记录」典型示例含「网页浏览记录、软件使用记录、点击记录」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
	{
		RuleID: "R022", Name: "个人标签", GBL1: "个人标签信息", GBL2: "个人标签信息", SensitivePI: false,
		NamePatterns:    []string{`(tag|label|profile_?tag|user_?tag|crowd|segment|portrait)`},
		CommentKeywords: []string{"标签", "画像", "人群", "分群", "tag", "label"},
		TypePrefixes:    textTypes,
		Basis:           "GB/T 43697-2024 表B.1「个人标签信息」典型示例含「基于个人上网记录等加工产生的个人用户标签、画像信息」",
		Note:            "无可靠内容正则，只走名称/注释信号，命中即标待复核",
	},
}

// RuleByID 规则索引。
var RuleByID = func() map[string]*Rule {
	m := make(map[string]*Rule, len(Rules))
	for i := range Rules {
		m[Rules[i].RuleID] = &Rules[i]
	}
	return m
}()

// AppendixBL1 附录B 表B.1 全部 16 个一级类别（覆盖率自检用）。
var AppendixBL1 = []string{
	"个人基本资料", "个人身份信息", "个人生物识别信息", "网络身份标识信息",
	"个人健康生理信息", "个人教育工作信息", "个人财产信息", "身份鉴别信息",
	"个人通信信息", "联系人信息", "个人上网记录", "个人设备信息",
	"个人位置信息", "个人标签信息", "个人运动信息", "其他个人信息",
}

func init() {
	for i := range Rules {
		r := &Rules[i]
		for _, p := range r.NamePatterns {
			r.nameRes = append(r.nameRes, regexp.MustCompile(`(?i)`+p))
		}
		if r.ContentRegex != "" {
			// Python re.match + 规则自带 $ 锚点 ≡ 全串匹配；RE2 用 \A...\z 显式全串。
			r.contentRe = regexp.MustCompile(`(?i)\A(?:` + r.ContentRegex + `)\z`)
		}
		r.typeSet = make(map[string]bool, len(r.TypePrefixes))
		for _, t := range r.TypePrefixes {
			r.typeSet[t] = true
		}
		for _, k := range r.CommentKeywords {
			r.commentLow = append(r.commentLow, strings.ToLower(k))
		}
	}
}

// --------------------------------------------------------------------------
// 分级口径
// --------------------------------------------------------------------------

const (
	GBLevelCore      = "核心数据"
	GBLevelImportant = "重要数据"
	GBLevelGeneral   = "一般数据"
)

// 附录H H.4 最低参考级别（一般数据分 4 级框架下）。
// 原文：a) 1) 敏感个人信息不低于4级，一般个人信息不低于2级；
//
//  2. 组织内部员工个人信息不低于2级；3) 去标识化的个人信息不低于2级；
//  4. 个人标签信息不低于2级；5) 有条件开放/共享的公共数据不低于2级，
//     禁止开放/共享的公共数据不低于4级。
const (
	h4FloorSensitivePI = 4
	h4FloorGeneralPI   = 2
	h4FloorEmployeePI  = 2
	h4FloorDeidentPI   = 2
	h4FloorPersonalTag = 2
)

// 条款原文标签。定级时记录"全部适用条款"而不只是决定结果的那一条，便于复核。
var (
	clauseSensitivePI = clause{"附录H H.4 a)1) 敏感个人信息不低于4级", h4FloorSensitivePI}
	clauseGeneralPI   = clause{"附录H H.4 a)1) 一般个人信息不低于2级", h4FloorGeneralPI}
	clauseEmployee    = clause{"附录H H.4 a)2) 组织内部员工个人信息不低于2级", h4FloorEmployeePI}
	clauseDeident     = clause{"附录H H.4 a)3) 去标识化的个人信息不低于2级", h4FloorDeidentPI}
	clausePersonalTag = clause{"附录H H.4 a)4) 个人标签信息不低于2级", h4FloorPersonalTag}
)

type clause struct {
	label string
	level int
}

// JRT0197MappingSuggestion JR/T 0197-2020 五级映射建议。
// 来源说明：JR/T 0197-2020 原文未取得，本映射为建议值，必须经合规/法务确认后方可作为定级依据。
var JRT0197MappingSuggestion = map[string]string{
	"一般数据-1级":        "1级",
	"一般数据-2级":        "2级",
	"一般数据-3级":        "3级",
	"一般数据-4级":        "4级",
	GBLevelImportant: "5级",
	GBLevelCore:      "5级（并按核心数据管理）",
}

const JRT0197MappingBasis = "建议值，非定论。JR/T 0197-2020 原文未取得，本映射需合规/法务确认后方可作为定级依据"

// Grade 分级结果。
type Grade struct {
	GBLevel                string // 核心数据 / 重要数据 / 一般数据
	GBGeneralLevel         *int   // 一般数据时为 1-4，否则 nil
	JRT0197Level           string
	FloorApplied           *int
	FloorBasis             string
	Basis                  string
	NeedsComplianceSignoff bool
	Remarks                string
}

// GradeRule 按 GB/T 43697-2024 附录H 给出一级初判。
//
// 口径：识别到个人信息时，先取 H.4 下限；本函数不给"重要/核心数据"结论——
// 重要数据识别须按附录G 逐条比对，核心数据须按 6.5 及主管部门目录判定，
// 两者都不是字段级规则能自动得出的，一律留空待人工判定。
func GradeRule(r *Rule, isEmployeeData, isDeidentified bool) Grade {
	clauses := []clause{clauseGeneralPI}
	if r.SensitivePI {
		clauses[0] = clauseSensitivePI
	}
	if isEmployeeData {
		clauses = append(clauses, clauseEmployee)
	}
	if isDeidentified {
		clauses = append(clauses, clauseDeident)
	}
	if r.GBL1 == "个人标签信息" {
		clauses = append(clauses, clausePersonalTag)
	}
	floor := 0
	labels := make([]string, 0, len(clauses))
	for _, c := range clauses {
		if c.level > floor {
			floor = c.level
		}
		labels = append(labels, c.label)
	}
	// 自定义规则建议级别与 H.4 下限取最大值（H.4 是强制下限，不可被自定义调低）
	if r.CustomLevel > 0 {
		labels = append(labels, fmt.Sprintf("自定义规则建议级别 %d 级", r.CustomLevel))
		if r.CustomLevel > floor {
			floor = r.CustomLevel
		}
	}
	key := fmt.Sprintf("一般数据-%d级", floor)
	return Grade{
		GBLevel:                GBLevelGeneral,
		GBGeneralLevel:         intPtr(floor),
		JRT0197Level:           JRT0197MappingSuggestion[key],
		FloorApplied:           intPtr(floor),
		FloorBasis:             strings.Join(labels, "；"),
		Basis:                  "GB/T 43697-2024 附录H H.1 + H.4",
		NeedsComplianceSignoff: true,
		Remarks:                "重要数据/核心数据判定不在本工具范围，须按附录G 与主管部门目录人工判定",
	}
}
