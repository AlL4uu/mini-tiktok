package dto

import "io"

// RegisterReq 用户注册请求体。
type RegisterReq struct {
	Username string `json:"username" binding:"required,min=3,max=32"`
	Password string `json:"password" binding:"required,min=6,max=32"`
}

// LoginReq 用户登录请求体。
type LoginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// ChangePasswordReq 修改密码请求体（成功后踢全端，需重新登录）。
type ChangePasswordReq struct {
	OldPassword string `json:"old_password" binding:"required,min=6,max=32"`
	NewPassword string `json:"new_password" binding:"required,min=6,max=32"`
}

// AuthResp 注册和登录共用这一个返回结构（契约里都是 user_id + token）
type AuthResp struct {
	UserID uint64 `json:"user_id"`
	Token  string `json:"token"`
}

// UserInfoResp 用户资料返回体（含关注关系计算字段）。
type UserInfoResp struct {
	ID             uint64 `json:"id"` // 契约与前端 User.id 对齐（不是 users 表外另一列）
	Username       string `json:"username"`
	Avatar         string `json:"avatar"`
	FollowCount    int64  `json:"follow_count"`
	FollowerCount  int64  `json:"follower_count"`
	TotalFavorited int64  `json:"total_favorited"`
	IsFollow       bool   `json:"is_follow"` // 计算字段：viewer 是否已关注该用户
}

// UpdateAvatarReq 更新头像请求（multipart 文件流，由 handler 组装）。
type UpdateAvatarReq struct {
	Reader      io.Reader `json:"-"`
	Size        int64     `json:"size"`
	ContentType string    `json:"content_type"`
	Filename    string    `json:"filename"`
}

// UpdateAvatarResp 更新头像成功后的返回体。
type UpdateAvatarResp struct {
	AvatarURL string `json:"avatar_url"`
}
