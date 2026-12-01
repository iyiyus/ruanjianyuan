package handler

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-source/internal/database"
	"go-source/internal/model"
	"go-source/internal/response"
	"go-source/internal/service"
)

// ==================== 数据库修复：补齐缺失配置项与表结构 ====================

type dbColumn struct {
	Name     string `gorm:"column:name"`
	DataType string `gorm:"column:data_type"`
	CharLen  *int64 `gorm:"column:char_len"`
}

func tableExists(db *gorm.DB, table string) bool {
	var n int64
	db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?", table).Scan(&n)
	return n > 0
}

// tableColumns 表的现有字段（键为小写列名）
func tableColumns(db *gorm.DB, table string) map[string]dbColumn {
	var cols []dbColumn
	db.Raw("SELECT COLUMN_NAME AS name, DATA_TYPE AS data_type, CHARACTER_MAXIMUM_LENGTH AS char_len "+
		"FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ?", table).Scan(&cols)
	m := make(map[string]dbColumn, len(cols))
	for _, c := range cols {
		m[strings.ToLower(c.Name)] = c
	}
	return m
}

func quoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

var varcharRe = regexp.MustCompile(`(?i)^varchar\((\d+)\)`)

// schemaCheck 表结构检查项
type schemaCheck struct {
	Item    string `json:"item"`
	Status  string `json:"status"` // ok / missing / warning
	Desc    string `json:"desc"`
	Fixable bool   `json:"fixable"`
}

// schemaFix 修复动作
type schemaFix struct {
	desc string
	run  func(db *gorm.DB) error
}

