package service

import (
	"errors"
	"regexp"
	"strings"
)

// ==================== MySQL 备份文件解析（phpMyAdmin / mysqldump） ====================

// DumpTable 备份中某张表的数据
type DumpTable struct {
	Name    string                   `json:"name"`    // 表名（小写，去掉库名与引号）
	Columns []string                 `json:"columns"` // 列名（来自 INSERT 列清单或 CREATE TABLE）
	Rows    []map[string]interface{} `json:"-"`       // 行数据：值为 nil 或 string
	RowNum  int                      `json:"row_num"`
	Errors  []string                 `json:"errors,omitempty"`
}

// DumpColumn CREATE TABLE 中的列定义
type DumpColumn struct {
	Name string
	Def  string // 列名之后的完整定义，如 varchar(30) NOT NULL DEFAULT ''
}

var (
	insertHeadRe = regexp.MustCompile("(?is)^(?:INSERT|REPLACE)\\s+(?:(?:LOW_PRIORITY|DELAYED|HIGH_PRIORITY)\\s+)?(?:IGNORE\\s+)?INTO\\s+([`\"]?[\\w$]+[`\"]?(?:\\s*\\.\\s*[`\"]?[\\w$]+[`\"]?)?)\\s*(\\([^)]*\\))?\\s*VALUES?\\s*")
	createHeadRe = regexp.MustCompile("(?is)^CREATE\\s+(?:TEMPORARY\\s+)?TABLE\\s+(?:IF\\s+NOT\\s+EXISTS\\s+)?([`\"]?[\\w$]+[`\"]?(?:\\s*\\.\\s*[`\"]?[\\w$]+[`\"]?)?)\\s*\\(")
	identRe      = regexp.MustCompile("^[`\"]?([\\w$]+)[`\"]?")
)

// normalizeTableName `db`.`fa_config` -> fa_config
func normalizeTableName(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	return strings.ToLower(strings.Trim(strings.TrimSpace(s), "`\""))
}

// SplitSQLStatements 按分号拆分语句，正确处理字符串、反引号与注释
func SplitSQLStatements(sql string) []string {
	var stmts []string
	var b strings.Builder
	n := len(sql)
	flush := func() {
		if s := strings.TrimSpace(b.String()); s != "" {
			stmts = append(stmts, s)
		}
		b.Reset()
	}
	for i := 0; i < n; i++ {
		ch := sql[i]
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			quote := ch
			b.WriteByte(ch)
			i++
			for i < n {
				c := sql[i]
				b.WriteByte(c)
				if c == '\\' && quote != '`' && i+1 < n {
					i++
					b.WriteByte(sql[i])
				} else if c == quote {
					if i+1 < n && sql[i+1] == quote { // '' 转义
						i++
						b.WriteByte(sql[i])
					} else {
						break
					}
				}
				i++
			}
		case ch == '-' && i+1 < n && sql[i+1] == '-' && (i+2 >= n || sql[i+2] == ' ' || sql[i+2] == '\t' || sql[i+2] == '\n' || sql[i+2] == '\r'):
			for i < n && sql[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case ch == '#':
			for i < n && sql[i] != '\n' {
				i++
			}
			b.WriteByte('\n')
		case ch == '/' && i+1 < n && sql[i+1] == '*':
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				i = n
			} else {
				i += end + 3
			}
			b.WriteByte(' ')
		case ch == ';':
			flush()
		default:
			b.WriteByte(ch)
		}
	}
	flush()
	return stmts
}

