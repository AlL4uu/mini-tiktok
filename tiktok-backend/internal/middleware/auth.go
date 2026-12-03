package middleware

import (
	"errors"
	"log"
	"mini-tiktok/internal/pkg/jwt"
	"mini-tiktok/internal/pkg/response"
	"strings"

	"github.com/gin-gonic/gin"
)

const userIDKey = "user_id"

var (
	ErrMissingToken = errors.New("missing authorization")
	ErrBadScheme    = errors.New("invalid authorization scheme")
)

// CurrentUserID 取当前登录用户；ok=false 表示游客/未登录
func CurrentUserID(c *gin.Context) (uint64, bool) {
	v, exists := c.Get(string(userIDKey))
	if !exists {
		return 0, false
	}
	id, ok := v.(uint64)

	if !ok {
		return 0, false
	}
	return id, true
}

// AuthRequired 强鉴权：无票 / 坏票 / 过期一律 40101 + Abort
func AuthRequired(secret string) gin.HandlerFunc {
	if len(secret) < 32 {
		panic("middleware: jwt secret 未配置或长度不足 32 字节")
	}
	return func(c *gin.Context) {
		// 1. 从 Header 解析并校验 Token
		userID, err := userIDFromHeader(secret, c.GetHeader("Authorization"))
		if err != nil {
			log.Printf("auth required failed: %s %s ip=%s err=%v",
				c.Request.Method, c.Request.URL.Path, c.ClientIP(), err)
			unauthorized(c, err)
			return
		}
		// 2. 写入 user_id 并放行
		c.Set(userIDKey, userID)
		c.Next()
	}
}

// AuthOptional 弱鉴权：
//   - 未带 Authorization → 游客放行（不 Set）
//   - 带了但格式错 / 验签失败 / 过期 → 40101（便于前端清掉坏 Token）
//   - 合法 → Set user_id 后放行
func AuthOptional(secret string) gin.HandlerFunc {
	if len(secret) < 32 {
		panic("middleware: jwt secret 未配置或长度不足 32 字节")
	}
	return func(c *gin.Context) {
		userID, err := userIDFromHeader(secret, c.GetHeader("Authorization"))
		switch {
		case err == nil:
			c.Set(userIDKey, userID)
		case errors.Is(err, ErrMissingToken):
			// 游客
		default:
			log.Printf("auth optional failed: %s %s ip=%s err=%v",
				c.Request.Method, c.Request.URL.Path, c.ClientIP(), err)
			unauthorized(c, err)
			return
		}
		c.Next()
	}
}

// userIDFromHeader 从 Authorization 头解析并校验 Bearer Token，返回 user_id。
func userIDFromHeader(secret, authHeader string) (uint64, error) {
	// 1. 检查 Header 是否为空
	authHeader = strings.TrimSpace(authHeader)
	if authHeader == "" {
		return 0, ErrMissingToken
	}

	// 2. 拆分并校验 Bearer 方案
	scheme, token, ok := strings.Cut(authHeader, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return 0, ErrBadScheme
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, ErrMissingToken
	}
	// 超长当坏票，不能当 Missing：弱鉴权里 Missing 会当游客放行
	if len(token) > 4096 {
		return 0, ErrBadScheme
	}

	// 3. 解析 JWT 得到 user_id
	return jwt.ParseToken(secret, token)
}

// unauthorized 按错误类型返回 40101 并中止后续处理。
func unauthorized(c *gin.Context, err error) {
	msg := "未登录或身份已失效"
	if errors.Is(err, jwt.ErrExpiredToken) {
		msg = "登录已过期，请重新登录"
	}

	response.Fail(c, response.CodeUnauthorized, msg)
	c.Abort()
}
