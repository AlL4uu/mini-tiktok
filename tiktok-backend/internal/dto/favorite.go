package dto

const (
	FavoriteActionLike   int8 = 1 // 点赞
	FavoriteActionUnlike int8 = 2 // 取消点赞
)

// FavoriteReq POST /favorite/action
type FavoriteReq struct {
	VideoID    uint64 `json:"video_id" binding:"required"`
	ActionType int8   `json:"action_type" binding:"required,oneof=1 2"`
}
