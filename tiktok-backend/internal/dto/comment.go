package dto

const (
	CommentActionCreate int8 = 1 // 发表评论
	CommentActionDelete int8 = 2 // 删除评论
)

// CommentActionReq POST /comment/action
// CommentText 发评必填；CommentID 删评必填（由 Service 按 ActionType 校验）
type CommentActionReq struct {
	VideoID     uint64 `json:"video_id" binding:"required"`
	ActionType  int8   `json:"action_type" binding:"required,oneof=1 2"`
	CommentText string `json:"comment_text"`
	CommentID   uint64 `json:"comment_id"`
}

// CommentUser 评论者精简信息（列表/回写不塞完整 User）
type CommentUser struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
}

// CommentItem 单条评论返回体。
type CommentItem struct {
	ID        uint64      `json:"id"`
	User      CommentUser `json:"user"`
	VideoID   uint64      `json:"video_id"`
	Content   string      `json:"content"`
	CreatedAt int64       `json:"created_at"` // 毫秒
}
