package model

import (
	"time"

	"gorm.io/gorm"
)

// User 用户表模型。
type User struct {
	ID             uint64         `gorm:"primaryKey"`
	Username       string         `gorm:"unique;not null"`
	PasswordHash   string         `gorm:"not null"`
	Avatar         string         `gorm:"not null"`
	FollowCount    int64          `gorm:"default:0"`
	FollowerCount  int64          `gorm:"default:0"`
	TotalFavorited int64          `gorm:"default:0"`
	CreatedAt      time.Time      `gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `gorm:"index"`
}

// TableName 返回 users 表名。
func (User) TableName() string {
	return "users"
}