// ParseCreateTable 解析 CREATE TABLE，返回表名与列定义
func ParseCreateTable(stmt string) (string, []DumpColumn, bool) {
	loc := createHeadRe.FindStringSubmatchIndex(stmt)
	if loc == nil {
		return "", nil, false
	}
	table := normalizeTableName(stmt[loc[2]:loc[3]])
	body := stmt[loc[1]:]
	// 取到与开头括号匹配的右括号
	depth, end := 1, -1
	inQuote := byte(0)
	for i := 0; i < len(body); i++ {
		c := body[i]
		if inQuote != 0 {
			if c == '\\' && inQuote != '`' {
				i++
			} else if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inQuote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return table, nil, false
	}
	var cols []DumpColumn
	for _, part := range splitTopLevel(body[:end], ',') {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		upper := strings.ToUpper(part)
		skip := false
		for _, kw := range []string{"PRIMARY ", "KEY ", "UNIQUE ", "INDEX ", "CONSTRAINT ", "FULLTEXT ", "SPATIAL ", "CHECK ", "FOREIGN "} {
			if strings.HasPrefix(upper, kw) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		m := identRe.FindStringSubmatchIndex(part)
		if m == nil {
			continue
		}
		cols = append(cols, DumpColumn{Name: part[m[2]:m[3]], Def: strings.TrimSpace(part[m[1]:])})
	}
	return table, cols, true
}

// splitTopLevel 在括号深度 0 且不在引号内时按分隔符拆分
func splitTopLevel(s string, sep byte) []string {
	var parts []string
	depth, start := 0, 0
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQuote != 0 {
			if c == '\\' && inQuote != '`' {
				i++
			} else if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inQuote = c
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// parseInsert 解析 INSERT 语句，返回表名、列清单（可能为空）与各行的值
func parseInsert(stmt string) (string, []string, [][]interface{}, error) {
	loc := insertHeadRe.FindStringSubmatchIndex(stmt)
	if loc == nil {
		return "", nil, nil, errors.New("不是 INSERT 语句")
	}
	table := normalizeTableName(stmt[loc[2]:loc[3]])
	var cols []string
	if loc[4] >= 0 {
		inner := strings.Trim(stmt[loc[4]:loc[5]], "()")
		for _, c := range strings.Split(inner, ",") {
			if c = strings.Trim(strings.TrimSpace(c), "`\""); c != "" {
				cols = append(cols, c)
			}
		}
	}
	rows, err := parseValueTuples(stmt[loc[1]:])
	return table, cols, rows, err
}

// parseValueTuples 解析 (v1, v2), (v3, v4) ...
func parseValueTuples(s string) ([][]interface{}, error) {
	var rows [][]interface{}
	i, n := 0, len(s)
	skipSpace := func() {
		for i < n && (s[i] == ' ' || s[i] == '\n' || s[i] == '\r' || s[i] == '\t') {
			i++
		}
	}
	for {
		skipSpace()
		if i >= n || s[i] != '(' {
			break
		}
		i++
		var row []interface{}
		for {
			skipSpace()
			if i >= n {
				return rows, errors.New("VALUES 不完整")
			}
			if s[i] == ')' {
				i++
				break
			}
			val, next, err := parseValue(s, i)
			if err != nil {
				return rows, err
			}
			row = append(row, val)
			i = next
			skipSpace()
			if i < n && s[i] == ',' {
				i++
				continue
			}
			if i < n && s[i] == ')' {
				i++
				break
			}
			return rows, errors.New("VALUES 格式错误")
		}
		rows = append(rows, row)
		skipSpace()
		if i < n && s[i] == ',' {
			i++
			continue
		}
		break // 末尾可能是 ON DUPLICATE KEY UPDATE，忽略
	}
	return rows, nil
}

// parseValue 解析单个值：字符串 / NULL / 数字 / 其它裸值
func parseValue(s string, i int) (interface{}, int, error) {
	n := len(s)
	// _utf8mb4'xx'、_binary'xx' 等带字符集前缀的字符串
	if s[i] == '_' {
		j := i + 1
		for j < n && (s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9') {
			j++
		}
		for j < n && s[j] == ' ' {
			j++
		}
		if j < n && (s[j] == '\'' || s[j] == '"') {
			i = j
		}
	}
	if s[i] == '\'' || s[i] == '"' {
		quote := s[i]
		var b strings.Builder
		i++
		for i < n {
			c := s[i]
			if c == '\\' && i+1 < n {
				i++
				switch s[i] {
				case '0':
					b.WriteByte(0)
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case 'b':
					b.WriteByte('\b')
				case 'Z':
					b.WriteByte(26)
				default:
					b.WriteByte(s[i]) // \' \" \\ \% \_ 等
				}
				i++
				continue
			}
			if c == quote {
				if i+1 < n && s[i+1] == quote {
					b.WriteByte(quote)
					i += 2
					continue
				}
				return b.String(), i + 1, nil
			}
			b.WriteByte(c)
			i++
		}
		return nil, i, errors.New("字符串未闭合")
	}
	j := i
	for j < n && s[j] != ',' && s[j] != ')' {
		j++
	}
	raw := strings.TrimSpace(s[i:j])
	if strings.EqualFold(raw, "NULL") {
		return nil, j, nil
	}
	return raw, j, nil
}

// ParseSQLDump 解析备份文件，只保留 want 返回 true 的表的数据；
// 同时返回所有出现过数据的表及行数，便于前端提示哪些表被忽略
func ParseSQLDump(sql string, want func(table string) bool) (map[string]*DumpTable, map[string]int) {
	sql = strings.TrimPrefix(sql, "\xEF\xBB\xBF")
	tables := map[string]*DumpTable{}
	seen := map[string]int{}
	createCols := map[string][]string{}

	for _, stmt := range SplitSQLStatements(sql) {
		head := strings.ToUpper(stmt[:min(len(stmt), 16)])
		switch {
		case strings.HasPrefix(head, "CREATE"):
			if name, cols, ok := ParseCreateTable(stmt); ok {
				names := make([]string, 0, len(cols))
				for _, c := range cols {
					names = append(names, c.Name)
				}
				createCols[name] = names
			}
		case strings.HasPrefix(head, "INSERT") || strings.HasPrefix(head, "REPLACE"):
			name, cols, rows, err := parseInsert(stmt)
			if name == "" {
				continue
			}
			seen[name] += len(rows)
			if !want(name) {
				continue
			}
			t := tables[name]
			if t == nil {
				t = &DumpTable{Name: name}
				tables[name] = t
			}
			if err != nil {
				t.Errors = appendLimited(t.Errors, err.Error())
			}
			if len(cols) == 0 {
				cols = createCols[name]
			}
			if len(cols) == 0 {
				t.Errors = appendLimited(t.Errors, "INSERT 未写列名且备份中没有对应的 CREATE TABLE，无法识别字段")
				continue
			}
			if len(t.Columns) == 0 {
				t.Columns = cols
			}
			for _, r := range rows {
				if len(r) != len(cols) {
					t.Errors = appendLimited(t.Errors, "存在列数与字段数不一致的行，已跳过")
					continue
				}
				m := make(map[string]interface{}, len(cols))
				for k, c := range cols {
					m[c] = r[k]
				}
				t.Rows = append(t.Rows, m)
			}
			t.RowNum = len(t.Rows)
		}
	}
	return tables, seen
}

func appendLimited(list []string, msg string) []string {
	for _, m := range list {
		if m == msg {
			return list
		}
	}
	if len(list) >= 10 {
		return list
	}
	return append(list, msg)
}
