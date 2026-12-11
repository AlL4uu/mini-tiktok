package cache

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const (
	nullMarker        = "NULL"
	authSessionKeyFmt     = "auth:sess:%d:%s" // 登录会话：userID + jti
	authSessionPatternFmt = "auth:sess:%d:*"  // 某用户全部会话（改密踢全端 SCAN）

	userInfoKeyFmt  = "user:info:%d"
	videoInfoKeyFmt = "video:info:%d"

	defaultHitTTL  = 30 * time.Minute
	defaultNullTTL = 2 * time.Minute
	defaultJitter  = 5 * time.Minute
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

func ttlWithJitter(hitTTL, jitter time.Duration) time.Duration {
	if jitter < 0 {
		return hitTTL
	}
	return hitTTL + time.Duration(rand.Int64N(int64(jitter)))
}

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
