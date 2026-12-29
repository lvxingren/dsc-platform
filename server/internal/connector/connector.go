// Package connector 只读采集层：直连 MySQL/PostgreSQL 与 Archery API 双通道。
//
// 纪律：只发 SELECT 与元数据查询；不写目标库任何表、不改任何配置。
// 采样值只在内存中参与识别，调用方负责不落明文。
package connector

import (
	"context"
	"fmt"

	"dsc-platform/server/internal/engine"
)

// Collector 统一采集接口。instance 对直连通道恒为数据源名；Archery 通道为实例名。
type Collector interface {
	// ListInstances 直连通道返回单实例（数据源名）；Archery 返回资源组内实例。
	ListInstances(ctx context.Context) ([]string, error)
	ListDatabases(ctx context.Context, instance string) ([]string, error)
	ListTables(ctx context.Context, instance, db string) ([]string, error)
	DescribeTable(ctx context.Context, instance, db, table string) (engine.Table, error)
	// SampleTable 返回 {列名: [非空字符串值]}，只取可采样类型。
	SampleTable(ctx context.Context, t engine.Table, limit int) (map[string][]string, error)
	Close()
}

// sampleableColumns 过滤可采样列（与原型 SAMPLEABLE_BASE_TYPES 对齐，PG 类型做归一化）。
func sampleableColumns(t engine.Table) []string {
	var cols []string
	for _, c := range t.Columns {
		if engine.SampleableBaseTypes[c.BaseType] || pgSampleable[c.BaseType] {
			cols = append(cols, c.Name)
		}
	}
	return cols
}

// PG 类型归一化映射之外的可采样类型。
var pgSampleable = map[string]bool{
	"character": true, "character varying": true, "bpchar": true,
	"smallint": true, "int4": true, "int8": true, "int2": true,
	"float4": true, "float8": true, "money": true,
}

// rowsToSamples 把查询结果转成 {列名: [非空字符串值]}。
func rowsToSamples(colNames []string, rows [][]any) map[string][]string {
	out := make(map[string][]string, len(colNames))
	for _, c := range colNames {
		out[c] = nil
	}
	for _, row := range rows {
		for i, name := range colNames {
			if i >= len(row) || row[i] == nil {
				continue
			}
			out[name] = append(out[name], toString(row[i]))
		}
	}
	return out
}

func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprintf("%v", x)
	}
}
