// Package report xlsx 报告导出，从原型 report.py 等价移植。
// 汇总 sheet 居首，明细 25 列定稿，口径声明完整保留。
package report

import (
	"fmt"
	"sort"

	"github.com/xuri/excelize/v2"

	"dsc-platform/server/internal/engine"
)

// Gap 未覆盖/错误条目。
type Gap struct {
	Instance string
	DBName   string
	Table    string
	Stage    string
	Reason   string
}

// MetaItem 汇总页键值对（有序）。
type MetaItem struct{ Key, Value string }

var detailHeaders = []string{
	"实例", "库", "表", "表注释", "字段", "类型", "长度", "可空", "键", "字段注释",
	"规则ID", "识别类型", "附录B一级类别", "附录B二级类别", "敏感个人信息",
	"GB/T43697级别", "一般数据级", "JR/T0197建议级", "H.4下限依据",
	"置信度", "状态", "证据", "脱敏片段", "备选规则", "依据",
}

var ruleHeaders = []string{
	"规则ID", "识别类型", "附录B一级类别", "附录B二级类别", "敏感个人信息",
	"内容正则", "校验位", "类型约束", "列宽下限要求", "依据", "备注",
}

var gapHeaders = []string{"实例", "库", "表", "环节", "原因"}

var detailWidths = []float64{16, 16, 24, 24, 24, 16, 8, 6, 6, 28, 8, 18, 18, 20, 12,
	12, 14, 14, 34, 8, 12, 60, 28, 34, 60}
var ruleWidths = []float64{8, 20, 18, 22, 12, 60, 16, 40, 12, 60, 60}
var gapWidths = []float64{16, 16, 24, 16, 70}

func yesNo(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

func writeSheet(f *excelize.File, title string, headers []string, rows [][]any, widths []float64, headStyle int) error {
	if _, err := f.NewSheet(title); err != nil {
		return err
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(title, cell, h)
		_ = f.SetCellStyle(title, cell, cell, headStyle)
	}
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			_ = f.SetCellValue(title, cell, v)
		}
	}
	lastCol, _ := excelize.ColumnNumberToName(len(headers))
	_ = f.SetPanes(title, &excelize.Panes{
		Freeze: true, Split: false, XSplit: 0, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
	})
	if len(rows) > 0 {
		_ = f.AutoFilter(title, fmt.Sprintf("A1:%s%d", lastCol, len(rows)+1), nil)
	}
	for i, w := range widths {
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(title, col, col, w)
	}
	return nil
}

