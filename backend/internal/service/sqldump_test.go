package service

import "testing"

// phpMyAdmin 风格：带列清单、多行 VALUES、转义字符、注释
const phpMyAdminDump = "-- phpMyAdmin SQL Dump\n" +
	"/*!40101 SET NAMES utf8mb4 */;\n" +
	"CREATE TABLE `fa_config` (\n  `id` int(10) unsigned NOT NULL AUTO_INCREMENT,\n  `name` varchar(30) NOT NULL DEFAULT '',\n  `value` text NOT NULL,\n  PRIMARY KEY (`id`)\n) ENGINE=InnoDB;\n" +
	"INSERT INTO `fa_config` (`id`, `name`, `value`) VALUES\n" +
	"(1, 'name', '逸雨源'),\n" +
	"(2, 'message', 'it\\'s ok; 分号也不拆\\n第二行'),\n" +
	"(3, 'opencry', NULL);\n" +
	"# 井号注释\n" +
	"INSERT INTO `fa_admin` (`id`, `username`) VALUES (1, 'admin');\n"

// mysqldump 风格：INSERT 不带列清单，靠 CREATE TABLE 识别字段；” 转义
const mysqldumpDump = "DROP TABLE IF EXISTS `fa_kami`;\n" +
	"CREATE TABLE `fa_kami` (\n  `id` int(11) NOT NULL AUTO_INCREMENT,\n  `kami` varchar(128) NOT NULL,\n  `udid` varchar(128) DEFAULT NULL,\n  `kmyp` int(9) NOT NULL DEFAULT '1',\n  PRIMARY KEY (`id`),\n  KEY `kami` (`kami`)\n) ENGINE=InnoDB;\n" +
	"LOCK TABLES `fa_kami` WRITE;\n" +
	"INSERT INTO `fa_kami` VALUES (1,'AAAA',NULL,1),(2,'B''B','udid-1',4);\n" +
	"UNLOCK TABLES;\n" +
	"INSERT INTO `old_category` (`id`,`name`,`bt1a`) VALUES (5,_utf8mb4'App (测试)','https://x/a.ipa');\n"

func TestParseSQLDumpPhpMyAdmin(t *testing.T) {
	tables, seen := ParseSQLDump(phpMyAdminDump, func(n string) bool { return n == "fa_config" })
	cfg := tables["fa_config"]
	if cfg == nil || cfg.RowNum != 3 {
		t.Fatalf("fa_config 行数异常: %+v", cfg)
	}
	if v := cfg.Rows[1]["value"]; v != "it's ok; 分号也不拆\n第二行" {
		t.Errorf("转义解析错误: %q", v)
	}
	if cfg.Rows[2]["value"] != nil {
		t.Errorf("NULL 应解析为 nil: %v", cfg.Rows[2]["value"])
	}
	if cfg.Rows[0]["name"] != "name" || cfg.Rows[0]["value"] != "逸雨源" {
		t.Errorf("首行异常: %v", cfg.Rows[0])
	}
	if seen["fa_admin"] != 1 || tables["fa_admin"] != nil {
		t.Errorf("未选择的表只计数不保留: seen=%v", seen)
	}
}

func TestParseSQLDumpMysqldump(t *testing.T) {
	tables, _ := ParseSQLDump(mysqldumpDump, func(string) bool { return true })
	k := tables["fa_kami"]
	if k == nil || k.RowNum != 2 {
		t.Fatalf("fa_kami 行数异常: %+v", k)
	}
	if k.Rows[1]["kami"] != "B'B" || k.Rows[1]["udid"] != "udid-1" || k.Rows[1]["kmyp"] != "4" {
		t.Errorf("无列清单 INSERT 解析错误: %v", k.Rows[1])
	}
	if k.Rows[0]["udid"] != nil {
		t.Errorf("NULL 应为 nil: %v", k.Rows[0]["udid"])
	}
	c := tables["old_category"]
	if c == nil || c.Rows[0]["name"] != "App (测试)" || c.Rows[0]["bt1a"] != "https://x/a.ipa" {
		t.Errorf("字符集前缀字符串解析错误: %+v", c)
	}
}

func TestParseCreateTableColumns(t *testing.T) {
	_, cols, ok := ParseCreateTable("CREATE TABLE IF NOT EXISTS `t` (`id` int NOT NULL,`price` decimal(10,2) DEFAULT '0.00',`note` varchar(20) DEFAULT 'a,b',PRIMARY KEY (`id`),UNIQUE KEY `u` (`note`))")
	if !ok || len(cols) != 3 || cols[1].Name != "price" || cols[1].Def != "decimal(10,2) DEFAULT '0.00'" || cols[2].Def != "varchar(20) DEFAULT 'a,b'" {
		t.Errorf("列解析错误: %+v", cols)
	}
}
