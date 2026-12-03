package model

import "time"

// Follow 关注关系（物理删除；uk_user_to_user 防重复）。
type Follow struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement"`
	UserID    uint64    `gorm:"not null"` // 关注者
	ToUserID  uint64    `gorm:"not null"` // 被关注者
	CreatedAt time.Time `gorm:"autoCreateTime"`
}

// TableName 返回 follows 表名。
func (Follow) TableName() string {
	return "follows"
}
