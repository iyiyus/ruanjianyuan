package handler

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-source/internal/database"
	"go-source/internal/response"
	"go-source/internal/service"
)

// ==================== 数据导入：从 MySQL 备份导入配置 / 应用 / 卡密 ====================

const (
	maxSQLImportSize = 200 << 20
	importSessionTTL = 30 * time.Minute
)

// importKinds 可导入的数据类型：备份表名后缀 → 本站表
var importKinds = []struct {
	Kind   string
	Label  string
	Target string
}{
	{"config", "系统配置", "fa_config"},
	{"category", "应用软件", "fa_category"},
	{"kami", "卡密", "fa_kami"},
}

// importKindRe 识别 fa_config / xx_category / kami 等表名
var importKindRe = regexp.MustCompile(`^(?:[a-z0-9]+_)?(config|category|kami)$`)

// protectedConfigNames 导入时不覆盖：与当前部署环境相关
var protectedConfigNames = map[string]bool{"admin_path": true, "go_project_name": true}

type importSession struct {
	filename string
	tables   map[string]*service.DumpTable // kind → 表
	expireAt time.Time
}

var (
	importSessions   = map[string]*importSession{}
	importSessionsMu sync.Mutex
)

func importKindOf(table string) string {
	if m := importKindRe.FindStringSubmatch(table); m != nil {
		return m[1]
	}
	return ""
}

func cellString(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func categoryKey(r map[string]interface{}) string {
	return cellString(r["name"]) + "\x00" + cellString(r["nickname"]) + "\x00" + cellString(r["bt1a"])
}

// existingCategoryKeys 库中已有应用的去重键（名称 + 版本 + 下载地址）
func existingCategoryKeys(db *gorm.DB) map[string]bool {
	set := map[string]bool{}
	if !tableExists(db, "fa_category") {
		return set
	}
	var rows []struct {
		Name     string  `gorm:"column:name"`
		Nickname string  `gorm:"column:nickname"`
		Bt1a     *string `gorm:"column:bt1a"`
	}
	db.Raw("SELECT name, nickname, bt1a FROM fa_category").Scan(&rows)
	for _, r := range rows {
		bt := ""
		if r.Bt1a != nil {
			bt = *r.Bt1a
		}
		set[r.Name+"\x00"+r.Nickname+"\x00"+bt] = true
	}
	return set
}

func existingKamis(db *gorm.DB) map[string]bool {
	set := map[string]bool{}
	if !tableExists(db, "fa_kami") {
		return set
	}
	var list []string
	db.Raw("SELECT kami FROM fa_kami").Scan(&list)
	for _, k := range list {
		set[k] = true
	}
	return set
}

// importStats 预估新增 / 已存在 / 跳过
func importStats(db *gorm.DB, kind string, t *service.DumpTable) (newN, existN, skipN int) {
	switch kind {
	case "config":
		existing := existingConfigNames(db)
		for _, r := range t.Rows {
			name := cellString(r["name"])
			switch {
			case name == "" || protectedConfigNames[name]:
				skipN++
			case existing[name]:
				existN++
			default:
				newN++
			}
		}
	case "category":
		existing := existingCategoryKeys(db)
		for _, r := range t.Rows {
			if cellString(r["name"]) == "" {
				skipN++
			} else if existing[categoryKey(r)] {
				existN++
			} else {
				newN++
			}
		}
	case "kami":
		existing := existingKamis(db)
		for _, r := range t.Rows {
			k := cellString(r["kami"])
			if k == "" {
				skipN++
			} else if existing[k] {
				existN++
			} else {
				newN++
			}
		}
	}
	return
}

// previewSample 取前 N 行用于预览（长文本截断）
func previewSample(t *service.DumpTable, n int) []map[string]string {
	out := make([]map[string]string, 0, n)
	for i, r := range t.Rows {
		if i >= n {
			break
		}
		m := make(map[string]string, len(r))
		for k, v := range r {
			s := cellString(v)
			if rs := []rune(s); len(rs) > 80 {
				s = string(rs[:80]) + "..."
			}
			m[k] = s
		}
		out = append(out, m)
	}
	return out
}

// PreviewSQLImport 上传 .sql 并解析预览
func PreviewSQLImport(c *gin.Context) {
	fh, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, "请选择 SQL 文件")
		return
	}
	if !strings.EqualFold(filepath.Ext(fh.Filename), ".sql") {
		response.Fail(c, "仅支持 .sql 格式的 MySQL 备份文件")
		return
	}
	if fh.Size > maxSQLImportSize {
		response.Fail(c, "SQL 文件不能超过 200MB")
		return
	}
	f, err := fh.Open()
	if err != nil {
		response.Fail(c, "读取文件失败")
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSQLImportSize+1))
	f.Close()
	if err != nil {
		response.Fail(c, "读取文件失败")
		return
	}

	parsed, seen := service.ParseSQLDump(string(data), func(t string) bool { return importKindOf(t) != "" })

	// 每类优先取 fa_ 前缀的表，其次取第一个匹配的表
	chosen := map[string]*service.DumpTable{}
	for name, t := range parsed {
		kind := importKindOf(name)
		if cur, ok := chosen[kind]; !ok || (name == "fa_"+kind && cur.Name != name) {
			chosen[kind] = t
		}
	}
	used := map[string]bool{}
	db := database.DB
	kinds := make([]gin.H, 0, len(importKinds))
	for _, k := range importKinds {
		t := chosen[k.Kind]
		if t == nil {
			kinds = append(kinds, gin.H{"kind": k.Kind, "label": k.Label, "target": k.Target, "found": false})
			continue
		}
		used[t.Name] = true
		newN, existN, skipN := importStats(db, k.Kind, t)
		kinds = append(kinds, gin.H{
			"kind": k.Kind, "label": k.Label, "target": k.Target, "found": true,
			"table": t.Name, "count": t.RowNum, "columns": t.Columns, "sample": previewSample(t, 10),
			"new": newN, "exist": existN, "skip": skipN, "errors": t.Errors,
		})
	}
	ignored := make([]gin.H, 0)
	for name, n := range seen {
		if !used[name] {
			ignored = append(ignored, gin.H{"table": name, "rows": n})
		}
	}

	token, err := newUploadToken()
	if err != nil {
		response.Fail(c, "生成凭证失败")
		return
	}
	importSessionsMu.Lock()
	now := time.Now()
	for k, s := range importSessions {
		if now.After(s.expireAt) {
			delete(importSessions, k)
		}
	}
	importSessions[token] = &importSession{filename: fh.Filename, tables: chosen, expireAt: now.Add(importSessionTTL)}
	importSessionsMu.Unlock()

	response.OK(c, gin.H{
		"token":    token,
		"filename": fh.Filename,
		"size":     fh.Size,
		"kinds":    kinds,
		"ignored":  ignored,
	})
}

