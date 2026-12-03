package model

import (
	"time"

	"gorm.io/gorm"
)

// Comment 评论表模型（软删除）。
type Comment struct {
	ID        uint64         `gorm:"primaryKey;autoIncrement"`
	UserID    uint64         `gorm:"not null"`
	VideoID   uint64         `gorm:"not null"`
	Content   string         `gorm:"not null"`
	CreatedAt time.Time      `gorm:"autoCreateTime"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// TableName 返回 comments 表名。
func (Comment) TableName() string {
	return "comments"
}
