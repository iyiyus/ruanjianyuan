package handler

import (
	"crypto/md5"
	"database/sql"
	"fmt"
	"go-source/internal/response"
	"go-source/internal/service"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
)

const installLock = "install.lock"

func IsInstalled() bool {
	_, err := os.Stat(installLock)
	return err == nil
}

// InstallStatus 检查安装状态
func InstallStatus(c *gin.Context) {
	response.OK(c, gin.H{"installed": IsInstalled()})
}

// InstallCheckDB 测试数据库连接
func InstallCheckDB(c *gin.Context) {
	var req struct {
		Host     string `json:"host"`
		Port     string `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
		DBName   string `json:"dbName"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}
	if req.Port == "" {
		req.Port = "3306"
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		req.User, req.Password, req.Host, req.Port, req.DBName)
	db, err := sql.Open("mysql", dsn)
	if err != nil || db.Ping() != nil {
		response.Fail(c, "数据库连接失败")
		return
	}
	db.Close()
	response.OKMsg(c, "连接成功", nil)
}

// InstallRun 执行安装
func InstallRun(c *gin.Context) {
	if IsInstalled() {
		response.Fail(c, "系统已安装")
		return
	}

	var req struct {
		DBHost      string `json:"dbHost"`
		DBPort      string `json:"dbPort"`
		DBUser      string `json:"dbUser"`
		DBPassword  string `json:"dbPassword"`
		DBName      string `json:"dbName"`
		AppPort     string `json:"appPort"`
		AdminPath   string `json:"adminPath"`
		ProjectName string `json:"projectName"`
		SiteName    string `json:"siteName"`
		AdminUser   string `json:"adminUser"`
		AdminPwd    string `json:"adminPwd"`
		AdminEmail  string `json:"adminEmail"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, "参数错误")
		return
	}

	if req.DBHost == "" || req.DBUser == "" || req.DBName == "" {
		response.Fail(c, "请填写完整的数据库信息")
		return
	}
	if req.DBPort == "" {
		req.DBPort = "3306"
	}
	if req.AppPort == "" {
		req.AppPort = "1117"
	}
	if req.AdminPath == "" {
		req.AdminPath = "admin"
	}
	if req.ProjectName == "" {
		req.ProjectName = "go-source"
	}
	if req.SiteName == "" {
		req.SiteName = "iOS软件源管理系统"
	}
	if req.AdminUser == "" {
		req.AdminUser = "admin"
	}
	if req.AdminPwd == "" {
		req.AdminPwd = "123456"
	}
	req.AdminPath = strings.Trim(req.AdminPath, "/")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		req.DBUser, req.DBPassword, req.DBHost, req.DBPort, req.DBName)
	db, err := sql.Open("mysql", dsn)
	if err != nil || db.Ping() != nil {
		response.Fail(c, "数据库连接失败")
		return
	}
	defer db.Close()

	for _, t := range baseTableDDL {
		db.Exec(t.DDL)
	}

	now := time.Now().Unix()
	salt := "install"
	inner := fmt.Sprintf("%x", md5.Sum([]byte(req.AdminPwd)))
	pwdHash := fmt.Sprintf("%x", md5.Sum([]byte(inner+salt)))
	db.Exec(`INSERT IGNORE INTO fa_admin (username,nickname,password,salt,avatar,email,createtime,updatetime,status) VALUES (?,?,?,?,?,?,?,?,'normal')`,
		req.AdminUser, req.AdminUser, pwdHash, salt, "/uploads/avatar.png", req.AdminEmail, now, now)

	// 写入全部标准配置项（含云存储），已存在的不覆盖
	overrides := map[string]string{
		"name":            req.SiteName,
		"site_name":       req.SiteName,
		"go_project_name": req.ProjectName,
		"admin_path":      req.AdminPath,
	}
	for _, cfg := range standardConfigs {
		value := cfg.Value
		if v, ok := overrides[cfg.Name]; ok {
			value = v
		}
		db.Exec(insertConfigIfMissingSQL, cfg.Name, cfg.Group, cfg.Title, cfg.Type, value, cfg.Name)
	}

	envContent := fmt.Sprintf("DB_HOST=%s\nDB_PORT=%s\nDB_USER=%s\nDB_PASSWORD=%s\nDB_NAME=%s\nAPP_PORT=%s\nADMIN_PATH=%s\n",
		req.DBHost, req.DBPort, req.DBUser, req.DBPassword, req.DBName, req.AppPort, req.AdminPath)
	os.WriteFile(".env", []byte(envContent), 0644)
	os.WriteFile(installLock, []byte("installed at "+time.Now().Format("2006-01-02 15:04:05")), 0644)

	// 安装完成后自动重启：已注册 systemd 时交给 systemd 接管，否则尝试宝塔 / supervisor
	restartMode := "panel"
	if service.IsSystemdRegistered(req.ProjectName) {
		restartMode = "systemd"
		service.HandoverToSystemd(req.ProjectName, 2*time.Second)
	} else {
		go func() {
			time.Sleep(2 * time.Second)
			exec.Command("bt", "restart", req.ProjectName).Run()
			exec.Command("supervisorctl", "restart", req.ProjectName).Run()
		}()
	}

	response.OK(c, gin.H{
		"adminUser":   req.AdminUser,
		"adminPwd":    req.AdminPwd,
		"adminPath":   req.AdminPath,
		"appPort":     req.AppPort,
		"siteName":    req.SiteName,
		"restartMode": restartMode,
		"serviceName": req.ProjectName,
	})
}