type runImportReq struct {
	Token           string            `json:"token" binding:"required"`
	Kinds           []string          `json:"kinds"`
	Modes           map[string]string `json:"modes"`            // category/kami: append（默认）/ replace
	ConfigOverwrite *bool             `json:"config_overwrite"` // 同名配置是否覆盖值，默认 true
}

type importResult struct {
	Kind     string   `json:"kind"`
	Label    string   `json:"label"`
	Inserted int      `json:"inserted"`
	Updated  int      `json:"updated"`
	Skipped  int      `json:"skipped"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}

// RunSQLImport 按预览结果执行导入
func RunSQLImport(c *gin.Context) {
	var req runImportReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	importSessionsMu.Lock()
	sess := importSessions[req.Token]
	if sess != nil && time.Now().After(sess.expireAt) {
		delete(importSessions, req.Token)
		sess = nil
	}
	importSessionsMu.Unlock()
	if sess == nil {
		response.Fail(c, "解析结果已过期，请重新上传 SQL 文件")
		return
	}
	if len(req.Kinds) == 0 {
		response.Fail(c, "请至少勾选一类数据")
		return
	}
	overwrite := req.ConfigOverwrite == nil || *req.ConfigOverwrite

	db := database.DB
	var results []importResult
	for _, k := range importKinds {
		if !containsStr(req.Kinds, k.Kind) {
			continue
		}
		t := sess.tables[k.Kind]
		if t == nil {
			continue
		}
		res := importResult{Kind: k.Kind, Label: k.Label, Errors: []string{}}
		if !tableExists(db, k.Target) {
			res.Failed = t.RowNum
			res.Errors = append(res.Errors, k.Target+" 表不存在，请先到「数据库修复」修复表结构")
			results = append(results, res)
			continue
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			switch k.Kind {
			case "config":
				importConfigs(tx, t, overwrite, &res)
			default:
				if req.Modes[k.Kind] == "replace" {
					if err := tx.Exec("DELETE FROM " + quoteIdent(k.Target)).Error; err != nil {
						return err
					}
				}
				importAppend(tx, k.Kind, k.Target, t, &res)
			}
			return nil
		})
		if err != nil {
			res.Errors = append(res.Errors, "导入失败，已回滚："+err.Error())
			res.Inserted, res.Updated = 0, 0
		}
		results = append(results, res)
	}

	importSessionsMu.Lock()
	delete(importSessions, req.Token)
	importSessionsMu.Unlock()

	var parts []string
	for _, r := range results {
		parts = append(parts, fmt.Sprintf("%s 新增 %d、更新 %d、跳过 %d、失败 %d", r.Label, r.Inserted, r.Updated, r.Skipped, r.Failed))
	}
	response.OKMsg(c, "导入完成："+strings.Join(parts, "；"), results)
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func addErr(res *importResult, msg string) {
	if len(res.Errors) < 10 {
		res.Errors = append(res.Errors, msg)
	}
}

// importConfigs 同名配置更新 value，缺失的插入；部署相关项不覆盖
func importConfigs(tx *gorm.DB, t *service.DumpTable, overwrite bool, res *importResult) {
	existing := existingConfigNames(tx)
	cols := tableColumns(tx, "fa_config")
	for _, r := range t.Rows {
		name := cellString(r["name"])
		if name == "" || protectedConfigNames[name] {
			res.Skipped++
			continue
		}
		value := cellString(r["value"])
		if existing[name] {
			if !overwrite {
				res.Skipped++
				continue
			}
			if err := tx.Exec("UPDATE fa_config SET value = ? WHERE name = ?", value, name).Error; err != nil {
				res.Failed++
				addErr(res, name+"："+err.Error())
				continue
			}
			res.Updated++
			continue
		}
		// 新增：value/content 等 NOT NULL 字段补空串
		row := map[string]interface{}{}
		for _, f := range []string{"group", "title", "tip", "type", "value", "content", "rule", "extend"} {
			if _, ok := cols[f]; ok {
				row[f] = cellString(r[f])
			}
		}
		for k, v := range r {
			lk := strings.ToLower(k)
			if _, ok := cols[lk]; ok && lk != "id" {
				if _, set := row[lk]; !set {
					row[lk] = v
				}
			}
		}
		row["name"] = name
		if err := insertRow(tx, "fa_config", row); err != nil {
			res.Failed++
			addErr(res, name+"："+err.Error())
			continue
		}
		existing[name] = true
		res.Inserted++
	}
}

// importAppend 追加导入应用 / 卡密（丢弃原 id，按业务键去重）
func importAppend(tx *gorm.DB, kind, target string, t *service.DumpTable, res *importResult) {
	cols := tableColumns(tx, target)
	var seen map[string]bool
	if kind == "category" {
		seen = existingCategoryKeys(tx)
	} else {
		seen = existingKamis(tx)
	}

	for _, r := range t.Rows {
		var key, label string
		if kind == "category" {
			key, label = categoryKey(r), cellString(r["name"])
			if cellString(r["name"]) == "" {
				res.Skipped++
				continue
			}
		} else {
			key, label = cellString(r["kami"]), cellString(r["kami"])
			if key == "" {
				res.Skipped++
				continue
			}
		}
		if seen[key] {
			res.Skipped++
			continue
		}
		row := map[string]interface{}{}
		for k, v := range r {
			lk := strings.ToLower(k)
			if _, ok := cols[lk]; ok && lk != "id" {
				row[lk] = v
			}
		}
		if err := insertRow(tx, target, row); err != nil {
			res.Failed++
			addErr(res, label+"："+err.Error())
			continue
		}
		seen[key] = true
		res.Inserted++
	}
}

// insertRow 插入一行；MySQL 单条语句失败只回滚该语句，不影响事务内其它行
func insertRow(tx *gorm.DB, table string, row map[string]interface{}) error {
	if len(row) == 0 {
		return fmt.Errorf("没有可导入的字段")
	}
	names := make([]string, 0, len(row))
	marks := make([]string, 0, len(row))
	args := make([]interface{}, 0, len(row))
	for k, v := range row {
		names = append(names, quoteIdent(k))
		marks = append(marks, "?")
		args = append(args, v)
	}
	sql := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", quoteIdent(table), strings.Join(names, ","), strings.Join(marks, ","))
	return tx.Exec(sql, args...).Error
}
