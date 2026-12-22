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

const maxAvatarUploadSize = 2 << 20 // 2MB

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
	// 强鉴权：登出 / 改密（改密踢全端）/ 换头像
	g.Required.POST("/user/logout", h.Logout)
	g.Required.POST("/user/password", h.ChangePassword)
	g.Required.POST("/user/avatar", h.UpdateAvatar)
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

// Logout 吊销当前 Token 对应的 Redis 会话。
func (h *UserHandler) Logout(ctx *gin.Context) {
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "未登录或 Token 无效/过期")
		return
	}
	jti, ok := middleware.CurrentJTI(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "未登录或 Token 无效/过期")
		return
	}

	if err := h.svc.LogoutUser(ctx.Request.Context(), userID, jti); err != nil {
		response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		return
	}
	response.OK(ctx, nil)
}

// ChangePassword 修改密码并踢全端（所有旧 Token 立即失效）。
func (h *UserHandler) ChangePassword(ctx *gin.Context) {
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "未登录或 Token 无效/过期")
		return
	}

	var req dto.ChangePasswordReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "旧密码/新密码格式不正确(6-32位)")
		return
	}

	if err := h.svc.ChangePassword(ctx.Request.Context(), userID, &req); err != nil {
		switch {
		case errors.Is(err, service.ErrWrongOldPassword):
			response.Fail(ctx, response.CodeAuthFailed, "旧密码错误")
		case errors.Is(err, service.ErrSamePassword):
			response.Fail(ctx, response.CodeInvalidParam, "新密码不能与旧密码相同")
		case errors.Is(err, service.ErrUserAndPwdRequired):
			response.Fail(ctx, response.CodeInvalidParam, "旧密码和新密码不能为空")
		case errors.Is(err, service.ErrUserNotFound):
			response.Fail(ctx, response.CodeNotFound, "用户不存在")
		default:
			response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		}
		return
	}
	response.OK(ctx, nil)
}

// UpdateAvatar 上传并更新当前用户头像（JPG/PNG，≤2MB）。
func (h *UserHandler) UpdateAvatar(ctx *gin.Context) {
	userID, ok := middleware.CurrentUserID(ctx)
	if !ok {
		response.Fail(ctx, response.CodeUnauthorized, "未登录或 Token 无效/过期")
		return
	}

	fileHeader, err := ctx.FormFile("avatar")
	if err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "请上传头像文件")
		return
	}
	if fileHeader.Size <= 0 || fileHeader.Size > maxAvatarUploadSize {
		response.Fail(ctx, response.CodeInvalidParam, "头像须为 JPG/PNG 且不超过 2MB")
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		response.Fail(ctx, response.CodeInvalidParam, "头像文件打开失败")
		return
	}
	defer f.Close()

	req := &dto.UpdateAvatarReq{
		Reader:      f,
		Size:        fileHeader.Size,
		ContentType: fileHeader.Header.Get("Content-Type"),
		Filename:    fileHeader.Filename,
	}
	resp, err := h.svc.UpdateAvatar(ctx.Request.Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidAvatar):
			response.Fail(ctx, response.CodeInvalidParam, "头像须为 JPG/PNG 且不超过 2MB")
		case errors.Is(err, service.ErrUserNotFound):
			response.Fail(ctx, response.CodeNotFound, "用户不存在")
		default:
			response.Fail(ctx, response.CodeServerError, "系统繁忙，请稍后再试")
		}
		return
	}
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
