package dto

import "io"

// PublishReq 封装上传所需的纯数据与标准 io.Reader 流，彻底解耦 HTTP 层
type PublishReq struct {
	AuthorID         uint64
	Title            string
	VideoReader      io.Reader
	VideoSize        int64
	VideoContentType string
	CoverReader      io.Reader // 可为 nil（用户未传封面）
	CoverSize        int64
	CoverContentType string
}

// PublishResp 视频投稿成功后的返回体。
type PublishResp struct {
	VideoID  uint64 `json:"video_id"`
	PlayURL  string `json:"play_url"`
	CoverURL string `json:"cover_url"`
}

// VideoAuthor 与前端 Video.author / User 对齐（含计数；is_follow 为计算字段）
type VideoAuthor struct {
	ID             uint64 `json:"id"`
	Username       string `json:"username"`
	Avatar         string `json:"avatar"`
	FollowCount    int64  `json:"follow_count"`
	FollowerCount  int64  `json:"follower_count"`
	TotalFavorited int64  `json:"total_favorited"`
	IsFollow       bool   `json:"is_follow"`
}

// VideoItem 视频列表单项（含作者与互动计数）。
type VideoItem struct {
	ID            uint64      `json:"id"`
	Author        VideoAuthor `json:"author"`
	PlayURL       string      `json:"play_url"`
	CoverURL      string      `json:"cover_url"`
	Title         string      `json:"title"`
	FavoriteCount int64       `json:"favorite_count"`
	CommentCount  int64       `json:"comment_count"`
	IsFavorite    bool        `json:"is_favorite"`
	CreatedAt     int64       `json:"created_at"` // 毫秒时间戳
}

// FeedResp 热度 Feed 分页返回体。
// NextTime 为下一页 ZSET offset（无更多时为 0）；请求侧仍用 query latest_time 传入。
type FeedResp struct {
	NextTime  int64       `json:"next_time"`
	HasMore   bool        `json:"has_more"`
	VideoList []VideoItem `json:"video_list"`
}
