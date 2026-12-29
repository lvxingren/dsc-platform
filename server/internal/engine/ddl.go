package engine

import (
	"regexp"
	"strconv"
	"strings"
)

// SHOW CREATE TABLE 解析，从原型 collect.py 等价移植。
// Archery 的列资源接口丢弃类型/注释/可空/键，必须走 describetable 拿 DDL 自行解析。

var indexPrefixRe = regexp.MustCompile(`(?i)^\s*(PRIMARY\s+KEY|UNIQUE\s+KEY|UNIQUE\s+INDEX|UNIQUE|KEY|INDEX|FULLTEXT|SPATIAL|CONSTRAINT|CHECK|FOREIGN\s+KEY)\b`)

var colRe = regexp.MustCompile(`(?s)^\s*` + "`" + `(?P<name>(?:[^` + "`" + `]|` + "``" + `)+)` + "`" + `\s+` +
	`(?P<type>[A-Za-z][A-Za-z0-9_]*)` +
	`(?P<args>\s*\([^)]*\))?` +
	`(?P<rest>.*)$`)

var idxRe = regexp.MustCompile(`(?i)^\s*(?P<kind>PRIMARY\s+KEY|UNIQUE\s+KEY|UNIQUE\s+INDEX|UNIQUE|KEY|INDEX|` +
	`FULLTEXT(?:\s+KEY|\s+INDEX)?|SPATIAL(?:\s+KEY|\s+INDEX)?)` +
	`(?:\s+` + "`" + `[^` + "`" + `]*` + "`" + `)?\s*\((?P<cols>[^)]*)\)`)

var keyRank = map[string]int{"": 0, "MUL": 1, "UNI": 2, "PRI": 3}

var tableCommentRe = regexp.MustCompile(`(?is)\)\s*(?:ENGINE[^;]*?)?COMMENT\s*=?\s*'((?:[^'\\]|\\.|'')*)'`)

var colCommentRe = regexp.MustCompile(`(?is)COMMENT\s+'((?:[^'\\]|\\.|'')*)'`)
var colDefaultRe = regexp.MustCompile(`(?i)DEFAULT\s+('(?:[^'\\]|\\.|'')*'|[^\s,]+)`)
var notNullRe = regexp.MustCompile(`(?i)\bNOT\s+NULL\b`)
var autoIncRe = regexp.MustCompile(`(?i)\bAUTO_INCREMENT\b`)
var digitsRe = regexp.MustCompile(`\d+`)
var wsRe = regexp.MustCompile(`\s+`)

// splitTopLevel 按顶层逗号切分，忽略括号内与引号内的逗号。
func splitTopLevel(body string) []string {
	var parts []string
	var buf strings.Builder
	depth := 0
	var quote byte
	rs := []byte(body)
	for i := 0; i < len(rs); i++ {
		ch := rs[i]
		if quote != 0 {
			buf.WriteByte(ch)
			if ch == '\\' && i+1 < len(rs) {
				i++
				buf.WriteByte(rs[i])
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
			buf.WriteByte(ch)
		case '(':
			depth++
			buf.WriteByte(ch)
		case ')':
			depth--
			buf.WriteByte(ch)
		case ',':
			if depth == 0 {
				parts = append(parts, buf.String())
				buf.Reset()
			} else {
				buf.WriteByte(ch)
			}
		default:
			buf.WriteByte(ch)
		}
	}
	if buf.Len() > 0 {
		parts = append(parts, buf.String())
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// extractBody 取 CREATE TABLE 第一个顶层括号内的内容。
func extractBody(ddl string) string {
	start := strings.IndexByte(ddl, '(')
	if start < 0 {
		return ""
	}
	depth := 0
	var quote byte
	rs := []byte(ddl)
	for i := start; i < len(rs); i++ {
		ch := rs[i]
		if quote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
		} else if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
		} else if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				return ddl[start+1 : i]
			}
		}
	}
	return ddl[start+1:]
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == s[len(s)-1] && (s[0] == '\'' || s[0] == '"') {
		s = s[1 : len(s)-1]
	}
	s = strings.ReplaceAll(s, "''", "'")
	s = strings.ReplaceAll(s, `\'`, "'")
	s = strings.ReplaceAll(s, `\"`, `"`)
	return s
}

func submatch(re *regexp.Regexp, s, group string) string {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	for i, name := range re.SubexpNames() {
		if name == group {
			return m[i]
		}
	}
	return ""
}

