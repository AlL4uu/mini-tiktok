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

var _ RouteRegistrar = (*CommentHandler)(nil)

// CommentHandler 评论相关 HTTP 处理器。
type CommentHandler struct {
	svc service.CommentService
}

func NewCommentHandler(svc service.CommentService) *CommentHandler {
	return &CommentHandler{svc: svc}
}

// RegisterRoutes 注册评论操作与评论列表路由。
func (h *CommentHandler) RegisterRoutes(g *RouteGroups) {
	g.Required.POST("/comment/action", h.Action) // 强鉴权：发评 / 删评
	g.Public.GET("/comment/list", h.List)        // 公开：按视频拉评论
}

// Action 处理发表或删除评论。
func (h *CommentHandler) Action(ctx *gin.Context) {
	// 1. 确认已登录
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "请先登录")
		return
	}

	// 2. 绑定并校验请求体
	var req dto.CommentActionReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "video_id 与 action_type(1发/2删) 必填且合法")
		return
	}

	// 3. 调用服务执行发评/删评
	item, err := h.svc.CommentAction(ctx.Request.Context(), userID, &req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrVideoNotFound):
			response.Fail(ctx, response.CodeNotFound, "视频不存在")
		case errors.Is(err, service.ErrCommentNotFound):
			response.Fail(ctx, response.CodeNotFound, "评论不存在或无权删除")
		case errors.Is(err, service.ErrCommentTextInvalid):
			response.Fail(ctx, response.CodeInvalidParam, "评论内容须为 1~500 字")
		case errors.Is(err, service.ErrCommentIDRequired):
			response.Fail(ctx, response.CodeInvalidParam, "删除评论须传 comment_id")
		default:
			response.Fail(ctx, response.CodeServerError, "操作失败，请稍后重试")
		}
		return
	}

	// 4. 删评为空对象，发评回写评论体
	if item == nil {
		response.OK(ctx, gin.H{})
		return
	}
	response.OK(ctx, gin.H{"comment": item})
}

// List 按视频 ID 拉取评论列表。
func (h *CommentHandler) List(ctx *gin.Context) {
	// 1. 解析 video_id
	raw := strings.TrimSpace(ctx.Query("video_id"))
	if raw == "" {
		response.Fail(ctx, response.CodeInvalidParam, "video_id 不能为空")
		return
	}
	videoID, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || videoID == 0 {
		response.Fail(ctx, response.CodeInvalidParam, "video_id 格式不正确")
		return
	}

	// 2. 查询评论列表
	list, err := h.svc.CommentList(ctx.Request.Context(), videoID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取评论失败，请稍后重试")
		return
	}

	// 3. 返回评论列表
	response.OK(ctx, gin.H{"comment_list": list})
}
