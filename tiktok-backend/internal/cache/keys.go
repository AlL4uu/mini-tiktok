package cache

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const (
	nullMarker = "NULL"
	// 点赞 Set 空占位：真实 user_id 从不上 0，SISMEMBER 不会误伤
	likedEmpty = "0"

	authSessionKeyFmt     = "auth:sess:%d:%s" // 登录会话：userID + jti
	authSessionPatternFmt = "auth:sess:%d:*"  // 某用户全部会话（改密踢全端 SCAN）

	userInfoKeyFmt      = "user:info:%d"        // 用户静态资料
	videoInfoKeyFmt     = "video:info:%d"       // 视频静态元数据
	videoLikedSetKeyFmt = "video:liked:set:%d" // 视频点赞用户 Set
	videoStatsKeyFmt    = "video:stats:%d"     // 视频互动计数 Hash
	kafkaDedupKeyFmt    = "kafka:dedup:%s"     // Kafka 消费幂等
	feedHotRankKey      = "feed:hot_rank"      // 热门排行榜

	defaultHitTTL  = 30 * time.Minute // 命中缓存时间
	defaultNullTTL = 2 * time.Minute  // 空值缓存时间（防穿透）
	defaultJitter  = 5 * time.Minute  // 随机抖动，避免缓存雪崩

	likeHitTTL   = 24 * time.Hour   // 有赞 Set/stats TTL
	likeJitter   = 12 * time.Hour   // 有赞 TTL 抖动
	likeEmptyTTL = 10 * time.Minute // 0 赞占位短 TTL
)

// authSessionKey 登录会话白名单：auth:sess:{userID}:{jti}
func authSessionKey(userID uint64, jti string) string {
	return fmt.Sprintf(authSessionKeyFmt, userID, jti)
}

// authSessionPattern 某用户全部会话：auth:sess:{userID}:*
func authSessionPattern(userID uint64) string {
	return fmt.Sprintf(authSessionPatternFmt, userID)
}

func userInfoKey(userID uint64) string {
	return fmt.Sprintf(userInfoKeyFmt, userID)
}

func videoInfoKey(videoID uint64) string {
	return fmt.Sprintf(videoInfoKeyFmt, videoID)
}

// videoLikedSetKey 视频点赞用户 Set：video:liked:set:{id}
func videoLikedSetKey(videoID uint64) string {
	return fmt.Sprintf(videoLikedSetKeyFmt, videoID)
}

// videoStatsKey 视频互动计数 Hash：video:stats:{id}
func videoStatsKey(videoID uint64) string {
	return fmt.Sprintf(videoStatsKeyFmt, videoID)
}

// kafkaDedupKey 互动事件消费去重键：kafka:dedup:{eventID}
func kafkaDedupKey(eventID string) string {
	return fmt.Sprintf(kafkaDedupKeyFmt, eventID)
}

// ttlWithJitter 添加随机抖动，避免缓存雪崩。
func ttlWithJitter(hitTTL, jitter time.Duration) time.Duration {
	if jitter < 0 {
		return hitTTL
	}
	return hitTTL + time.Duration(rand.Int64N(int64(jitter)))
}

// dedupIDs 去重 ID 列表（跳过 0）。
func dedupIDs(ids []uint64) []uint64 {
	if len(ids) == 0 {
		return nil
	}

	out := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
