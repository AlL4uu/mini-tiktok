package cache

import (
	"context"
	"encoding/json"
	"log"
	"mini-tiktok/internal/model"

	"github.com/redis/go-redis/v9"
)

// videoInfoLoader 缓存未命中时从数据源批量回源。
type videoInfoLoader func(ctx context.Context, ids []uint64) ([]*model.Video, error)

// VideoCache 视频静态元数据旁路缓存（计数留给 video:stats）。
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

// BatchGet 批量取视频静态信息：MGET → miss 回源 → 回填；Redis 故障整批降级 DB。
func (c *VideoCache) BatchGet(ctx context.Context, ids []uint64) (map[uint64]VideoInfoCache, error) {
	// 1. 去重；空列表直接返回
	ids = dedupIDs(ids)
	if len(ids) == 0 {
		return map[uint64]VideoInfoCache{}, nil
	}

	// 2. 拼 Redis Key，一次 MGET
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = videoInfoKey(id)
	}

	val, err := c.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		// Redis 故障：整批降级直查 DB
		log.Printf("mget video info faild: %v", err)
		return c.loadAsMap(ctx, ids)
	}

	// 3. 解析命中；NULL 占位跳过；类型/反序列化失败当 miss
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

	// 4. miss 回源 DB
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

	// 5. 回填 Redis（有值写 JSON，无值写 NULL 防穿透）
	c.fill(ctx, found, missing)
	return out, nil
}

// Del 写库后删缓存（投稿 / 改标题封面等）。
func (c *VideoCache) Del(ctx context.Context, id uint64) error {
	// 1. 非法 id 直接跳过
	if id == 0 {
		return nil
	}

	// 2. 删 video:info:{id}
	key := videoInfoKey(id)
	return c.rdb.Del(ctx, key).Err()
}

// fill Pipeline 回填：found 写 JSON+抖动 TTL；requested 中没有的写 NULL 短 TTL。
func (c *VideoCache) fill(ctx context.Context, found map[uint64]VideoInfoCache, ids []uint64) {
	if len(ids) == 0 {
		return
	}

	// 1. 按 requested 组装 Pipeline
	pipe := c.rdb.Pipeline()
	for _, id := range ids {
		key := videoInfoKey(id)
		v, ok := found[id]
		if !ok {
			// 防穿透：写字符串 "NULL"，短 TTL
			pipe.Set(ctx, key, nullMarker, defaultNullTTL)
			continue
		}

		b, err := json.Marshal(v)
		if err != nil {
			continue
		}

		pipe.Set(ctx, key, b, ttlWithJitter(defaultHitTTL, defaultJitter))
	}

	// 2. 一次打出；失败只打日志，不影响本次读结果
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("pipe exec is faild: %v", err)
	}
}

// loadAsMap Redis 不可用时整批走 loader，转成 map。
func (c *VideoCache) loadAsMap(ctx context.Context, ids []uint64) (map[uint64]VideoInfoCache, error) {
	// 1. 回源
	videos, err := c.loader(ctx, ids)
	if err != nil {
		return nil, err
	}

	// 2. 转成 VideoInfoCache map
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
