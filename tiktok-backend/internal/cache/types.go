package cache

type UserProfileCache struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

type VideoInfoCache struct {
	ID        uint64 `json:"id"`
	AuthorID  uint64 `json:"author_id"`
	PlayURL   string `json:"play_url"`
	CoverURL  string `json:"cover_url"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"` // 毫秒时间戳
}
