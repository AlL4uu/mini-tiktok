package dto

// SearchUsersResp 用户搜索分页结果。
type SearchUsersResp struct {
	UserList []UserInfoResp `json:"user_list"`
	HasMore  bool           `json:"has_more"`
}

// SearchVideosResp 视频搜索分页结果（title 可能含 <em> 高亮）。
type SearchVideosResp struct {
	VideoList []VideoItem `json:"video_list"`
	HasMore   bool        `json:"has_more"`
}
