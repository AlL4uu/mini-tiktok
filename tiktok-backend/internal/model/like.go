package model

import "time"

// Like 点赞关系（物理删除；uk_user_video 防重复）。
type Like struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement"`
	UserID    uint64    `gorm:"not null"`
	VideoID   uint64    `gorm:"not null"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
}

// TableName 返回 likes 表名。
func (Like) TableName() string {
	return "likes"
}
