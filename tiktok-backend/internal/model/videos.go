package model

import (
	"time"

	"gorm.io/gorm"
)

// Video 视频表模型。
type Video struct {
	ID            uint64         `gorm:"primaryKey;autoIncrement"`
	AuthorID      uint64         `gorm:"not null"`
	PlayURL       string         `gorm:"not null"`
	CoverURL      string         `gorm:"not null"`
	Title         string         `gorm:"not null"`
	FavoriteCount int64          `gorm:"default:0"`
	CommentCount  int64          `gorm:"default:0"`
	CreatedAt     time.Time      `gorm:"autoCreateTime"`
	UpdatedAt     time.Time      `gorm:"autoUpdateTime"`
	DeletedAt     gorm.DeletedAt `gorm:"index"`
}

// TableName 返回 videos 表名。
func (Video) TableName() string {
	return "videos"
}
