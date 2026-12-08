package cache

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const (
	nullMarker = "NULL"

	userInfoKeyFmt  = "user:info:%d"
	videoInfoKeyFmt = "video:info:%d"

	defaultHitTTL  = 30 * time.Minute
	defaultNullTTL = 2 * time.Minute
	defaultJitter  = 5 * time.Minute
)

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
