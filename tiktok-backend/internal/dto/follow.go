package dto

const (
	RelationActionFollow   int8 = 1 // 关注
	RelationActionUnfollow int8 = 2 // 取关
)

// RelationActionReq POST /relation/action
type RelationActionReq struct {
	ToUserID   uint64 `json:"to_user_id" binding:"required"`
	ActionType int8   `json:"action_type" binding:"required,oneof=1 2"`
}
