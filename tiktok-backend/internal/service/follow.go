package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/repository"
)

var ErrSelfFollow = errors.New("cannot follow yourself")

type RelationService interface {
	RelationAction(ctx context.Context, userID uint64, req *dto.RelationActionReq) error
	FollowList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.UserInfoResp, error)
	FollowerList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.UserInfoResp, error)
}

// relationService 关注关系业务服务（关注/取关/关粉列表）。
type relationService struct {
	followRepo repository.RelationRepository
	userRepo   repository.UserRepository
	userCache  *cache.UserCache
}

func NewRelationService(followRepo repository.RelationRepository, userRepo repository.UserRepository, userCache *cache.UserCache) RelationService {
	return &relationService{
		followRepo: followRepo,
		userRepo:   userRepo,
		userCache:  userCache,
	}
}

// RelationAction 对目标用户执行关注或取消关注。
func (s *relationService) RelationAction(ctx context.Context, userID uint64, req *dto.RelationActionReq) error {
	// 1. 校验请求参数
	if userID == 0 || req == nil || req.ToUserID == 0 {
		return fmt.Errorf("invalid relation request")
	}
	// 禁止自己关注自己
	if userID == req.ToUserID {
		return ErrSelfFollow
	}

	// 2. 确认目标用户存在
	if _, err := s.userRepo.GetByID(ctx, req.ToUserID); err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("get to_user: %w", err)
	}

	// 3. 按 action_type 分发关注 / 取消关注
	switch req.ActionType {
	case dto.RelationActionFollow:
		if err := s.followRepo.Follow(ctx, userID, req.ToUserID); err != nil {
			return fmt.Errorf("follow: %w", err)
		}
	case dto.RelationActionUnfollow:
		if err := s.followRepo.Unfollow(ctx, userID, req.ToUserID); err != nil {
			return fmt.Errorf("unfollow: %w", err)
		}
	default:
		return fmt.Errorf("invalid action_type: %d", req.ActionType)
	}
	return nil
}

// FollowList 返回目标用户的关注列表，并标记观众是否已关注其中用户。
func (s *relationService) FollowList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.UserInfoResp, error) {
	// 1. 校验目标用户 ID
	if targetUserID == 0 {
		return nil, fmt.Errorf("invalid user_id")
	}

	// 2. 查询其关注的用户 ID 列表
	ids, err := s.followRepo.ListFollowingIDs(ctx, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("list following ids: %w", err)
	}

	return assembleUserInfos(ctx, s.userCache, s.followRepo, ids, viewerID)
}

// FollowerList 返回目标用户的粉丝列表，并标记观众是否已关注其中用户。
func (s *relationService) FollowerList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.UserInfoResp, error) {
	if targetUserID == 0 {
		return nil, fmt.Errorf("invalid user_id")
	}

	ids, err := s.followRepo.ListFollowerIDs(ctx, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("list follower ids: %w", err)
	}

	return assembleUserInfos(ctx, s.userCache, s.followRepo, ids, viewerID)
}
