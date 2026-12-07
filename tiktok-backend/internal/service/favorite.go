package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/repository"
)

var ErrVideoNotFound = errors.New("video not found")

type FavoriteService interface {
	FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error
	// FavoriteList targetUserID=看谁的喜欢；viewerID=当前观众（0=游客，用于 is_favorite）
	FavoriteList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.VideoItem, error)
}

// favoriteService 点赞业务服务（点赞/取消/喜欢列表）。
type favoriteService struct {
	favRepo    repository.FavoriteRepository
	videoRepo  repository.VideoRepository
	userRepo   repository.UserRepository
	followRepo repository.RelationRepository
}

func NewFavoriteService(
	favRepo repository.FavoriteRepository,
	videoRepo repository.VideoRepository,
	userRepo repository.UserRepository,
	followRepo repository.RelationRepository,
) FavoriteService {
	return &favoriteService{
		favRepo:    favRepo,
		videoRepo:  videoRepo,
		userRepo:   userRepo,
		followRepo: followRepo,
	}
}

// FavoriteAction 对指定视频执行点赞或取消点赞。
func (s *favoriteService) FavoriteAction(ctx context.Context, userID uint64, req *dto.FavoriteReq) error {
	// 1. 校验请求参数
	if userID == 0 || req == nil || req.VideoID == 0 {
		return fmt.Errorf("invalid favorite request")
	}

	// 2. 确认视频存在并取得作者 ID（计数联动需要）
	video, err := s.videoRepo.GetVideoByID(ctx, req.VideoID)
	if err != nil {
		if errors.Is(err, repository.ErrVideoNotFound) {
			return ErrVideoNotFound
		}
		return fmt.Errorf("get video: %w", err)
	}

	// 3. 按 action_type 分发点赞 / 取消点赞
	switch req.ActionType {
	case dto.FavoriteActionLike:
		if err := s.favRepo.Like(ctx, userID, req.VideoID, video.AuthorID); err != nil {
			return fmt.Errorf("like: %w", err)
		}
	case dto.FavoriteActionUnlike:
		if err := s.favRepo.Unlike(ctx, userID, req.VideoID, video.AuthorID); err != nil {
			return fmt.Errorf("unlike: %w", err)
		}
	default:
		return fmt.Errorf("invalid action_type: %d", req.ActionType)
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
	authors, err := s.userRepo.GetByIDs(ctx, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list authors: %w", err)
	}
	authorByID := make(map[uint64]*model.User, len(authors))
	for _, u := range authors {
		authorByID[u.ID] = u
	}

	// 5. 批量查询观众对这些视频的点赞状态、对作者的关注状态
	likedMap, err := s.favRepo.GetLikedVideoIDs(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer likes: %w", err)
	}
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer follows: %w", err)
	}

	// 6. 组装 VideoItem 列表
	out := make([]dto.VideoItem, 0, len(videos))
	for _, v := range videos {
		out = append(out, toVideoItem(v, authorByID[v.AuthorID], likedMap[v.ID], followMap[v.AuthorID]))
	}
	return out, nil
}
