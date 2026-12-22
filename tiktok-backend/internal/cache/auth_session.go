package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// AuthSession Redis 登录会话白名单：签发时写入，鉴权时校验，登出时删除。
// 允许多端同时在线（同一 user 多个 jti）；吊销只影响当前 jti。
type AuthSession struct {
	rdb *redis.Client
}

func NewAuthSession(rdb *redis.Client) *AuthSession {
	if rdb == nil {
		return nil
	}
	return &AuthSession{rdb: rdb}
}

// Create 登录/注册成功后登记会话，TTL 与 JWT 一致。
func (s *AuthSession) Create(ctx context.Context, userID uint64, jti string, ttl time.Duration) error {
	if s == nil || userID == 0 || jti == "" || ttl <= 0 {
		return fmt.Errorf("invalid auth session create")
	}
	return s.rdb.Set(ctx, authSessionKey(userID, jti), "1", ttl).Err()
}

// Exists 会话是否仍有效。Redis 故障返回 error，由调用方决定降级策略。
func (s *AuthSession) Exists(ctx context.Context, userID uint64, jti string) (bool, error) {
	if s == nil || userID == 0 || jti == "" {
		return false, nil
	}
	n, err := s.rdb.Exists(ctx, authSessionKey(userID, jti)).Result()
	if err != nil {
		return false, fmt.Errorf("auth session exists: %w", err)
	}
	return n > 0, nil
}

// Revoke 登出：删除当前 jti 对应会话。
func (s *AuthSession) Revoke(ctx context.Context, userID uint64, jti string) error {
	if s == nil || userID == 0 || jti == "" {
		return nil
	}
	return s.rdb.Del(ctx, authSessionKey(userID, jti)).Err()
}

// RevokeAll 改密等场景：吊销该用户全部会话（踢全端）。
func (s *AuthSession) RevokeAll(ctx context.Context, userID uint64) error {
	if s == nil || userID == 0 {
		return nil
	}

	pattern := authSessionPattern(userID)
	var cursor uint64
	for {
		keys, next, err := s.rdb.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("auth session scan: %w", err)
		}
		if len(keys) > 0 {
			if err := s.rdb.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("auth session revoke all: %w", err)
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	return nil
}
