package cache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"mini-tiktok/internal/model"

	"github.com/redis/go-redis/v9"
)

const (
	HotRankLikeDelta    = 2.0 // 点赞/取消对热度的加减分
	HotRankCommentDelta = 5.0 // 评论对热度的加分（删除时减）
	hotRankRebuildBatch = 200
)

// HotRankScore 热度分 = 赞×2 + 评×5 + 缩小后的时间偏置。
// Unix()/3600 再 /1e6，把时间分压到 ~0.5，避免压过真实互动。
func HotRankScore(createdAt time.Time, favoriteCount, commentCount int64) float64 {
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	timeBias := float64(createdAt.Unix()/3600) / 1e6
	return float64(favoriteCount)*HotRankLikeDelta +
		float64(commentCount)*HotRankCommentDelta +
		timeBias
}

// BootstrapHotRank 仅当热度榜为空时从 MySQL 灌入（对齐 ES Bootstrap：有数据则跳过）。
func (c *InteractionCache) BootstrapHotRank(
	ctx context.Context,
	listAfterID func(ctx context.Context, afterID uint64, limit int) ([]*model.Video, error),
) error {
	if c == nil || listAfterID == nil {
		return nil
	}
	n, err := c.rdb.ZCard(ctx, feedHotRankKey).Result()
	if err != nil {
		return fmt.Errorf("zcard hot rank: %w", err)
	}
	if n > 0 {
		return nil
	}

	var afterID uint64
	for {
		list, err := listAfterID(ctx, afterID, hotRankRebuildBatch)
		if err != nil {
			return fmt.Errorf("list videos for hot rank: %w", err)
		}
		if len(list) == 0 {
			break
		}

		members := make([]redis.Z, 0, len(list))
		for _, v := range list {
			if v == nil || v.ID == 0 {
				continue
			}
			members = append(members, redis.Z{
				Score:  HotRankScore(v.CreatedAt, v.FavoriteCount, v.CommentCount),
				Member: strconv.FormatUint(v.ID, 10),
			})
			afterID = v.ID
		}
		if len(members) > 0 {
			if err := c.rdb.ZAdd(ctx, feedHotRankKey, members...).Err(); err != nil {
				return fmt.Errorf("zadd hot rank batch: %w", err)
			}
		}
		if len(list) < hotRankRebuildBatch {
			break
		}
	}
	return nil
}

// IncrHotRank 给热度榜 ZSet 加减分（点赞 ±2、评论 ±5）。
func (c *InteractionCache) IncrHotRank(ctx context.Context, videoID uint64, delta float64) error {
	if c == nil || videoID == 0 || delta == 0 {
		return nil
	}
	return c.rdb.ZIncrBy(ctx, feedHotRankKey, delta, strconv.FormatUint(videoID, 10)).Err()
}

// AddToHotRank 投稿成功后入榜（NX）；已在榜则不覆盖已有热度。
func (c *InteractionCache) AddToHotRank(ctx context.Context, videoID uint64, score float64) error {
	if c == nil || videoID == 0 {
		return nil
	}
	return c.rdb.ZAddArgs(ctx, feedHotRankKey, redis.ZAddArgs{
		NX: true,
		Members: []redis.Z{{
			Score:  score,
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
