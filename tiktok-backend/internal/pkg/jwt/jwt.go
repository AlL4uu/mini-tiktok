package jwt

import (
	"errors"
	"fmt"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

var signingMethod = jwtv5.SigningMethodHS256

// Claims JWT 自定义载荷，携带用户 ID。
type Claims struct {
	UserID uint64 `json:"user_id"`
	jwtv5.RegisteredClaims
}

// GenerateToken 签发携带 user_id 的 HS256 JWT。
func GenerateToken(secret string, ttl time.Duration, userID uint64) (string, error) {
	// 1. 组装过期与签发时间声明
	now := time.Now()
	claims := &Claims{
		UserID: userID,
		RegisteredClaims: jwtv5.RegisteredClaims{
			// 过期时间
			ExpiresAt: jwtv5.NewNumericDate(now.Add(ttl)),
			// 签发时间
			IssuedAt: jwtv5.NewNumericDate(now),
		},
	}

	// 2. 用密钥签名并返回 Token 字符串
	t := jwtv5.NewWithClaims(signingMethod, claims)
	return t.SignedString([]byte(secret))
}

// ParseToken 解析并校验 Token，成功时返回用户 ID。
func ParseToken(secret, tokenStr string) (uint64, error) {
	// 1. 解析并强制校验签名算法
	token, err := jwtv5.ParseWithClaims(tokenStr, &Claims{}, func(t *jwtv5.Token) (any, error) {
		// 强制算法，防止 none / 算法切换攻击
		if t.Method != signingMethod {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		if errors.Is(err, jwtv5.ErrTokenExpired) {
			return 0, ErrExpiredToken
		}
		return 0, ErrInvalidToken
	}

	// 2. 取出 Claims 并校验 user_id
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.UserID == 0 {
		return 0, ErrInvalidToken
	}
	return claims.UserID, nil
}
