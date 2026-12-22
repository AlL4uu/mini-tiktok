package dto

// 互动事件类型（Kafka value 里的 event_type）。
const (
	EventTypeLike    = "like"
	EventTypeUnlike  = "unlike"
	EventTypeComment = "comment"
)

// 搜索索引同步（Kafka value 里的 doc_type / op）。
const (
	SearchDocUser  = "user"
	SearchDocVideo = "video"
	SearchOpUpsert = "upsert"
)

// InteractionEvent 写路径投递到 Kafka、由消费者异步处理的互动事件。
type InteractionEvent struct {
	EventID   string `json:"event_id"`   // uuid，消费者 SetNX 幂等去重
	EventType string `json:"event_type"` // like | unlike | comment
	UserID    uint64 `json:"user_id"`
	VideoID   uint64 `json:"video_id"`
	AuthorID  uint64 `json:"author_id"`
	Timestamp int64  `json:"timestamp"` // 毫秒
}

// SearchSyncEvent 注册/投稿/换头像后异步 Upsert ES 的搜索同步事件。
type SearchSyncEvent struct {
	EventID        string `json:"event_id"`
	DocType        string `json:"doc_type"` // user | video
	Op             string `json:"op"`       // upsert
	UserID         uint64 `json:"user_id,omitempty"`
	Username       string `json:"username,omitempty"`
	Avatar         string `json:"avatar,omitempty"`
	VideoID        uint64 `json:"video_id,omitempty"`
	Title          string `json:"title,omitempty"`
	AuthorID       uint64 `json:"author_id,omitempty"`
	AuthorUsername string `json:"author_username,omitempty"`
	Timestamp      int64  `json:"timestamp"`
}
