package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	"mini-tiktok/internal/repository"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// ErrVideoNotFound 目标视频不存在（点赞/评论共用）。
var ErrVideoNotFound = errors.New("video not found")

type FavoriteService interface {
	FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error
	// FavoriteList targetUserID=看谁的喜欢；viewerID=当前观众（0=游客，用于 is_favorite）
	FavoriteList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.VideoItem, error)
}

// favoriteService 点赞写走 Redis+Kafka；喜欢列表仍用 MySQL JOIN 拉视频，互动态读 Redis。
type favoriteService struct {
	favRepo    repository.FavoriteRepository
	followRepo repository.RelationRepository
	userCache  *cache.UserCache
	videoCache *cache.VideoCache
	interact   *cache.InteractionCache
	producer   *kafkapkg.Producer
	topic      string
}

func NewFavoriteService(
	favRepo repository.FavoriteRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
	producer *kafkapkg.Producer,
	topic string,
) FavoriteService {
	return &favoriteService{
		favRepo:    favRepo,
		followRepo: followRepo,
		userCache:  userCache,
		videoCache: videoCache,
		interact:   interact,
		producer:   producer,
		topic:      topic,
	}
}

// FavoriteAction 点赞/取消：Redis 原子改状态，仅真实变更时异步投递 Kafka。
func (s *favoriteService) FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error {
	if userID == 0 || req == nil || req.VideoID == 0 {
		return fmt.Errorf("invalid favorite request")
	}
	if req.ActionType != dto.FavoriteActionLike && req.ActionType != dto.FavoriteActionUnlike {
		return fmt.Errorf("invalid action_type: %d", req.ActionType)
	}

	// 1. 旁路缓存确认视频存在并取作者 ID
	videos, err := s.videoCache.BatchGet(ctx, []uint64{req.VideoID})
	if err != nil {
		return fmt.Errorf("get video: %w", err)
	}
	video, ok := videos[req.VideoID]
	if !ok {
		return ErrVideoNotFound
	}

	// 2. 先写 Redis（Lua 幂等）；无变更则跳过投递
	changed, err := s.interact.LikeOrUnlike(ctx, userID, req.VideoID, req.ActionType)
	if err != nil {
		return fmt.Errorf("redis like: %w", err)
	}
	if !changed {
		return nil
	}

	// 3. 组装互动事件（EventID 供消费者幂等）
	eventType := dto.EventTypeLike
	if req.ActionType == dto.FavoriteActionUnlike {
		eventType = dto.EventTypeUnlike
	}
	event := dto.InteractionEvent{
		EventID:   uuid.NewString(),
		EventType: eventType,
		UserID:    userID,
		VideoID:   req.VideoID,
		AuthorID:  video.AuthorID,
		Timestamp: time.Now().UnixMilli(),
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal interaction event: %w", err)
	}

	// 4. 以 videoID 为 Key 发 Kafka，保证同视频事件分区有序
	key := []byte(strconv.FormatUint(req.VideoID, 10))
	if err := s.producer.Publish(ctx, s.topic, key, payload); err != nil {
		return fmt.Errorf("publish interaction: %w", err)
	}
	return nil
}

// FavoriteList 返回目标用户喜欢的视频列表，并填充观众的点赞状态。
func (s *favoriteService) FavoriteList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.VideoItem, error) {
	if targetUserID == 0 {
		return nil, fmt.Errorf("invalid user_id")
	}

	videos, err := s.favRepo.GetListLikedVideos(ctx, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("list liked videos: %w", err)
	}
	if len(videos) == 0 {
		return []dto.VideoItem{}, nil
	}

	authorIDs := make([]uint64, 0, len(videos))
	videoIDs := make([]uint64, 0, len(videos))
	seen := make(map[uint64]struct{}, len(videos))
	for _, v := range videos {
		videoIDs = append(videoIDs, v.ID)
		if _, ok := seen[v.AuthorID]; ok {
			continue
		}
		seen[v.AuthorID] = struct{}{}
		authorIDs = append(authorIDs, v.AuthorID)
	}

	authorById, err := s.userCache.BatchGet(ctx, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list authors: %w", err)
	}

	likedMap, err := s.interact.BatchIsLiked(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer likes: %w", err)
	}
	statsByID, err := s.interact.BatchGetStats(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list video stats: %w", err)
	}

	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer follows: %w", err)
	}

	out := make([]dto.VideoItem, 0, len(videos))
	for _, v := range videos {
		var userProfile *cache.UserProfileCache
		if p, ok := authorById[v.AuthorID]; ok {
			userProfile = &p
		}
		out = append(out, toVideoItem(v, userProfile, likedMap[v.ID], followMap[v.AuthorID], statsByID[v.ID]))
	}
	return out, nil
}
