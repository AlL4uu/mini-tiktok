package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/repository"
)

// ErrVideoNotFound 目标视频不存在（点赞/评论共用）。
var ErrVideoNotFound = errors.New("video not found")

type FavoriteService interface {
	FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error
	// FavoriteList targetUserID=看谁的喜欢；viewerID=当前观众（0=游客，用于 is_favorite）
	FavoriteList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.VideoItem, error)
}

// favoriteService 点赞业务服务（点赞/取消/喜欢列表）。
type favoriteService struct {
	favRepo    repository.FavoriteRepository
	followRepo repository.RelationRepository
	userCache  *cache.UserCache
	videoCache *cache.VideoCache
	interact   *cache.InteractionCache
}

func NewFavoriteService(
	favRepo repository.FavoriteRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
) FavoriteService {
	return &favoriteService{
		favRepo:    favRepo,
		followRepo: followRepo,
		userCache:  userCache,
		videoCache: videoCache,
		interact:   interact,
	}
}

// FavoriteAction 对指定视频执行点赞或取消点赞。
func (s *favoriteService) FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error {
	// 1. 校验请求参数
	if userID == 0 || req == nil || req.VideoID == 0 {
		return fmt.Errorf("invalid favorite request")
	}
	if req.ActionType != dto.FavoriteActionLike && req.ActionType != dto.FavoriteActionUnlike {
		return fmt.Errorf("invalid action_type: %d", req.ActionType)
	}

	// 2. 旁路缓存确认视频存在并取作者 ID（计数联动需要）
	videos, err := s.videoCache.BatchGet(ctx, []uint64{req.VideoID})
	if err != nil {
		return fmt.Errorf("get video: %w", err)
	}
	video, ok := videos[req.VideoID]
	if !ok {
		return ErrVideoNotFound
	}

	// 3. 先写 Redis（Lua 幂等）；无变更则跳过落库
	changed, err := s.interact.LikeOrUnlike(ctx, userID, req.VideoID, req.ActionType)
	if err != nil {
		return fmt.Errorf("redis like: %w", err)
	}
	if !changed {
		return nil
	}

	// 4. Redis 变更成功后再写 MySQL
	switch req.ActionType {
	case dto.FavoriteActionLike:
		if err := s.favRepo.Like(ctx, userID, req.VideoID, video.AuthorID); err != nil {
			return fmt.Errorf("like: %w", err)
		}
	case dto.FavoriteActionUnlike:
		if err := s.favRepo.Unlike(ctx, userID, req.VideoID, video.AuthorID); err != nil {
			return fmt.Errorf("unlike: %w", err)
		}
	}
	return nil
}

// FavoriteList 返回目标用户喜欢的视频列表，并填充观众的点赞状态。
func (s *favoriteService) FavoriteList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.VideoItem, error) {
	// 1. 校验目标用户 ID
	if targetUserID == 0 {
		return nil, fmt.Errorf("invalid user_id")
	}

	// 2. 查询该用户点赞过的视频
	videos, err := s.favRepo.GetListLikedVideos(ctx, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("list liked videos: %w", err)
	}
	if len(videos) == 0 {
		return []dto.VideoItem{}, nil
	}

	// 3. 收集视频 ID，并去重收集作者 ID，供后续批量查询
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

	// 4. 批量查作者资料
	authorById, err := s.userCache.BatchGet(ctx, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list authors: %w", err)
	}

	// 5. Redis：观众点赞状态 + 实时计数
	likedMap, err := s.interact.BatchIsLiked(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer likes: %w", err)
	}
	statsByID, err := s.interact.BatchGetStats(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list video stats: %w", err)
	}

	// 6. 查询观众是否已关注这些作者
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer follows: %w", err)
	}

	// 7. 组装 VideoItem 列表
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
