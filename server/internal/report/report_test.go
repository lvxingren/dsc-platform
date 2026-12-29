package report

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"

	"dsc-platform/server/internal/engine"
)

// 与原型 selftest 第 6 节同口径：四 sheet 结构、明细 25 列、汇总居首。
func TestWriteXLSX(t *testing.T) {
	cols, tcmt := engine.ParseCreateTable("CREATE TABLE `t` (\n" +
		"  `id_card_no` varchar(32) NOT NULL COMMENT '身份证号',\n" +
		"  `mobile` varchar(20) DEFAULT NULL COMMENT '手机号'\n" +
		") ENGINE=InnoDB COMMENT='测试表'")
	tbl := engine.Table{Instance: "inst_a", DBName: "db_loan", Name: "t", Comment: tcmt, Columns: cols}
	id18 := "110101199003071234" // 合成占位，仅验证结构；识别走引擎
	_ = id18
	samples := map[engine.SampleKey]map[string][]string{
		{Instance: "inst_a", DB: "db_loan", Table: "t"}: {
			"mobile": {"13800000000", "13800000000"},
		},
	}
	rows := engine.BuildManifest([]engine.Table{tbl}, samples, 0.30)
	if len(rows) == 0 {
		t.Fatal("清单为空")
	}
	gaps := []Gap{{Instance: "inst_a", DBName: "db_x", Stage: "表结构", Reason: "示例"}}
	meta := []MetaItem{{"扫描时间", "selftest"}, {"表数", "1"}}
	out := filepath.Join(t.TempDir(), "report.xlsx")
	if err := WriteXLSX(out, rows, gaps, meta); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(out)
	if err != nil || fi.Size() < 5000 {
		t.Fatalf("xlsx 生成异常: %v size=%d", err, fi.Size())
	}
	f, err := excelize.OpenFile(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	want := []string{"汇总", "字段明细", "规则库", "未覆盖与错误"}
	if len(sheets) != len(want) {
		t.Fatalf("sheet 集合不符: %v", sheets)
	}
	for i, s := range want {
		if sheets[i] != s {
			t.Errorf("sheet 顺序不符: %v", sheets)
		}
	}
	detailRows, err := f.GetRows("字段明细")
	if err != nil {
		t.Fatal(err)
	}
	if len(detailRows) != len(rows)+1 {
		t.Errorf("明细行数应=清单+表头: %d vs %d", len(detailRows), len(rows)+1)
	}
	if len(detailRows[0]) != 25 {
		t.Errorf("明细列数应=25: %d", len(detailRows[0]))
	}
	// 口径声明必须完整
	summary, _ := f.GetRows("汇总")
	found := 0
	for _, row := range summary {
		for _, cell := range row {
			if len(cell) > 2 && (cell[:2] == "1." || cell[:2] == "2." || cell[:2] == "3." ||
				cell[:2] == "4." || cell[:2] == "5.") {
				found++
			}
		}
	}
	if found < 5 {
		t.Errorf("口径声明应含 5 条，实得 %d", found)
	}
}
