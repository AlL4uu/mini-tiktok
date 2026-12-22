package web

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/response"
	"mini-tiktok/internal/search"
	"mini-tiktok/internal/service"

	"github.com/gin-gonic/gin"
)

const maxSearchKeywordLen = 64

var _ RouteRegistrar = (*SearchHandler)(nil)

// SearchHandler 搜索相关 HTTP 处理器。
type SearchHandler struct {
	svc service.SearchService
}

func NewSearchHandler(svc service.SearchService) *SearchHandler {
	return &SearchHandler{svc: svc}
}

func (h *SearchHandler) RegisterRoutes(g *RouteGroups) {
	// 弱鉴权：游客可搜；登录态留给 is_follow / is_favorite
	g.Optional.GET("/search/user", h.SearchUsers)
	g.Optional.GET("/search/video", h.SearchVideos)
}

// SearchUsers GET /api/v1/search/user?keyword=&page=&size=
func (h *SearchHandler) SearchUsers(ctx *gin.Context) {
	keyword, page, size, ok := parseSearchQuery(ctx)
	if !ok {
		return
	}
	viewerID, _ := middleware.CurrentUserID(ctx)
	resp, err := h.svc.SearchUsers(ctx.Request.Context(), keyword, page, size, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}
	response.OK(ctx, resp)
}

// SearchVideos GET /api/v1/search/video?keyword=&page=&size=
func (h *SearchHandler) SearchVideos(ctx *gin.Context) {
	keyword, page, size, ok := parseSearchQuery(ctx)
	if !ok {
		return
	}
	viewerID, _ := middleware.CurrentUserID(ctx)
	resp, err := h.svc.SearchVideos(ctx.Request.Context(), keyword, page, size, viewerID)
	if err != nil {
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}
	response.OK(ctx, resp)
}

func parseSearchQuery(ctx *gin.Context) (keyword string, page, size int, ok bool) {
	keyword = strings.TrimSpace(ctx.Query("keyword"))
	if utf8.RuneCountInString(keyword) > maxSearchKeywordLen {
		response.Fail(ctx, response.CodeInvalidParam, "关键词过长")
		return "", 0, 0, false
	}

	page = 1
	if raw := strings.TrimSpace(ctx.Query("page")); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 {
			response.Fail(ctx, response.CodeInvalidParam, "page 格式不正确")
			return "", 0, 0, false
		}
		page = p
	}

	size = search.DefaultSize
	if raw := strings.TrimSpace(ctx.Query("size")); raw != "" {
		s, err := strconv.Atoi(raw)
		if err != nil || s < 1 {
			response.Fail(ctx, response.CodeInvalidParam, "size 格式不正确")
			return "", 0, 0, false
		}
		size = search.ClampSize(s)
	}
	return keyword, page, size, true
}
