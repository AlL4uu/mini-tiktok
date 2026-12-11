package jwt

import (
	"errors"
	"fmt"
	"time"

	jwtv5 "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

var signingMethod = jwtv5.SigningMethodHS256

// Claims JWT 自定义载荷：user_id + 标准 jti（会话 ID）。
type Claims struct {
	UserID uint64 `json:"user_id"`
	jwtv5.RegisteredClaims
}

// Token 签发结果：字符串 + 会话校验所需字段。
type Token struct {
	Signed string
	UserID uint64
	JTI    string
	TTL    time.Duration
}

// Parsed 验签成功后的载荷摘要。
type Parsed struct {
	UserID uint64
	JTI    string
}

// GenerateToken 签发携带 user_id 与 jti 的 HS256 JWT。
func GenerateToken(secret string, ttl time.Duration, userID uint64) (*Token, error) {
	if userID == 0 {
		return nil, fmt.Errorf("invalid user id")
	}
	now := time.Now()
	jti := uuid.NewString()
	// 注册声明：
	claims := &Claims{
		UserID: userID,
		RegisteredClaims: jwtv5.RegisteredClaims{
			ID: jti,
			// 过期时间
			ExpiresAt: jwtv5.NewNumericDate(now.Add(ttl)),
			// 签发时间
			IssuedAt: jwtv5.NewNumericDate(now),
		},
	}

	// 创建新令牌：传入声明 + 签名方法
	t := jwtv5.NewWithClaims(signingMethod, claims)
	signed, err := t.SignedString([]byte(secret))
	if err != nil {
		return nil, err
	}
	return &Token{
		Signed: signed,
		UserID: userID,
		JTI:    jti,
		TTL:    ttl,
	}, nil
}

// ParseToken 解析并校验 Token，返回 user_id 与 jti。
func ParseToken(secret, tokenStr string) (*Parsed, error) {
	token, err := jwtv5.ParseWithClaims(tokenStr, &Claims{}, func(t *jwtv5.Token) (any, error) {
		if t.Method != signingMethod {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		if errors.Is(err, jwtv5.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.UserID == 0 || claims.ID == "" {
		return nil, ErrInvalidToken
	}
	return &Parsed{
		UserID: claims.UserID,
		JTI:    claims.ID,
	}, nil
}
