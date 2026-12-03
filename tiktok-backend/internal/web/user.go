package web

import (
	"errors"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/middleware"
	"mini-tiktok/internal/pkg/response"
	"mini-tiktok/internal/service"
	"strconv"

	"github.com/gin-gonic/gin"
)

// 确保 UserHandler 上实现了 handler 接口
var _ RouteRegistrar = (*UserHandler)(nil)

// UserHandler 用户相关 HTTP 处理器。
type UserHandler struct {
	svc service.UserService
}

func NewUserHandler(svc service.UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

// RegisterRoutes 注册用户公开与弱鉴权路由（optionalAuth 由 main 注入）。
func (h *UserHandler) RegisterRoutes(g *RouteGroups) {
	// 公开接口
	g.Public.POST("/user/register", h.Register)
	g.Public.POST("/user/login", h.Login)

	// 弱鉴权接口
	g.Optional.GET("/user/info", h.UserInfo)
}

// Register 处理用户注册请求。
func (h *UserHandler) Register(ctx *gin.Context) {
	// 1. 绑定并校验请求体
	var req dto.RegisterReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "用户名(3-32位)或密码(6-32位)格式不正确")
		return
	}

	// 2. 调用服务完成注册
	resp, err := h.svc.RegisterUser(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, service.ErrUserExists) {
			response.Fail(ctx, response.CodeUserExists, "用户名已存在")
			return
		}
		if errors.Is(err, service.ErrUserAndPwdRequired) {
			response.Fail(ctx, response.CodeInvalidParam, "用户名和密码不能为空")
			return
		}
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}

	// 3. 返回注册结果
	response.OK(ctx, resp)
}

// Login 处理用户登录请求。
func (h *UserHandler) Login(ctx *gin.Context) {
	// 1. 绑定并校验请求体
	var req dto.LoginReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "用户名或密码格式不正确")
		return
	}

	// 2. 调用服务完成登录
	resp, err := h.svc.LoginUser(ctx.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, service.ErrUserAndPwdRequired) {
			response.Fail(ctx, response.CodeInvalidParam, "用户名和密码不能为空")
			return
		}
		if errors.Is(err, service.ErrAuthFailed) {
			response.Fail(ctx, response.CodeAuthFailed, "用户名或密码错误")
			return
		}
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}

	// 3. 返回登录结果
	response.OK(ctx, resp)
}

// UserInfo 查询用户资料（可查自己或指定 user_id）。
func (h *UserHandler) UserInfo(ctx *gin.Context) {
	viewerID, loggedIn := middleware.CurrentUserID(ctx)

	// 契约：Query user_id；不传 = 查自己（必须已登录）
	userIDQuery := ctx.Query("user_id")
	var targetID uint64

	// 1. 解析目标用户 ID
	if userIDQuery == "" {
		if !loggedIn {
			response.Fail(ctx, response.CodeUnauthorized, "未登录或 Token 无效/过期")
			return
		}
		targetID = viewerID
	} else {
		id, err := strconv.ParseUint(userIDQuery, 10, 64)
		if err != nil || id == 0 {
			response.Fail(ctx, response.CodeInvalidParam, "user_id 格式不正确")
			return
		}
		targetID = id
	}

	// 2. 查询用户信息
	resp, err := h.svc.GetUserInfo(ctx.Request.Context(), targetID, viewerID)
	if err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			response.Fail(ctx, response.CodeNotFound, "用户不存在")
			return
		}
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}

	// 3. 返回用户资料
	response.OK(ctx, resp)
}
