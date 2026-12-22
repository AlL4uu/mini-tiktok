package web

import (
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/response"
	"mini-tiktok/internal/service"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	maxTitleLength = 140
	maxVideoSize   = 1024 * 1024 * 50 // 50MB （50 << 20）
)

// 确保 VideoHandler 上实现了 handler 接口
var _ RouteRegistrar = (*VideoHandler)(nil)

// VideoHandler 视频相关 HTTP 处理器。
type VideoHandler struct {
	svc service.VideoService
}

func NewVideoHandler(svc service.VideoService) *VideoHandler {
	return &VideoHandler{
		svc: svc,
	}
}

// RegisterRoutes 注册视频 Feed、投稿列表与投稿路由。
func (h *VideoHandler) RegisterRoutes(g *RouteGroups) {
	g.Optional.GET("/feed", h.Feed)                // 弱鉴权：游客可刷；登录态留给 is_favorite / is_follow
	g.Optional.GET("/publish/list", h.PublishList) // 弱鉴权：游客可刷；登录态留给 is_favorite / is_follow

	g.Required.POST("/publish/action", h.Publish) // 强鉴权：必须登录才能投稿
	g.Required.GET("/feed/follow", h.FollowFeed)  // 强鉴权：关注信息流
}

// Publish 处理视频投稿上传。
func (h *VideoHandler) Publish(ctx *gin.Context) {
	// 1. 确认已登录并取作者 ID
	authorID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "请先登录")
		return
	}

	// 2. 检查标题
	title := strings.TrimSpace(ctx.PostForm("title"))
	if title == "" {
		response.Fail(ctx, response.CodeInvalidParam, "标题不能为空")
		return
	}
	if utf8.RuneCountInString(title) > maxTitleLength {
		response.Fail(ctx, response.CodeInvalidParam, "标题长度不能超过140个字符")
		return
	}

	// 3. 检查并打开视频文件
	videoHandler, err := ctx.FormFile("video")
	if err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "视频文件上传失败")
		return
	}

	if videoHandler.Size == 0 || videoHandler.Size > maxVideoSize {
		response.Fail(ctx, response.CodeInvalidParam, "视频文件大小必须在0-50MB之间")
		return
	}

	videoFile, err := videoHandler.Open()
	if err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "视频文件打开失败")
		return
	}
	defer videoFile.Close()

	req := dto.PublishReq{
		AuthorID:         authorID,
		Title:            title,
		VideoReader:      videoFile,
		VideoSize:        videoHandler.Size,
		VideoContentType: videoHandler.Header.Get("Content-Type"),
	}

	// 4. 交给 Service 编排上传与落库
	resp, err := h.svc.PublishVideo(ctx.Request.Context(), req)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "视频发布失败，请稍后重试")
		return
	}

	response.OK(ctx, resp)
}

// PublishList 获取指定用户的已发布视频列表。
func (h *VideoHandler) PublishList(ctx *gin.Context) {
	// 1. 解析作者 user_id
	authorID := strings.TrimSpace(ctx.Query("user_id"))
	if authorID == "" {
		response.Fail(ctx, response.CodeInvalidParam, "user_id 不能为空")
		return
	}
	id, err := strconv.ParseUint(authorID, 10, 64)
	if err != nil || id == 0 {
		response.Fail(ctx, response.CodeInvalidParam, "user_id 格式不正确")
		return
	}

	// 2. 取观看者 ID（游客可为 0）并查列表
	viewerID, _ := middleware.CurrentUserID(ctx)
	resp, err := h.svc.PublishList(ctx.Request.Context(), id, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取视频列表失败，请稍后重试")
		return
	}

	// 3. 返回视频列表
	response.OK(ctx, gin.H{
		"video_list": resp,
	})
}

// Feed 按热度榜拉取视频推荐流；latest_time 表示 ZSET offset（首页省略或 0）。
func (h *VideoHandler) Feed(ctx *gin.Context) {
	viewerID, _ := middleware.CurrentUserID(ctx)

	// 1. 解析可选 offset 游标（查询参数名仍为 latest_time，与前端约定一致）
	var latestTime int64
	if raw := strings.TrimSpace(ctx.Query("latest_time")); raw != "" {
		t, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || t < 0 {
			response.Fail(ctx, response.CodeInvalidParam, "latest_time 格式不正确")
			return
		}
		latestTime = t
	}

	// 2. 调用服务拉取 Feed
	resp, err := h.svc.Feed(ctx.Request.Context(), latestTime, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取视频列表失败，请稍后重试")
		return
	}

	// 3. 返回 Feed 结果
	response.OK(ctx, resp)
}

// FollowFeed 关注信息流；latest_time 为上一页末条 created_at 毫秒（首页省略或 0）。
func (h *VideoHandler) FollowFeed(ctx *gin.Context) {
	viewerID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "请先登录")
		return
	}

	var latestTime int64
	if raw := strings.TrimSpace(ctx.Query("latest_time")); raw != "" {
		t, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || t < 0 {
			response.Fail(ctx, response.CodeInvalidParam, "latest_time 格式不正确")
			return
		}
		latestTime = t
	}

	resp, err := h.svc.FollowFeed(ctx.Request.Context(), latestTime, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "获取关注视频失败，请稍后重试")
		return
	}
	response.OK(ctx, resp)
}
