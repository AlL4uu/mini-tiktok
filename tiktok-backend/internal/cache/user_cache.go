package cache

import (
	"context"
	"encoding/json"
	"log"
	"mini-tiktok/internal/model"

	"github.com/redis/go-redis/v9"
)

// UserProfileLoader 缓存未命中时批量回源。
type UserProfileLoader func(ctx context.Context, ids []uint64) ([]*model.User, error)

// UserCache 用户静态资料旁路缓存。
type UserCache struct {
	rdb    *redis.Client
	loader UserProfileLoader
}

func NewUserCache(rdb *redis.Client, loader UserProfileLoader) *UserCache {
	return &UserCache{
		rdb:    rdb,
		loader: loader,
	}
}

// BatchGet：MGET → miss 回源 → 回填；Redis 故障整批降级 DB。
func (c *UserCache) BatchGet(ctx context.Context, ids []uint64) (map[uint64]UserProfileCache, error) {
	ids = dedupIDs(ids)
	if len(ids) == 0 {
		return map[uint64]UserProfileCache{}, nil
	}

	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = userInfoKey(id)
	}

	vals, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		log.Printf("user cache mget degraded: %v", err)
		return c.loadAsMap(ctx, ids)
	}

	out := make(map[uint64]UserProfileCache, len(ids))
	missing := make([]uint64, 0, len(ids))
	for i, raw := range vals {
		id := ids[i]
		s, ok := raw.(string)
		if !ok {
			missing = append(missing, id)
			continue
		}
		if s == nullMarker {
			continue
		}
		var p UserProfileCache
		if err := json.Unmarshal([]byte(s), &p); err != nil {
			missing = append(missing, id)
			continue
		}
		out[id] = p
	}

	if len(missing) == 0 {
		return out, nil
	}

	fromDB, err := c.loader(ctx, missing)
	if err != nil {
		return nil, err
	}

	found := make(map[uint64]UserProfileCache, len(fromDB))
	for _, u := range fromDB {
		p := profileFromUser(u)
		out[u.ID] = p
		found[u.ID] = p
	}

	c.fill(ctx, found, missing)
	return out, nil
}

// Delete 写库后删缓存。
func (c *UserCache) Delete(ctx context.Context, userID uint64) error {
	if userID == 0 {
		return nil
	}
	return c.rdb.Del(ctx, userInfoKey(userID)).Err()
}

func (c *UserCache) fill(ctx context.Context, found map[uint64]UserProfileCache, requested []uint64) {
	if len(requested) == 0 {
		return
	}

	pipe := c.rdb.Pipeline()
	for _, id := range requested {
		key := userInfoKey(id)
		p, ok := found[id]
		if !ok {
			// 防穿透：必须写字符串 "NULL"，不能写空结构体
			pipe.Set(ctx, key, nullMarker, defaultNullTTL)
			continue
		}
		b, err := json.Marshal(p)
		if err != nil {
			continue
		}
		pipe.Set(ctx, key, b, ttlWithJitter(defaultHitTTL, defaultJitter))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("user cache fill ignored: %v", err)
	}
}

func (c *UserCache) loadAsMap(ctx context.Context, ids []uint64) (map[uint64]UserProfileCache, error) {
	users, err := c.loader(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]UserProfileCache, len(users))
	for _, u := range users {
		out[u.ID] = profileFromUser(u)
	}
	return out, nil
}

func profileFromUser(u *model.User) UserProfileCache {
	return UserProfileCache{
		ID:       u.ID,
		Username: u.Username,
		Avatar:   u.Avatar,
	}
}
