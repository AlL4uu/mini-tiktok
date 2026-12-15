package cache

import (
	"context"
	"fmt"
	"mini-tiktok/internal/model"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	statsFieldFavorite = "favorite_count"
	statsFieldComment  = "comment_count"

	// likeOrUnlikeScript：SADD/SREM + 计数 + 空占位闭环 + TTL，同脚本原子执行。
	// KEYS[1]=likes set，KEYS[2]=stats hash
	// ARGV[1]=userID，ARGV[2]=actionType(1/2)，ARGV[3]=hitTTL秒，ARGV[4]=emptyTTL秒
	// 返回 1=状态变更，0=幂等无变更。
	likeOrUnlikeScript = `
local action = ARGV[2]
local hitTTL = tonumber(ARGV[3])
local emptyTTL = tonumber(ARGV[4])

if action == '1' then
  local added = redis.call('SADD', KEYS[1], ARGV[1])
  if added == 1 then
    redis.call('SREM', KEYS[1], '0')
    redis.call('HINCRBY', KEYS[2], 'favorite_count', 1)
    redis.call('EXPIRE', KEYS[1], hitTTL)
    redis.call('EXPIRE', KEYS[2], hitTTL)
    return 1
  end
  return 0
end

if action == '2' then
  local removed = redis.call('SREM', KEYS[1], ARGV[1])
  if removed == 1 then
    local cur = redis.call('HGET', KEYS[2], 'favorite_count')
    if cur and tonumber(cur) > 0 then
      redis.call('HINCRBY', KEYS[2], 'favorite_count', -1)
    end
    if redis.call('SCARD', KEYS[1]) == 0 then
      redis.call('SADD', KEYS[1], '0')
      redis.call('EXPIRE', KEYS[1], emptyTTL)
      redis.call('EXPIRE', KEYS[2], emptyTTL)
    else
      redis.call('EXPIRE', KEYS[1], hitTTL)
      redis.call('EXPIRE', KEYS[2], hitTTL)
    end
    return 1
  end
  return 0
end
return redis.error_reply('invalid action_type')
`
)

// InteractionWarmLoader 冷视频预热回源：返回该视频全部点赞 user_id 与评论数。
type InteractionWarmLoader func(ctx context.Context, videoID uint64) (userIDs []uint64, commentCount int64, err error)

func NewInteractionWarmLoader(
	listLikedUserIDs func(ctx context.Context, videoID uint64) ([]uint64, error),
	getVideo func(ctx context.Context, id uint64) (*model.Video, error),
) InteractionWarmLoader {
	return func(ctx context.Context, videoID uint64) ([]uint64, int64, error) {
		// 1. 从 likes 表拉全量点赞用户
		userIDs, err := listLikedUserIDs(ctx, videoID)
		if err != nil {
			return nil, 0, err
		}
		// 2. 取视频行，只要 comment_count 校准 stats
		v, err := getVideo(ctx, videoID)
		if err != nil {
			return nil, 0, err
		}
		return userIDs, v.CommentCount, nil
	}
}

// InteractionCache Redis 互动主存储（点赞 Set + 计数 Hash）。
type InteractionCache struct {
	rdb    *redis.Client
	loader InteractionWarmLoader
	script *redis.Script
	sf     singleflight.Group
}

func NewInteractionCache(rdb *redis.Client, loader InteractionWarmLoader) *InteractionCache {
	return &InteractionCache{
		rdb:    rdb,
		loader: loader,
		script: redis.NewScript(likeOrUnlikeScript),
	}
}

// ======================================== 读：Feed / 列表调用 ========================================

// BatchIsLiked 批量判断观众是否已赞指定视频。
func (c *InteractionCache) BatchIsLiked(ctx context.Context, userID uint64, videoIDs []uint64) (map[uint64]bool, error) {
	out := make(map[uint64]bool, len(videoIDs))
	videoIDs = dedupIDs(videoIDs)
	if userID == 0 || len(videoIDs) == 0 {
		return out, nil
	}

	// 1. 先保证每个视频的 likes Set 已在 Redis
	if err := c.ensureManyLikedLoaded(ctx, videoIDs); err != nil {
		return out, err
	}

	// 2. Pipeline 批量 SISMEMBER
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.BoolCmd, len(videoIDs))
	uid := strconv.FormatUint(userID, 10)
	for i, id := range videoIDs {
		cmds[i] = pipe.SIsMember(ctx, videoLikedSetKey(id), uid)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return out, err
	}

	// 3. 拼出已赞 map
	for i, id := range videoIDs {
		ok, err := cmds[i].Result()
		if err != nil {
			return out, err
		}
		if ok {
			out[id] = true
		}
	}
	return out, nil
}