// ParseCreateTable 返回 (字段列表, 表注释)。索引项回填到对应字段的 key 上。
func ParseCreateTable(ddl string) ([]Column, string) {
	body := extractBody(ddl)
	var columns []Column
	var indexItems []string
	for _, item := range splitTopLevel(body) {
		if indexPrefixRe.MatchString(item) {
			indexItems = append(indexItems, item)
			continue
		}
		if !colRe.MatchString(item) {
			continue
		}
		name := strings.ReplaceAll(submatch(colRe, item, "name"), "``", "`")
		typ := submatch(colRe, item, "type")
		args := strings.TrimSpace(submatch(colRe, item, "args"))
		rest := submatch(colRe, item, "rest")

		var length *int
		if d := digitsRe.FindString(args); d != "" {
			if n, err := strconv.Atoi(d); err == nil {
				length = &n
			}
		}
		var def *string
		if dm := colDefaultRe.FindStringSubmatch(rest); dm != nil {
			v := unquote(dm[1])
			def = &v
		}
		comment := ""
		if cm := colCommentRe.FindStringSubmatch(rest); cm != nil {
			comment = unquote(cm[1])
		}
		extra := ""
		if autoIncRe.MatchString(rest) {
			extra = "auto_increment"
		}
		columns = append(columns, Column{
			Name:     name,
			ColType:  strings.ToLower(typ + wsRe.ReplaceAllString(args, "")),
			BaseType: strings.ToLower(typ),
			Length:   length,
			Nullable: !notNullRe.MatchString(rest),
			Default:  def,
			Key:      "",
			Extra:    extra,
			Comment:  comment,
		})
	}

	byName := make(map[string]*Column, len(columns))
	for i := range columns {
		byName[strings.ToLower(columns[i].Name)] = &columns[i]
	}
	for _, item := range indexItems {
		if !idxRe.MatchString(item) {
			continue
		}
		kind := wsRe.ReplaceAllString(strings.ToUpper(submatch(idxRe, item, "kind")), " ")
		key := "MUL"
		if kind == "PRIMARY KEY" {
			key = "PRI"
		} else if strings.HasPrefix(kind, "UNIQUE") {
			key = "UNI"
		}
		for _, raw := range strings.Split(submatch(idxRe, item, "cols"), ",") {
			cname := strings.ToLower(strings.Trim(unquote(raw), "`"))
			if col, ok := byName[cname]; ok && keyRank[key] > keyRank[col.Key] {
				col.Key = key
			}
		}
	}

	tableComment := ""
	if tm := tableCommentRe.FindStringSubmatch(ddl); tm != nil {
		tableComment = unquote("'" + tm[1] + "'")
	}
	return columns, tableComment
}

// --------------------------------------------------------------------------
// 采样 SQL 构造
// --------------------------------------------------------------------------

// SampleableBaseTypes 采样只取可能承载 PII 的类型；blob/json/二进制一律跳过。
var SampleableBaseTypes = map[string]bool{
	"char": true, "varchar": true, "text": true, "tinytext": true,
	"mediumtext": true, "longtext": true,
	"bigint": true, "int": true, "integer": true, "decimal": true, "numeric": true,
}

// QuoteIdentMySQL 标识符反引号转义。
func QuoteIdentMySQL(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// QuoteIdentPG 标识符双引号转义。
func QuoteIdentPG(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// BuildSampleSQLMySQL 显式列名，不用 *（Archery query_check 对 * 置 has_star，disable_star 时直接拒）。
func BuildSampleSQLMySQL(table string, columns []string, limit int) string {
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = QuoteIdentMySQL(c)
	}
	return "SELECT " + strings.Join(quoted, ",") + " FROM " + QuoteIdentMySQL(table) +
		" LIMIT " + strconv.Itoa(limit)
}

// BuildSampleSQLPG PostgreSQL 采样 SQL。
func BuildSampleSQLPG(schema, table string, columns []string, limit int) string {
	quoted := make([]string, len(columns))
	for i, c := range columns {
		quoted[i] = QuoteIdentPG(c)
	}
	return "SELECT " + strings.Join(quoted, ",") + " FROM " +
		QuoteIdentPG(schema) + "." + QuoteIdentPG(table) + " LIMIT " + strconv.Itoa(limit)
}
