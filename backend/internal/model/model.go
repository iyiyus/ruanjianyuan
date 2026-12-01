package model

// Admin 管理员表
type Admin struct {
	ID           uint   `gorm:"primaryKey;column:id"`
	Username     string `gorm:"column:username"`
	Nickname     string `gorm:"column:nickname"`
	Password     string `gorm:"column:password"`
	Salt         string `gorm:"column:salt"`
	Avatar       string `gorm:"column:avatar"`
	Email        string `gorm:"column:email"`
	Loginfailure int    `gorm:"column:loginfailure"`
	Logintime    int64  `gorm:"column:logintime"`
	Loginip      string `gorm:"column:loginip"`
	Createtime   int64  `gorm:"column:createtime"`
	Updatetime   int64  `gorm:"column:updatetime"`
	Token        string `gorm:"column:token"`
	Status       string `gorm:"column:status"`
}

func (Admin) TableName() string { return "fa_admin" }

// Category App分类表
type Category struct {
	ID          uint   `gorm:"primaryKey;column:id" json:"id"`
	Pid         uint   `gorm:"column:pid" json:"pid"`
	Type        string `gorm:"column:type" json:"type"`
	Name        string `gorm:"column:name" json:"name"`
	Nickname    string `gorm:"column:nickname" json:"nickname"`
	Flag        string `gorm:"column:flag" json:"flag"`
	Image       string `gorm:"column:image" json:"image"`
	Keywords    string `gorm:"column:keywords" json:"keywords"`
	Description string `gorm:"column:description" json:"description"`
	Diyname     string `gorm:"column:diyname" json:"diyname"`
	Createtime  int64  `gorm:"column:createtime" json:"createtime"`
	Updatetime  int64  `gorm:"column:updatetime" json:"updatetime"`
	Weigh       int    `gorm:"column:weigh" json:"weigh"`
	Status      string `gorm:"column:status" json:"status"`
	Bt1a        string `gorm:"column:bt1a" json:"bt1a"` // 下载链接
	Bt1b        string `gorm:"column:bt1b" json:"bt1b"` // 颜色
	Bt2a        string `gorm:"column:bt2a" json:"bt2a"` // 文件大小
	Bt2b        string `gorm:"column:bt2b" json:"bt2b"` // 是否加锁
	Beizhu      string `gorm:"column:beizhu" json:"beizhu"`
	Flag2       string `gorm:"column:flag2" json:"flag2"`
	Cs          int    `gorm:"column:cs" json:"cs"`
	Cstime      *int64 `gorm:"column:cstime" json:"cstime"`
}

func (Category) TableName() string { return "fa_category" }

// Kami 卡密表
type Kami struct {
	ID         int    `gorm:"primaryKey;column:id" json:"id"`
	Kami       string `gorm:"column:kami" json:"kami"`
	Udid       string `gorm:"column:udid" json:"udid"`
	Jh         int    `gorm:"column:jh" json:"jh"`
	Addtime    int64  `gorm:"column:addtime" json:"addtime"`
	Usetime    int64  `gorm:"column:usetime" json:"usetime"`
	Endtime    int64  `gorm:"column:endtime" json:"endtime"`
	Kmyp       int    `gorm:"column:kmyp" json:"kmyp"` // 1=30天 2=90天 3=365天 4=自定义
	CustomDays int    `gorm:"column:custom_days" json:"custom_days"`
}

func (Kami) TableName() string { return "fa_kami" }

// Black 黑名单表
type Black struct {
	ID      int    `gorm:"primaryKey;column:id" json:"id"`
	Udid    string `gorm:"column:udid" json:"udid"`
	Reason  string `gorm:"column:reason" json:"reason"`
	Addtime int64  `gorm:"column:addtime" json:"addtime"`
	Usetime int64  `gorm:"column:usetime" json:"usetime"`
	Endtime int64  `gorm:"column:endtime" json:"endtime"`
}

func (Black) TableName() string { return "fa_black" }

// Monitor UDID监控表
type Monitor struct {
	ID       int    `gorm:"primaryKey;column:id" json:"id"`
	Udid     string `gorm:"column:udid" json:"udid"`
	Identity string `gorm:"column:identity" json:"identity"`
	Count    string `gorm:"column:count" json:"count"`
	Addtime  string `gorm:"column:addtime" json:"addtime"`
}

func (Monitor) TableName() string { return "fa_monitor" }

// Config 系统配置表
type Config struct {
	ID      uint   `gorm:"primaryKey;column:id" json:"id"`
	Name    string `gorm:"column:name" json:"name"`
	Group   string `gorm:"column:group" json:"group"`
	Title   string `gorm:"column:title" json:"title"`
	Tip     string `gorm:"column:tip" json:"tip"`
	Type    string `gorm:"column:type" json:"type"`
	Value   string `gorm:"column:value" json:"value"`
	Content string `gorm:"column:content" json:"content"`
	Rule    string `gorm:"column:rule" json:"rule"`
	Extend  string `gorm:"column:extend" json:"extend"`
}

func (Config) TableName() string { return "fa_config" }

