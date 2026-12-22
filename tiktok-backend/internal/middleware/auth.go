package middleware

import (
	"errors"
	"log"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/pkg/jwt"
	"mini-tiktok/internal/pkg/response"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	userIDKey = "user_id"
	jtiKey    = "jti"
)

var (
	ErrMissingToken = errors.New("missing authorization")
	ErrBadScheme    = errors.New("invalid authorization scheme")
	ErrRevokedToken = errors.New("token revoked")
)

// CurrentUserID 取当前登录用户；ok=false 表示游客/未登录。
func CurrentUserID(c *gin.Context) (uint64, bool) {
	v, exists := c.Get(userIDKey)
	if !exists {
		return 0, false
	}
	id, ok := v.(uint64)
	if !ok {
		return 0, false
	}
	return id, true
}

// CurrentJTI 取当前请求 JWT 的 jti（登出吊销用）。
func CurrentJTI(c *gin.Context) (string, bool) {
	v, exists := c.Get(jtiKey)
	if !exists {
		return "", false
	}
	jti, ok := v.(string)
	if !ok || jti == "" {
		return "", false
	}
	return jti, true
}

// AuthRequired 强鉴权：无票 / 坏票 / 过期 / 已吊销 → 40101。
func AuthRequired(secret string, sessions *cache.AuthSession) gin.HandlerFunc {
	if len(secret) < 32 {
		panic("middleware: jwt secret 未配置或长度不足 32 字节")
	}
	return func(c *gin.Context) {
		parsed, err := tokenFromHeader(c, secret, sessions)
		if err != nil {
			log.Printf("auth required failed: %s %s ip=%s err=%v",
				c.Request.Method, c.Request.URL.Path, c.ClientIP(), err)
			unauthorized(c, err)
			return
		}
		c.Set(userIDKey, parsed.UserID)
		c.Set(jtiKey, parsed.JTI)
		c.Next()
	}
}

// AuthOptional 弱鉴权：
//   - 未带 Authorization → 游客放行
//   - 坏票 / 过期 / 已吊销 → 40101
//   - 合法 → Set user_id / jti
func AuthOptional(secret string, sessions *cache.AuthSession) gin.HandlerFunc {
	if len(secret) < 32 {
		panic("middleware: jwt secret 未配置或长度不足 32 字节")
	}
	return func(c *gin.Context) {
		parsed, err := tokenFromHeader(c, secret, sessions)
		switch {
		case err == nil:
			c.Set(userIDKey, parsed.UserID)
			c.Set(jtiKey, parsed.JTI)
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

func tokenFromHeader(c *gin.Context, secret string, sessions *cache.AuthSession) (*jwt.Parsed, error) {
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	// 未带 Authorization 头：游客
	if authHeader == "" {
		return nil, ErrMissingToken
	}

	scheme, token, ok := strings.Cut(authHeader, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return nil, ErrBadScheme
	}
	token = strings.TrimSpace(token)
	// 未带 Token：游客
	if token == "" {
		return nil, ErrMissingToken
	}
	if len(token) > 4096 {
		return nil, ErrBadScheme
	}

	parsed, err := jwt.ParseToken(secret, token)
	if err != nil {
		return nil, err
	}

	// 验签通过后再查 Redis 会话白名单
	if sessions != nil {
		ok, err := sessions.Exists(c.Request.Context(), parsed.UserID, parsed.JTI)
		if err != nil {
			// Redis 故障：降级为仅信任 JWT（可用性优先），吊销会短暂失效
			log.Printf("auth session check degraded: %v", err)
		} else if !ok {
			return nil, ErrRevokedToken
		}
	}
	return parsed, nil
}

func unauthorized(c *gin.Context, err error) {
	msg := "未登录或身份已失效"
	switch {
	case errors.Is(err, jwt.ErrExpiredToken):
		msg = "登录已过期，请重新登录"
	case errors.Is(err, ErrRevokedToken):
		msg = "登录已失效，请重新登录"
	}

	response.Fail(c, response.CodeUnauthorized, msg)
	c.Abort()
}
