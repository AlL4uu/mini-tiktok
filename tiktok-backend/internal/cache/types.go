package cache

// UserProfileCache 仅缓存用户低频静态资料（不含关注数等动态计数）。
type UserProfileCache struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

// VideoInfoCache 仅缓存视频静态元数据（不含点赞/评论计数）。
type VideoInfoCache struct {
	ID        uint64 `json:"id"`
	AuthorID  uint64 `json:"author_id"`
	PlayURL   string `json:"play_url"`
	CoverURL  string `json:"cover_url"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"` // 毫秒时间戳
}

// VideoStats 互动计数（Redis Hash video:stats:{id} 的读模型）。
type VideoStats struct {
	FavoriteCount int64
	CommentCount  int64
}
