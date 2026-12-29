package connector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// 模拟 Archery：JWT 登录、describetable 返回 DDL、execute 返回采样、429 重试。
func TestArcheryAdapter(t *testing.T) {
	var throttledOnce atomic.Bool
	var executeCalls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/token/", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"access": "tok-a", "refresh": "tok-r"})
	})
	mux.HandleFunc("/api/v1/sqlquery/instances/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-a" {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{{"instance_name": "inst_a"}},
		})
	})
	mux.HandleFunc("/api/v1/sqlquery/resources/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("resource_type") {
		case "database":
			json.NewEncoder(w).Encode(map[string]any{"status": 0, "data": []string{"db_loan"}})
		case "table":
			json.NewEncoder(w).Encode(map[string]any{"status": 0, "data": []string{"t_loan_apply"}})
		}
	})
	mux.HandleFunc("/api/v1/sqlquery/describetable/", func(w http.ResponseWriter, r *http.Request) {
		ddl := "CREATE TABLE `t_loan_apply` (\n" +
			"  `id_card_no` varchar(32) NOT NULL COMMENT '身份证号',\n" +
			"  `mobile` varchar(20) DEFAULT NULL COMMENT '手机号'\n" +
			") ENGINE=InnoDB COMMENT='借款申请表'"
		json.NewEncoder(w).Encode(map[string]any{
			"status": 0,
			"data":   map[string]any{"rows": [][]string{{"t_loan_apply", ddl}}},
		})
	})
	mux.HandleFunc("/api/v1/sqlquery/execute/", func(w http.ResponseWriter, r *http.Request) {
		executeCalls.Add(1)
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		sqlText, _ := body["sql_content"].(string)
		if sqlText == "" || sqlText[0:6] != "SELECT" {
			t.Errorf("execute 应收到显式 SELECT: %q", sqlText)
		}
		if throttledOnce.CompareAndSwap(false, true) {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"status": 0,
			"data": map[string]any{
				"column_list": []string{"id_card_no", "mobile"},
				"rows":        [][]any{{"110101199003071234", "13800000000"}},
			},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewArchery(srv.URL, "scanner", "pw", 6000)
	ctx := context.Background()
	if err := c.Login(ctx); err != nil {
		t.Fatal(err)
	}
	insts, err := c.ListInstances(ctx)
	if err != nil || len(insts) != 1 || insts[0] != "inst_a" {
		t.Fatalf("列实例失败: %v %v", insts, err)
	}
	dbs, err := c.ListDatabases(ctx, "inst_a")
	if err != nil || len(dbs) != 1 {
		t.Fatalf("列库失败: %v %v", dbs, err)
	}
	tables, err := c.ListTables(ctx, "inst_a", "db_loan")
	if err != nil || len(tables) != 1 {
		t.Fatalf("列表失败: %v %v", tables, err)
	}
	tbl, err := c.DescribeTable(ctx, "inst_a", "db_loan", "t_loan_apply")
	if err != nil {
		t.Fatal(err)
	}
	if tbl.Comment != "借款申请表" || len(tbl.Columns) != 2 {
		t.Fatalf("DDL 解析失败: %+v", tbl)
	}
	if tbl.Columns[0].Comment != "身份证号" || tbl.Columns[0].BaseType != "varchar" {
		t.Fatalf("describetable 通道应保留完整列信息: %+v", tbl.Columns[0])
	}
	samples, err := c.SampleTable(ctx, tbl, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples["mobile"]) != 1 || samples["mobile"][0] != "13800000000" {
		t.Fatalf("采样结果不符: %v", samples)
	}
	if executeCalls.Load() != 2 {
		t.Errorf("429 应重试一次，execute 调用 %d 次", executeCalls.Load())
	}
	if c.Stats.Throttled != 1 || c.Stats.Retries != 1 {
		t.Errorf("限速统计不符: %+v", c.Stats)
	}
}
