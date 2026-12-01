package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-source/internal/database"
	"go-source/internal/model"
	"go-source/internal/response"
	"go-source/internal/service"
)

type registerSystemdReq struct {
	ServiceName string `json:"serviceName"`
}

// configuredServiceName 读取后台配置的服务名（与 GO项目名称共用）
func configuredServiceName() string {
	if database.DB != nil {
		var cfg model.Config
		if err := database.DB.Where("name = ?", "go_project_name").First(&cfg).Error; err == nil {
			if v := strings.TrimSpace(cfg.Value); v != "" {
				return v
			}
		}
	}
	return service.DefaultServiceName
}

// InstallRegisterSystemd 安装向导中注册 systemd 服务（仅未安装时可用）
// 只写入并启用服务，安装完成后由 InstallRun 交给 systemd 接管
func InstallRegisterSystemd(c *gin.Context) {
	if IsInstalled() {
		response.Fail(c, "系统已安装，请在后台系统配置中注册服务")
		return
	}
	var req registerSystemdReq
	_ = c.ShouldBindJSON(&req)
	st, err := service.RegisterSystemd(req.ServiceName)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	response.OKMsg(c, "注册成功", st)
}

// GetSystemdStatus 后台查询 systemd 服务状态
func GetSystemdStatus(c *gin.Context) {
	name := strings.TrimSpace(c.Query("serviceName"))
	if name == "" {
		name = configuredServiceName()
	}
	response.OK(c, service.GetSystemdStatus(name))
}

// RegisterSystemd 后台注册 systemd 服务，成功后当前进程交由 systemd 托管
func RegisterSystemd(c *gin.Context) {
	var req registerSystemdReq
	_ = c.ShouldBindJSON(&req)
	name := strings.TrimSpace(req.ServiceName)
	if name == "" {
		name = configuredServiceName()
	}
	normalized, err := service.NormalizeServiceName(name)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	st, err := service.RegisterSystemd(normalized)
	if err != nil {
		response.Fail(c, err.Error())
		return
	}
	if database.DB != nil {
		database.DB.Model(&model.Config{}).Where("name = ?", "go_project_name").Update("value", normalized)
	}

	service.HandoverToSystemd(normalized, 1500*time.Millisecond)
	response.OKMsg(c, "注册成功，服务即将由 systemd 托管并重启", st)
}