// JbRepo 越狱源（APT 仓库）
type JbRepo struct {
	ID            uint   `gorm:"primaryKey;column:id" json:"id"`
	Name          string `gorm:"column:name;size:100" json:"name"`            // 源名称（Release: Label）
	Slug          string `gorm:"column:slug;size:64;uniqueIndex" json:"slug"` // URL 路径：/jb/<slug>/
	Description   string `gorm:"column:description;type:text" json:"description"`
	Maintainer    string `gorm:"column:maintainer;size:100" json:"maintainer"` // 维护者（Release: Origin）
	Author        string `gorm:"column:author;size:100" json:"author"`
	Icon          string `gorm:"column:icon;size:500" json:"icon"`     // 源图标（CydiaIcon.png / repo.json icon）
	Banner        string `gorm:"column:banner;size:500" json:"banner"` // Sileo 横幅
	TintColor     string `gorm:"column:tint_color;size:32" json:"tint_color"`
	Homepage      string `gorm:"column:homepage;size:500" json:"homepage"`
	Suite         string `gorm:"column:suite;size:64" json:"suite"`
	Codename      string `gorm:"column:codename;size:64" json:"codename"`
	Architectures string `gorm:"column:architectures;size:200" json:"architectures"`
	Components    string `gorm:"column:components;size:64" json:"components"`
	Version       string `gorm:"column:version;size:32" json:"version"`
	Enabled       int    `gorm:"column:enabled;default:1" json:"enabled"` // 1 启用 0 停用
	Weigh         int    `gorm:"column:weigh;default:0" json:"weigh"`
	PkgCount      int    `gorm:"column:pkg_count;default:0" json:"pkg_count"`
	BuildTime     int64  `gorm:"column:build_time;default:0" json:"build_time"`
	Createtime    int64  `gorm:"column:createtime;default:0" json:"createtime"`
	Updatetime    int64  `gorm:"column:updatetime;default:0" json:"updatetime"`
}

func (JbRepo) TableName() string { return "fa_jb_repo" }

// JbPackage 越狱源中的 deb 包（一个版本一条记录）
type JbPackage struct {
	ID             uint   `gorm:"primaryKey;column:id" json:"id"`
	RepoID         uint   `gorm:"column:repo_id;index" json:"repo_id"`
	Package        string `gorm:"column:package;size:200;index" json:"package"` // Bundle identifier
	Name           string `gorm:"column:name;size:200" json:"name"`             // 显示名称（Name:）
	Version        string `gorm:"column:version;size:64" json:"version"`
	Architecture   string `gorm:"column:architecture;size:64" json:"architecture"`
	Section        string `gorm:"column:section;size:64" json:"section"`
	Maintainer     string `gorm:"column:maintainer;size:200" json:"maintainer"`
	Author         string `gorm:"column:author;size:200" json:"author"`
	Depends        string `gorm:"column:depends;size:500" json:"depends"`
	Conflicts      string `gorm:"column:conflicts;size:500" json:"conflicts"`
	Provides       string `gorm:"column:provides;size:500" json:"provides"`
	Replaces       string `gorm:"column:replaces;size:500" json:"replaces"`
	Description    string `gorm:"column:description;type:text" json:"description"`
	Depiction      string `gorm:"column:depiction;size:500" json:"depiction"`
	SileoDepiction string `gorm:"column:sileo_depiction;size:500" json:"sileo_depiction"`
	Tag            string `gorm:"column:tag;size:200" json:"tag"`
	Icon           string `gorm:"column:icon;size:500" json:"icon"`
	Banner         string `gorm:"column:banner;size:500" json:"banner"` // Sileo 精选横幅图片
	Homepage       string `gorm:"column:homepage;size:500" json:"homepage"`
	Filename       string `gorm:"column:filename;size:300" json:"filename"` // 相对源根：./debs/xxx.deb
	Size           int64  `gorm:"column:size;default:0" json:"size"`
	InstalledSize  int64  `gorm:"column:installed_size;default:0" json:"installed_size"`
	MD5            string `gorm:"column:md5;size:32" json:"md5"`
	SHA1           string `gorm:"column:sha1;size:40" json:"sha1"`
	SHA256         string `gorm:"column:sha256;size:64" json:"sha256"`
	Status         string `gorm:"column:status;size:20;default:'active'" json:"status"` // active / hidden
	Featured       int    `gorm:"column:featured;default:0" json:"featured"`            // 0 普通 1 Sileo 精选
	Weigh          int    `gorm:"column:weigh;default:0" json:"weigh"`
	Createtime     int64  `gorm:"column:createtime;default:0" json:"createtime"`
	Updatetime     int64  `gorm:"column:updatetime;default:0" json:"updatetime"`
}

func (JbPackage) TableName() string { return "fa_jb_package" }

// AdminLog 管理员日志
type AdminLog struct {
	ID         uint   `gorm:"primaryKey;column:id" json:"id"`
	AdminID    uint   `gorm:"column:admin_id" json:"admin_id"`
	Username   string `gorm:"column:username" json:"username"`
	URL        string `gorm:"column:url" json:"url"`
	Title      string `gorm:"column:title" json:"title"`
	Content    string `gorm:"column:content" json:"content"`
	IP         string `gorm:"column:ip" json:"ip"`
	Useragent  string `gorm:"column:useragent" json:"useragent"`
	Createtime int64  `gorm:"column:createtime" json:"createtime"`
}

func (AdminLog) TableName() string { return "fa_admin_log" }