// WriteXLSX 生成四 sheet 报告：汇总、字段明细、规则库、未覆盖与错误。
func WriteXLSX(path string, manifest []engine.ManifestRow, gaps []Gap, meta []MetaItem) error {
	f := excelize.NewFile()
	defer f.Close()

	headStyle, _ := f.NewStyle(&excelize.Style{
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"1F3864"}, Pattern: 1},
		Font:      &excelize.Font{Color: "FFFFFF", Bold: true},
		Alignment: &excelize.Alignment{Vertical: "center", WrapText: true},
	})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 12}})
	boldStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})

	// ---- 汇总（居首）----
	sheet := "汇总"
	if _, err := f.NewSheet(sheet); err != nil {
		return err
	}
	_ = f.DeleteSheet("Sheet1") // 默认 sheet 在有其他 sheet 后才可删
	f.SetCellValue(sheet, "A1", "敏感数据识别与分类分级清单")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)
	row := 3
	for _, m := range meta {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), m.Key)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), boldStyle)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), m.Value)
		row++
	}
	row++
	f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "按 GB/T 43697 附录B 一级类别分布")
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), titleStyle)
	row++
	for i, h := range []string{"一级类别", "字段数", "规则覆盖"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, row)
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, boldStyle)
	}
	row++
	l1count := map[string]int{}
	for _, m := range manifest {
		l1count[m.GBL1]++
	}
	for _, l1 := range engine.AppendixBL1 {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), l1)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), l1count[l1])
		covered := "规则库未覆盖"
		if l1count[l1] > 0 {
			covered = "已覆盖"
		}
		f.SetCellValue(sheet, fmt.Sprintf("C%d", row), covered)
		row++
	}
	nonPI := 0
	for _, m := range manifest {
		if !inAppendixB(m.GBL1) {
			nonPI++
		}
	}
	f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "非个人信息/规则库未覆盖类别")
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), boldStyle)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), nonPI)
	row += 2

	f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "按级别分布")
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), titleStyle)
	row++
	type counter struct {
		label string
		count map[string]int
	}
	levelCount, jrtCount, statusCount, piCount := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for _, m := range manifest {
		if m.GBGeneralLevel != nil {
			levelCount[fmt.Sprintf("一般数据-%d级", *m.GBGeneralLevel)]++
		}
		jrtCount[m.JRT0197Level]++
		statusCount[m.Status]++
		piCount[yesNo(m.SensitivePI)]++
	}
	for _, c := range []counter{
		{"GB/T43697 一般数据4级", levelCount},
		{"JR/T0197 建议级", jrtCount},
		{"判定状态", statusCount},
		{"敏感个人信息", piCount},
	} {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), c.label)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), boldStyle)
		row++
		keys := make([]string, 0, len(c.count))
		for k := range c.count {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			f.SetCellValue(sheet, fmt.Sprintf("A%d", row), k)
			f.SetCellValue(sheet, fmt.Sprintf("B%d", row), c.count[k])
			row++
		}
		row++
	}

	f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "口径声明")
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("A%d", row), titleStyle)
	row++
	for _, line := range []string{
		"1. 本清单为只读旁路识别结果，不写目标库任何表，不改任何配置。",
		"2. 采样值不落盘，仅保留计数、命中率、校验位通过率与脱敏片段。",
		"3. 重要数据/核心数据判定不在本工具范围，须按 GB/T 43697-2024 附录G 与主管部门目录人工判定。",
		"4. JR/T 0197 映射为建议值：" + engine.JRT0197MappingBasis + "。",
		"5. 置信度低于阈值的字段不进入本清单；状态为「待采样验证」「待人工复核」的必须人工确认。",
	} {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), line)
		row++
	}
	f.SetColWidth(sheet, "A", "A", 34)
	f.SetColWidth(sheet, "B", "B", 46)
	f.SetColWidth(sheet, "C", "C", 20)

	// ---- 字段明细 ----
	var detailRows [][]any
	for _, m := range manifest {
		length := any(nil)
		if m.Length != nil {
			length = *m.Length
		}
		general := any(nil)
		if m.GBGeneralLevel != nil {
			general = *m.GBGeneralLevel
		}
		detailRows = append(detailRows, []any{
			m.Instance, m.DBName, m.Table, m.TableComment, m.Column, m.ColType,
			length, yesNo(m.Nullable), m.Key, m.Comment,
			m.RuleID, m.RuleName, m.GBL1, m.GBL2, yesNo(m.SensitivePI),
			m.GBLevel, general, m.JRT0197Level, m.FloorBasis,
			m.Confidence, m.Status, m.Evidence, m.Fragments, m.Alternatives, m.Basis,
		})
	}
	if err := writeSheet(f, "字段明细", detailHeaders, detailRows, detailWidths, headStyle); err != nil {
		return err
	}

	// ---- 规则库 ----
	var ruleRows [][]any
	for i := range engine.Rules {
		r := &engine.Rules[i]
		content := r.ContentRegex
		if content == "" {
			content = "（无，仅元数据信号）"
		}
		cd := r.Checkdigit
		if cd == "" {
			cd = "（无）"
		}
		types := "（不限）"
		if len(r.TypePrefixes) > 0 {
			types = joinStrings(r.TypePrefixes, "/")
		}
		minLen := "（不限）"
		if r.MinLen != nil {
			minLen = fmt.Sprintf("%d", *r.MinLen)
		}
		ruleRows = append(ruleRows, []any{
			r.RuleID, r.Name, r.GBL1, r.GBL2, yesNo(r.SensitivePI),
			content, cd, types, minLen, r.Basis, r.Note,
		})
	}
	if err := writeSheet(f, "规则库", ruleHeaders, ruleRows, ruleWidths, headStyle); err != nil {
		return err
	}

	// ---- 未覆盖与错误 ----
	var gapRows [][]any
	for _, g := range gaps {
		gapRows = append(gapRows, []any{g.Instance, g.DBName, g.Table, g.Stage, g.Reason})
	}
	if err := writeSheet(f, "未覆盖与错误", gapHeaders, gapRows, gapWidths, headStyle); err != nil {
		return err
	}

	// 汇总居首
	idx, _ := f.GetSheetIndex(sheet)
	f.SetActiveSheet(idx)
	return f.SaveAs(path)
}

func inAppendixB(l1 string) bool {
	for _, c := range engine.AppendixBL1 {
		if c == l1 {
			return true
		}
	}
	return false
}

func joinStrings(ss []string, sep string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += sep
		}
		out += s
	}
	return out
}
