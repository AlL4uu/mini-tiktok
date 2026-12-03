package web

import (
	"errors"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/response"
	"mini-tiktok/internal/service"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

var _ RouteRegistrar = (*RelationHandler)(nil)

// RelationHandler 关注关系相关 HTTP 处理器。
type RelationHandler struct {
	svc service.RelationService
}

func NewRelationHandler(svc service.RelationService) *RelationHandler {
	return &RelationHandler{svc: svc}
}

// RegisterRoutes 注册关注、关注列表与粉丝列表路由。
func (h *RelationHandler) RegisterRoutes(g *RouteGroups) {
	g.Required.POST("/relation/action", h.Action)
	g.Optional.GET("/relation/follow/list", h.FollowList)
	g.Optional.GET("/relation/follower/list", h.FollowerList)
}

// Action 处理关注或取消关注。
func (h *RelationHandler) Action(ctx *gin.Context) {
	// 1. 确认已登录
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "请先登录")
		return
	}

	// 2. 绑定并校验请求体
	var req dto.RelationActionReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "to_user_id 与 action_type(1关/2取关) 必填且合法")
		return
	}

	// 3. 调用服务执行关注/取关
	if err := h.svc.RelationAction(ctx.Request.Context(), userID, &req); err != nil {
		switch {
		case errors.Is(err, service.ErrSelfFollow):
			response.Fail(ctx, response.CodeInvalidParam, "不能关注自己")
		case errors.Is(err, service.ErrUserNotFound):
			response.Fail(ctx, response.CodeNotFound, "用户不存在")
		default:
			response.Fail(ctx, response.CodeServerError, "操作失败，请稍后重试")
		}
		return
	}
	response.OK(ctx, gin.H{})
}

// FollowList 获取指定用户的关注列表。
func (h *RelationHandler) FollowList(ctx *gin.Context) {
	h.list(ctx, true)
}

// FollowerList 获取指定用户的粉丝列表。
func (h *RelationHandler) FollowerList(ctx *gin.Context) {
	h.list(ctx, false)
}

// list 按 following 标志拉取关注或粉丝列表。
func (h *RelationHandler) list(ctx *gin.Context, following bool) {
	// 1. 解析目标 user_id
	raw := strings.TrimSpace(ctx.Query("user_id"))
	if raw == "" {
		response.Fail(ctx, response.CodeInvalidParam, "user_id 不能为空")
		return
	}
	targetID, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || targetID == 0 {
		response.Fail(ctx, response.CodeInvalidParam, "user_id 格式不正确")
		return
	}

	// 2. 按类型查询关注或粉丝列表
	viewerID, _ := middleware.CurrentUserID(ctx)
	var list []dto.UserInfoResp
	if following {
		list, err = h.svc.FollowList(ctx.Request.Context(), targetID, viewerID)
	} else {
		list, err = h.svc.FollowerList(ctx.Request.Context(), targetID, viewerID)
	}
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取列表失败，请稍后重试")
		return
	}

	// 3. 返回用户列表
	response.OK(ctx, gin.H{"user_list": list})
}
