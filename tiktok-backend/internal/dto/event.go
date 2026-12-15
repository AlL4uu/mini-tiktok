package dto

// 互动事件类型（Kafka value 里的 event_type）。
const (
	EventTypeLike    = "like"
	EventTypeUnlike  = "unlike"
	EventTypeComment = "comment"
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