// inspectSchema 对比标准结构，返回检查项与对应的修复动作
func inspectSchema(db *gorm.DB) ([]schemaCheck, []schemaFix) {
	var checks []schemaCheck
	var fixes []schemaFix

	for _, t := range baseTableDDL {
		t := t
		_, cols, _ := service.ParseCreateTable(t.DDL)
		if !tableExists(db, t.Name) {
			checks = append(checks, schemaCheck{t.Name, "missing", "表不存在，修复时自动创建", true})
			fixes = append(fixes, schemaFix{"创建表 " + t.Name, func(db *gorm.DB) error { return db.Exec(t.DDL).Error }})
			continue
		}
		actual := tableColumns(db, t.Name)
		var missing, short []string
		for _, col := range cols {
			col := col
			cur, ok := actual[strings.ToLower(col.Name)]
			if !ok {
				missing = append(missing, col.Name)
				fixes = append(fixes, schemaFix{fmt.Sprintf("%s 添加字段 %s", t.Name, col.Name), func(db *gorm.DB) error {
					return db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", quoteIdent(t.Name), quoteIdent(col.Name), col.Def)).Error
				}})
				continue
			}
			m := varcharRe.FindStringSubmatch(col.Def)
			if m == nil || cur.CharLen == nil || !strings.EqualFold(cur.DataType, "varchar") {
				continue
			}
			want, _ := strconv.ParseInt(m[1], 10, 64)
			if *cur.CharLen < want {
				// fa_config.name 在下方单独展示
				if !(t.Name == "fa_config" && col.Name == "name") {
					short = append(short, fmt.Sprintf("%s(%d→%d)", col.Name, *cur.CharLen, want))
				}
				fixes = append(fixes, schemaFix{fmt.Sprintf("%s.%s 扩容为 varchar(%d)", t.Name, col.Name, want), func(db *gorm.DB) error {
					return db.Exec(fmt.Sprintf("ALTER TABLE %s MODIFY COLUMN %s %s", quoteIdent(t.Name), quoteIdent(col.Name), col.Def)).Error
				}})
			}
		}
		switch {
		case len(missing) > 0:
			checks = append(checks, schemaCheck{t.Name, "missing", "缺少字段：" + strings.Join(missing, "、"), true})
		case len(short) == 0:
			checks = append(checks, schemaCheck{t.Name, "ok", "表结构正常", false})
		}
		if len(short) > 0 {
			checks = append(checks, schemaCheck{t.Name, "warning", "字段长度不足，长内容会写入失败：" + strings.Join(short, "、"), true})
		}
	}

	// fa_config.name 单独展示（迁移旧站最常见的问题）
	if tableExists(db, "fa_config") {
		if c, ok := tableColumns(db, "fa_config")["name"]; ok && c.CharLen != nil {
			if *c.CharLen >= 100 {
				checks = append(checks, schemaCheck{"fa_config.name", "ok", fmt.Sprintf("name 字段长度正常（varchar(%d)）", *c.CharLen), false})
			} else {
				checks = append(checks, schemaCheck{"fa_config.name", "warning", fmt.Sprintf("name 字段为 varchar(%d)，建议扩容为 varchar(100)", *c.CharLen), true})
			}
		}
		// 重复配置名：程序读取时取到哪条不确定，需人工处理
		var dups []struct {
			Name string `gorm:"column:name"`
			N    int    `gorm:"column:n"`
		}
		db.Raw("SELECT name, COUNT(*) AS n FROM fa_config GROUP BY name HAVING COUNT(*) > 1 ORDER BY name").Scan(&dups)
		if len(dups) > 0 {
			var parts []string
			for _, d := range dups {
				parts = append(parts, fmt.Sprintf("%s×%d", d.Name, d.N))
			}
			checks = append(checks, schemaCheck{"fa_config 重复项", "warning", "存在重复配置名，读取结果不确定，请在数据库中手动删除多余记录：" + strings.Join(parts, "、"), false})
		}
	}

	// 越狱源模块（GORM 模型）
	for _, mdl := range []interface{}{&model.JbRepo{}, &model.JbPackage{}} {
		mdl := mdl
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(mdl); err != nil {
			continue
		}
		table := stmt.Schema.Table
		fix := schemaFix{"同步表结构 " + table, func(db *gorm.DB) error { return db.AutoMigrate(mdl) }}
		if !tableExists(db, table) {
			checks = append(checks, schemaCheck{table, "missing", "表不存在，修复时自动创建", true})
			fixes = append(fixes, fix)
			continue
		}
		actual := tableColumns(db, table)
		var missing []string
		for _, name := range stmt.Schema.DBNames {
			if _, ok := actual[strings.ToLower(name)]; !ok {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			checks = append(checks, schemaCheck{table, "missing", "缺少字段：" + strings.Join(missing, "、"), true})
			fixes = append(fixes, fix)
		} else {
			checks = append(checks, schemaCheck{table, "ok", "表结构正常", false})
		}
	}
	return checks, fixes
}

// existingConfigNames 库中已有的配置名
func existingConfigNames(db *gorm.DB) map[string]bool {
	set := map[string]bool{}
	if !tableExists(db, "fa_config") {
		return set
	}
	var names []string
	db.Raw("SELECT name FROM fa_config").Scan(&names)
	for _, n := range names {
		set[n] = true
	}
	return set
}

// ScanDatabase 扫描缺失配置项与表结构
func ScanDatabase(c *gin.Context) {
	db := database.DB
	checks, fixes := inspectSchema(db)
	existing := existingConfigNames(db)

	missing := make([]standardConfig, 0)
	for _, cfg := range standardConfigs {
		if !existing[cfg.Name] {
			missing = append(missing, cfg)
		}
	}
	fixDescs := make([]string, 0, len(fixes))
	for _, f := range fixes {
		fixDescs = append(fixDescs, f.desc)
	}
	// 问题项排在前面
	rank := map[string]int{"missing": 0, "warning": 1, "ok": 2}
	sort.SliceStable(checks, func(i, j int) bool { return rank[checks[i].Status] < rank[checks[j].Status] })

	response.OK(c, gin.H{
		"summary": gin.H{
			"standard": len(standardConfigs),
			"existing": len(standardConfigs) - len(missing),
			"missing":  len(missing),
		},
		"schema":          checks,
		"schema_fixes":    fixDescs,
		"missing_configs": missing,
		"config_table_ok": tableExists(db, "fa_config"),
	})
}

type repairReq struct {
	Names     []string `json:"names"`
	FixSchema bool     `json:"fix_schema"`
}

// RepairDatabase 修复表结构并补齐缺失配置项（只插入缺失项，不覆盖已有值）
func RepairDatabase(c *gin.Context) {
	var req repairReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	db := database.DB
	done, failed := []string{}, []string{}

	if req.FixSchema {
		_, fixes := inspectSchema(db)
		for _, f := range fixes {
			if err := f.run(db); err != nil {
				failed = append(failed, f.desc+"："+err.Error())
			} else {
				done = append(done, f.desc)
			}
		}
	}

	inserted := 0
	if len(req.Names) > 0 {
		if !tableExists(db, "fa_config") {
			response.Fail(c, "fa_config 表不存在，请勾选「同时修复表结构」后重试")
			return
		}
		want := map[string]bool{}
		for _, n := range req.Names {
			want[n] = true
		}
		for _, cfg := range standardConfigs {
			if !want[cfg.Name] {
				continue
			}
			res := db.Exec(insertConfigIfMissingSQL, cfg.Name, cfg.Group, cfg.Title, cfg.Type, cfg.Value, cfg.Name)
			if res.Error != nil {
				failed = append(failed, "补充配置 "+cfg.Name+"："+res.Error.Error())
				continue
			}
			inserted += int(res.RowsAffected)
		}
	}

	msg := fmt.Sprintf("修复完成：补充 %d 个配置项，执行 %d 项结构修复", inserted, len(done))
	if len(failed) > 0 {
		msg += fmt.Sprintf("，%d 项失败", len(failed))
	}
	response.OKMsg(c, msg, gin.H{"inserted": inserted, "schema_done": done, "failed": failed})
}
