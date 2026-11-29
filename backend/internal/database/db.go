package database

import (
	"log"

	"go-source/config"
	"go-source/internal/model"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func Init(cfg *config.Config) error {
	db, err := gorm.Open(mysql.Open(cfg.DB.DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return err
	}
	DB = db

	// 越狱源模块表结构自动迁移（老站点升级时无需重新安装）
	if err := db.AutoMigrate(&model.JbRepo{}, &model.JbPackage{}); err != nil {
		log.Printf("[DB] 越狱源表结构迁移失败: %v", err)
	}
	return nil
}