// BatchGetStats 批量读取视频互动计数（点赞数 / 评论数）。
func (c *InteractionCache) BatchGetStats(ctx context.Context, videoIDs []uint64) (map[uint64]VideoStats, error) {
	videoIDs = dedupIDs(videoIDs)
	out := make(map[uint64]VideoStats, len(videoIDs))
	if len(videoIDs) == 0 {
		return out, nil
	}

	// 1. 预热 likes/stats（冷视频顺带校准 Hash）
	if err := c.ensureManyLikedLoaded(ctx, videoIDs); err != nil {
		return out, err
	}

	// 2. Pipeline 批量 HGetAll
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.MapStringStringCmd, len(videoIDs))
	for i, id := range videoIDs {
		cmds[i] = pipe.HGetAll(ctx, videoStatsKey(id))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("batch hgetall stats: %w", err)
	}

	// 3. 解析为 VideoStats
	for i, id := range videoIDs {
		m, err := cmds[i].Result()
		if err != nil {
			return out, err
		}
		out[id] = VideoStats{
			FavoriteCount: parseInt64(m[statsFieldFavorite]),
			CommentCount:  parseInt64(m[statsFieldComment]),
		}
	}
	return out, nil
}

// IncrCommentCount 在 stats 已预热时调整 comment_count；key 不存在则跳过（等下次 warm 校准）。
// delta 一般为 +1（发评）或 -1（删评）。
func (c *InteractionCache) IncrCommentCount(ctx context.Context, videoID uint64, delta int64) error {
	if videoID == 0 || delta == 0 {
		return nil
	}

	key := videoStatsKey(videoID)
	n, err := c.rdb.Exists(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("exists video stats: %w", err)
	}
	if n == 0 {
		return nil
	}

	cur, err := c.rdb.HIncrBy(ctx, key, statsFieldComment, delta).Result()
	if err != nil {
		return fmt.Errorf("hincrby comment_count: %w", err)
	}
	// 防止删评把计数减成负数
	if cur < 0 {
		if err := c.rdb.HSet(ctx, key, statsFieldComment, 0).Err(); err != nil {
			return fmt.Errorf("clamp comment_count: %w", err)
		}
	}
	return nil
}

// ======================================== 写：点赞 / 取消 ========================================

// LikeOrUnlike 原子点赞/取消；changed=true 表示状态真变了，调用方应落库。
func (c *InteractionCache) LikeOrUnlike(ctx context.Context, userID, videoID uint64, actionType int8) (changed bool, err error) {
	if userID == 0 || videoID == 0 {
		return false, nil
	}
	if actionType != 1 && actionType != 2 {
		return false, fmt.Errorf("invaild like type: %d", actionType)
	}

	// 1. 冷视频先预热，保证 Lua 不会在空 Key 上瞎算
	if err := c.EnsureLikesLoader(ctx, videoID); err != nil {
		return false, err
	}

	// 2. 跑 Lua：改 Set、改计数、补/清占位、刷 TTL
	hitTTLSec := int64(ttlWithJitter(likeHitTTL, likeJitter) / time.Second)
	emptyTTLSec := int64(likeEmptyTTL / time.Second)

	res, err := c.script.Run(ctx, c.rdb,
		[]string{videoLikedSetKey(videoID), videoStatsKey(videoID)},
		strconv.FormatUint(userID, 10), strconv.FormatInt(int64(actionType), 10),
		hitTTLSec, emptyTTLSec,
	).Int64()
	if err != nil {
		return false, err
	}
	// 3. 1=有变更，0=重复点赞/取消（幂等）
	return res == 1, nil
}

// ======================================== 预热：读/写共用 ========================================

// EnsureLikesLoader 确保 video:liked:set 已预热；miss 时 singleflight 回源，防并发击穿。
func (c *InteractionCache) EnsureLikesLoader(ctx context.Context, videoID uint64) error {
	if videoID == 0 {
		return nil
	}
	key := videoLikedSetKey(videoID)
	// 1. 已有 Set 则直接返回（含 "0" 占位也算命中）
	n, err := c.rdb.Exists(ctx, key).Result()
	if err != nil {
		return fmt.Errorf("exists likes set: %w", err)
	}
	if n > 0 {
		return nil
	}

	// 2. 同一 videoID 并发只放行一个回源
	_, err, _ = c.sf.Do(strconv.FormatUint(videoID, 10), func() (any, error) {
		// 3. 进组后再 Exists 一次，避免等锁期间已被别人填好
		n, err := c.rdb.Exists(ctx, key).Result()
		if err != nil {
			return nil, fmt.Errorf("exists likes set: %w", err)
		}
		if n > 0 {
			return nil, nil
		}
		// 4. 真正回源写 Set + stats
		return nil, c.warmLikes(ctx, videoID)
	})
	return err
}

