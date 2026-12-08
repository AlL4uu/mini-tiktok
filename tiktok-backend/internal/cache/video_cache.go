package cache

import (
	"context"
	"encoding/json"
	"log"
	"mini-tiktok/internal/model"

	"github.com/redis/go-redis/v9"
)

type videoInfoLoader func(ctx context.Context, ids []uint64) ([]*model.Video, error)

type VideoCache struct {
	rdb    *redis.Client
	loader videoInfoLoader
}

func NewVideoCache(rdb *redis.Client, loader videoInfoLoader) *VideoCache {
	return &VideoCache{
		rdb:    rdb,
		loader: loader,
	}
}

func (c *VideoCache) BatchGet(ctx context.Context, ids []uint64) (map[uint64]VideoInfoCache, error) {
	ids = dedupIDs(ids)
	if len(ids) == 0 {
		return map[uint64]VideoInfoCache{}, nil
	}

	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = videoInfoKey(id)
	}

	val, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		// 回源数据库
		log.Printf("mget video info faild: %v", err)
		return c.loadAsMap(ctx, ids)
	}

	out := make(map[uint64]VideoInfoCache, len(ids))
	missing := make([]uint64, 0, len(ids))
	for i, raw := range val {
		id := ids[i]
		val, ok := raw.(string)
		if !ok {
			missing = append(missing, id)
			continue
		}
		if val == nullMarker {
			continue
		}

		var p VideoInfoCache
		if err := json.Unmarshal([]byte(val), &p); err != nil {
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
	found := make(map[uint64]VideoInfoCache, len(missing))
	for _, v := range fromDB {
		p := videoInfoFromDB(v)
		found[v.ID] = p
		out[v.ID] = p
	}

	c.fill(ctx, found, missing)
	return out, nil
}

func (c *VideoCache) Del(ctx context.Context, id uint64) error {
	if id == 0 {
		return nil
	}

	key := videoInfoKey(id)
	return c.rdb.Del(ctx, key).Err()
}

func (c *VideoCache) fill(ctx context.Context, found map[uint64]VideoInfoCache, ids []uint64) {
	if len(ids) == 0 {
		return
	}

	pipe := c.rdb.Pipeline()
	for _, id := range ids {
		key := videoInfoKey(id)
		v, ok := found[id]
		if !ok {
			pipe.Set(ctx, key, nullMarker, defaultNullTTL)
			continue
		}

		b, err := json.Marshal(v)
		if err != nil {
			continue
		}

		pipe.Set(ctx, key, b, ttlWithJitter(defaultHitTTL, defaultJitter))
	}

	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("pipe exec is faild: %v", err)
	}
}

func (c *VideoCache) loadAsMap(ctx context.Context, ids []uint64) (map[uint64]VideoInfoCache, error) {
	videos, err := c.loader(ctx, ids)
	if err != nil {
		return nil, err
	}

	out := make(map[uint64]VideoInfoCache, len(videos))
	for _, v := range videos {
		out[v.ID] = videoInfoFromDB(v)
	}
	return out, nil
}

func videoInfoFromDB(v *model.Video) VideoInfoCache {
	return VideoInfoCache{
		ID:        v.ID,
		AuthorID:  v.AuthorID,
		PlayURL:   v.PlayURL,
		CoverURL:  v.CoverURL,
		Title:     v.Title,
		CreatedAt: v.CreatedAt.UnixMilli(),
	}
}
