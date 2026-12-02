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

var _ RouteRegistrar = (*FavoriteHandler)(nil)

// FavoriteHandler 点赞相关 HTTP 处理器。
type FavoriteHandler struct {
	svc service.FavoriteService
}

func NewFavoriteHandler(svc service.FavoriteService) *FavoriteHandler {
	return &FavoriteHandler{svc: svc}
}

// RegisterRoutes 注册点赞操作与喜欢列表路由。
func (h *FavoriteHandler) RegisterRoutes(g *RouteGroups) {
	g.Required.POST("/favorite/action", h.Action) // 强鉴权：点赞 / 取消点赞
	g.Optional.GET("/favorite/list", h.List)      // 弱鉴权：游客可刷；登录态留给 is_favorite
}

// Action 处理点赞或取消点赞。
func (h *FavoriteHandler) Action(ctx *gin.Context) {
	// 1. 确认已登录
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "请先登录")
		return
	}

	// 2. 绑定并校验请求体
	var req dto.FavoriteReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "video_id 与 action_type(1赞/2取消) 必填且合法")
		return
	}

	// 3. 调用服务执行点赞/取消
	if err := h.svc.FavoriteAction(ctx.Request.Context(), userID, &req); err != nil {
		if errors.Is(err, service.ErrVideoNotFound) {
			response.Fail(ctx, response.CodeNotFound, "视频不存在")
			return
		}
		response.Fail(ctx, response.CodeServerError, "操作失败，请稍后重试")
		return
	}

	response.OK(ctx, gin.H{})
}

// List 获取指定用户的喜欢视频列表。
func (h *FavoriteHandler) List(ctx *gin.Context) {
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

	// 2. 取观看者并查询喜欢列表
	viewerID, _ := middleware.CurrentUserID(ctx)
	list, err := h.svc.FavoriteList(ctx.Request.Context(), targetID, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取喜欢列表失败，请稍后重试")
		return
	}

	// 3. 返回喜欢列表
	response.OK(ctx, gin.H{"video_list": list})
}
