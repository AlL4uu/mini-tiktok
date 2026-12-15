package database

import (
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	MaxIdleConns    = 10
	MaxOpenConns    = 100
	ConnMaxLifetime = 1 * time.Hour
)

// InitMySQL 按 DSN 初始化 GORM MySQL 连接并配置连接池。
func InitMySQL(dsn string) (*gorm.DB, error) {
	// 1. 打开 GORM 连接
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		// 开发阶段开启 Info 级别日志，方便在终端直接看到生成的 SQL 排查问题
		Logger: logger.Default.LogMode(logger.Info),
		// 把驱动层错误（如 MySQL 1062）翻译成 gorm.ErrDuplicatedKey，便于 errors.Is
		TranslateError: true,
	})
	if err != nil {
		return nil, fmt.Errorf("gorm open mysql failed: %w", err)
	}

	// 2. 取出底层 sql.DB 并配置连接池
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB failed: %w", err)
	}

	sqlDB.SetMaxIdleConns(MaxIdleConns)
	sqlDB.SetMaxOpenConns(MaxOpenConns)
	sqlDB.SetConnMaxLifetime(ConnMaxLifetime)

	// 3. Ping 校验账号密码与库名
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("mysql ping failed: %w", err)
	}
	return db, nil
}

// Close 关闭底层 sql.DB 连接池。
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
