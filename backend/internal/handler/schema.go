package handler

// ==================== 数据库标准结构（安装与数据库修复共用） ====================

// baseTableDDL 基础表结构
var baseTableDDL = []struct {
	Name string
	DDL  string
}{
	{"fa_admin", "CREATE TABLE IF NOT EXISTS `fa_admin` (`id` int(10) unsigned NOT NULL AUTO_INCREMENT,`username` varchar(20) NOT NULL DEFAULT '',`nickname` varchar(50) NOT NULL DEFAULT '',`password` varchar(32) NOT NULL DEFAULT '',`salt` varchar(30) NOT NULL DEFAULT '',`avatar` varchar(255) NOT NULL DEFAULT '',`email` varchar(100) NOT NULL DEFAULT '',`loginfailure` tinyint(1) unsigned NOT NULL DEFAULT '0',`logintime` int(10) DEFAULT NULL,`loginip` varchar(50) DEFAULT NULL,`createtime` int(10) DEFAULT NULL,`updatetime` int(10) DEFAULT NULL,`token` varchar(59) NOT NULL DEFAULT '',`status` varchar(30) NOT NULL DEFAULT 'normal',PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
	{"fa_category", "CREATE TABLE IF NOT EXISTS `fa_category` (`id` int(10) unsigned NOT NULL AUTO_INCREMENT,`pid` int(10) unsigned NOT NULL DEFAULT '0',`type` varchar(30) NOT NULL DEFAULT '',`name` varchar(100) NOT NULL DEFAULT '',`nickname` varchar(50) NOT NULL DEFAULT '',`flag` varchar(255) NOT NULL DEFAULT '',`image` varchar(500) NOT NULL DEFAULT '',`keywords` varchar(255) NOT NULL DEFAULT '',`description` varchar(255) NOT NULL DEFAULT '',`diyname` varchar(30) NOT NULL DEFAULT '',`createtime` int(10) DEFAULT NULL,`updatetime` int(10) DEFAULT NULL,`weigh` int(10) NOT NULL DEFAULT '0',`status` varchar(30) NOT NULL DEFAULT '',`bt1a` varchar(500) DEFAULT NULL,`bt1b` varchar(255) DEFAULT '018084',`bt2a` varchar(255) DEFAULT NULL,`bt2b` varchar(255) DEFAULT NULL,`beizhu` varchar(256) DEFAULT NULL,`flag2` varchar(255) DEFAULT NULL,`cs` int(11) DEFAULT '0',`cstime` int(11) DEFAULT NULL,PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
	{"fa_kami", "CREATE TABLE IF NOT EXISTS `fa_kami` (`id` int(11) NOT NULL AUTO_INCREMENT,`kami` varchar(128) NOT NULL,`udid` varchar(128) DEFAULT NULL,`jh` int(1) NOT NULL DEFAULT '0',`addtime` int(11) NOT NULL DEFAULT '0',`usetime` int(11) NOT NULL DEFAULT '0',`endtime` int(11) NOT NULL DEFAULT '0',`kmyp` int(9) NOT NULL DEFAULT '1',`custom_days` int(11) NOT NULL DEFAULT '0',PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
	{"fa_black", "CREATE TABLE IF NOT EXISTS `fa_black` (`id` int(11) NOT NULL AUTO_INCREMENT,`udid` varchar(128) DEFAULT NULL,`reason` varchar(255) NOT NULL DEFAULT '',`addtime` int(11) NOT NULL DEFAULT '0',`usetime` int(11) NOT NULL DEFAULT '0',`endtime` int(11) NOT NULL DEFAULT '0',PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
	{"fa_monitor", "CREATE TABLE IF NOT EXISTS `fa_monitor` (`id` int(11) NOT NULL AUTO_INCREMENT,`udid` varchar(255) NOT NULL,`identity` varchar(255) NOT NULL,`count` varchar(255) NOT NULL DEFAULT '0',`addtime` varchar(255) NOT NULL DEFAULT '0',PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
	{"fa_config", "CREATE TABLE IF NOT EXISTS `fa_config` (`id` int(10) unsigned NOT NULL AUTO_INCREMENT,`name` varchar(100) NOT NULL DEFAULT '',`group` varchar(30) NOT NULL DEFAULT '',`title` varchar(100) NOT NULL DEFAULT '',`tip` varchar(100) NOT NULL DEFAULT '',`type` varchar(30) NOT NULL DEFAULT '',`value` text NOT NULL,`content` text NOT NULL,`rule` varchar(100) NOT NULL DEFAULT '',`extend` varchar(255) NOT NULL DEFAULT '',PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"},
}

// standardConfig 标准配置项
type standardConfig struct {
	Name  string `json:"name"`
	Group string `json:"group"`
	Title string `json:"title"`
	Type  string `json:"type"`
	Value string `json:"value"` // 默认值
}

// standardConfigs 程序读取或后台保存会用到的全部配置项。
// 后台保存配置走 UPDATE ... WHERE name=?，缺行时会静默失败，所以这里的项必须齐全
var standardConfigs = []standardConfig{
	// 软件源
	{"name", "basic", "站点名称", "string", "iOS软件源管理系统"},
	{"message", "basic", "公告内容", "text", "欢迎使用本软件源"},
	{"identifier", "basic", "源识别标符", "string", ""},
	{"sourceURL", "basic", "软件来源", "string", ""},
	{"sourceicon", "basic", "源图标", "string", ""},
	{"payURL", "basic", "解锁发卡地址", "string", ""},
	{"unlockURL", "basic", "解锁接口地址", "string", ""},
	{"opencry", "basic", "软件源加密", "switch", "0"},
	{"openblack", "basic", "自动拉黑添加者", "switch", "0"},
	{"openblack2", "basic", "自动拉黑破解者", "switch", "0"},
	// 网站
	{"site_name", "basic", "网站名称", "string", "iOS软件源管理系统"},
	{"site_logo", "basic", "网站LOGO", "string", ""},
	{"go_project_name", "basic", "GO项目名称", "string", "go-source"},
	{"admin_path", "basic", "后台路径", "string", "admin"},
	// 存储
	{"storage_driver", "storage", "存储驱动", "string", "local"},
	{"qiniu_access_key", "storage", "七牛 AccessKey", "string", ""},
	{"qiniu_secret_key", "storage", "七牛 SecretKey", "string", ""},
	{"qiniu_bucket", "storage", "七牛 Bucket", "string", ""},
	{"qiniu_domain", "storage", "七牛访问域名", "string", ""},
	{"qiniu_zone", "storage", "七牛存储区域", "string", "z0"},
	{"tencent_secret_id", "storage", "腾讯云 SecretId", "string", ""},
	{"tencent_secret_key", "storage", "腾讯云 SecretKey", "string", ""},
	{"tencent_bucket", "storage", "腾讯云 Bucket", "string", ""},
	{"tencent_region", "storage", "腾讯云 Region", "string", ""},
	{"tencent_domain", "storage", "腾讯云自定义域名", "string", ""},
	{"aliyun_access_key", "storage", "阿里云 AccessKey", "string", ""},
	{"aliyun_secret_key", "storage", "阿里云 SecretKey", "string", ""},
	{"aliyun_bucket", "storage", "阿里云 Bucket", "string", ""},
	{"aliyun_endpoint", "storage", "阿里云 Endpoint", "string", ""},
	{"aliyun_domain", "storage", "阿里云自定义域名", "string", ""},
	{"webdav_url", "storage", "WebDAV 地址", "string", ""},
	{"webdav_username", "storage", "WebDAV 用户名", "string", ""},
	{"webdav_password", "storage", "WebDAV 密码", "string", ""},
	{"webdav_domain", "storage", "WebDAV 访问域名", "string", ""},
}

// insertConfigIfMissingSQL 配置不存在时才插入（fa_config.name 没有唯一索引，INSERT IGNORE 无效）
// value/content 为 text NOT NULL，必须显式给值。参数：name, group, title, type, value, name
const insertConfigIfMissingSQL = "INSERT INTO fa_config (name,`group`,title,tip,type,value,content,rule,extend) " +
	"SELECT ?,?,?,'',?,?,'','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM fa_config WHERE name = ?)"
