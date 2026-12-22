package service

import (
	"context"
	"encoding/json"
	"log"
	"strconv"
	"time"

	"mini-tiktok/internal/dto"
	kafkapkg "mini-tiktok/internal/pkg/kafka"

	"github.com/google/uuid"
)

// publishSearchSync 向搜索同步 Topic 投递事件；失败只打日志，不阻断主链路。
func publishSearchSync(ctx context.Context, producer *kafkapkg.Producer, topic string, event dto.SearchSyncEvent) {
	if producer == nil || topic == "" {
		return
	}
	if event.EventID == "" {
		event.EventID = uuid.NewString()
	}
	if event.Op == "" {
		event.Op = dto.SearchOpUpsert
	}
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}

	payload, err := json.Marshal(event)
	if err != nil {
		log.Printf("search sync marshal: %v", err)
		return
	}

	var key []byte
	switch event.DocType {
	case dto.SearchDocUser:
		key = []byte("user:" + strconv.FormatUint(event.UserID, 10))
	case dto.SearchDocVideo:
		key = []byte("video:" + strconv.FormatUint(event.VideoID, 10))
	default:
		log.Printf("search sync unknown doc_type=%s", event.DocType)
		return
	}

	if err := producer.Publish(ctx, topic, key, payload); err != nil {
		log.Printf("search sync publish %s: %v", string(key), err)
	}
}

func newUserSearchSync(userID uint64, username, avatar string) dto.SearchSyncEvent {
	return dto.SearchSyncEvent{
		EventID:   uuid.NewString(),
		DocType:   dto.SearchDocUser,
		Op:        dto.SearchOpUpsert,
		UserID:    userID,
		Username:  username,
		Avatar:    avatar,
		Timestamp: time.Now().UnixMilli(),
	}
}

func newVideoSearchSync(videoID, authorID uint64, title, authorUsername string) dto.SearchSyncEvent {
	return dto.SearchSyncEvent{
		EventID:        uuid.NewString(),
		DocType:        dto.SearchDocVideo,
		Op:             dto.SearchOpUpsert,
		VideoID:        videoID,
		Title:          title,
		AuthorID:       authorID,
		AuthorUsername: authorUsername,
		Timestamp:      time.Now().UnixMilli(),
	}
}