// ensureManyLikedLoaded 批量探活 likes Set，只对 miss 的冷视频回源预热。
func (c *InteractionCache) ensureManyLikedLoaded(ctx context.Context, videoIDs []uint64) error {
	if len(videoIDs) == 0 {
		return nil
	}

	// 1. Pipeline 一次 EXISTS，避免 N 次串行 RTT
	pipe := c.rdb.Pipeline()
	cmds := make([]*redis.IntCmd, len(videoIDs))
	for i, id := range videoIDs {
		cmds[i] = pipe.Exists(ctx, videoLikedSetKey(id))
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("pipe exists is faild: %w", err)
	}

	// 2. 仅对不存在的 Key 走 EnsureLikesLoader（内部仍有 singleflight）
	for i, id := range videoIDs {
		n, err := cmds[i].Result()
		if err != nil {
			return fmt.Errorf("exists likes video=%d: %w", id, err)
		}
		if n > 0 {
			continue
		}
		if err := c.EnsureLikesLoader(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// warmLikes 从 loader 回源并 Pipeline 写入 likes Set 与 stats Hash。
func (c *InteractionCache) warmLikes(ctx context.Context, videoID uint64) error {
	// 1. 回源：点赞用户列表 + 评论数
	users, commentCount, err := c.loader(ctx, videoID)
	if err != nil {
		return fmt.Errorf("warm likes loader: %w", err)
	}

	likeSetKey := videoLikedSetKey(videoID)
	statsKey := videoStatsKey(videoID)
	pipe := c.rdb.Pipeline()

	if len(users) == 0 {
		// 2a. 0 赞：写占位符防穿透，短 TTL
		pipe.SAdd(ctx, likeSetKey, likedEmpty)
		pipe.HSet(ctx, statsKey, statsFieldFavorite, 0, statsFieldComment, commentCount)
		pipe.Expire(ctx, likeSetKey, likeEmptyTTL)
		pipe.Expire(ctx, statsKey, likeEmptyTTL)
	} else {
		// 2b. 有赞：批量 SAdd 用户，并按行数校准 favorite_count
		members := make([]any, len(users))
		for i, uid := range users {
			members[i] = strconv.FormatUint(uid, 10)
		}
		pipe.SAdd(ctx, likeSetKey, members...)
		pipe.HSet(ctx, statsKey,
			statsFieldFavorite, len(users),
			statsFieldComment, commentCount,
		)
		ttl := ttlWithJitter(likeHitTTL, likeJitter)
		pipe.Expire(ctx, likeSetKey, ttl)
		pipe.Expire(ctx, statsKey, ttl)
	}

	// 3. 一次打出 Pipeline
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("warm likes pipeline: %w", err)
	}
	return nil
}

// ======================================== Kafka 消费者辅助 ========================================

// TryClaimEvent 用 SetNX 抢占 EventID；true 表示首次消费，可继续落库。
func (c *InteractionCache) TryClaimEvent(ctx context.Context, eventID string) (bool, error) {
	if c == nil || eventID == "" {
		return false, fmt.Errorf("invalid dedup claim")
	}
	ok, err := c.rdb.SetNX(ctx, kafkaDedupKey(eventID), "1", 24*time.Hour).Result()
	if err != nil {
		return false, fmt.Errorf("dedup setnx: %w", err)
	}
	return ok, nil
}

// ReleaseEvent 落库失败时删掉 dedup key，让 Kafka 重投还能再处理。
func (c *InteractionCache) ReleaseEvent(ctx context.Context, eventID string) {
	if c == nil || eventID == "" {
		return
	}
	_ = c.rdb.Del(ctx, kafkaDedupKey(eventID)).Err()
}

// IncrHotRank 给热度榜 ZSet 加减分（点赞 ±2、评论 +5）。
func (c *InteractionCache) IncrHotRank(ctx context.Context, videoID uint64, delta float64) error {
	if c == nil || videoID == 0 || delta == 0 {
		return nil
	}
	return c.rdb.ZIncrBy(ctx, feedHotRankKey, delta, strconv.FormatUint(videoID, 10)).Err()
}

// AddToHotRank 投稿成功后入榜（NX，score=0）；已在榜则不覆盖已有热度。
func (c *InteractionCache) AddToHotRank(ctx context.Context, videoID uint64) error {
	if c == nil || videoID == 0 {
		return nil
	}
	return c.rdb.ZAddArgs(ctx, feedHotRankKey, redis.ZAddArgs{
		NX: true,
		Members: []redis.Z{{
			Score:  0,
			Member: strconv.FormatUint(videoID, 10),
		}},
	}).Err()
}

// ListHotVideoIDs 按热度倒序取一页视频 ID；offset 为 ZSET 下标起点。
func (c *InteractionCache) ListHotVideoIDs(ctx context.Context, offset, limit int64) ([]uint64, error) {
	if c == nil || limit <= 0 {
		return nil, nil
	}
	if offset < 0 {
		offset = 0
	}
	members, err := c.rdb.ZRevRange(ctx, feedHotRankKey, offset, offset+limit-1).Result()
	if err != nil {
		return nil, fmt.Errorf("zrevrange hot rank: %w", err)
	}
	out := make([]uint64, 0, len(members))
	for _, m := range members {
		id, err := strconv.ParseUint(m, 10, 64)
		if err != nil || id == 0 {
			continue
		}
		out = append(out, id)
	}
	return out, nil
}

// ======================================== 小工具 ========================================

// parseInt64 把 Redis Hash 字段解析为 int64；空串或非法值当 0。
func parseInt64(s string) int64 {
	if s == "" {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
