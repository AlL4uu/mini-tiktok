package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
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
}

func NewRelationService(followRepo repository.RelationRepository, userRepo repository.UserRepository) RelationService {
	return &relationService{
		followRepo: followRepo,
		userRepo:   userRepo,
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

	// 3. 组装带关注状态的用户信息列表
	return s.assembleUserList(ctx, ids, viewerID)
}

// FollowerList 返回目标用户的粉丝列表，并标记观众是否已关注其中用户。
func (s *relationService) FollowerList(ctx context.Context, targetUserID, viewerID uint64) ([]dto.UserInfoResp, error) {
	// 1. 校验目标用户 ID
	if targetUserID == 0 {
		return nil, fmt.Errorf("invalid user_id")
	}

	// 2. 查询其粉丝的用户 ID 列表
	ids, err := s.followRepo.ListFollowerIDs(ctx, targetUserID)
	if err != nil {
		return nil, fmt.Errorf("list follower ids: %w", err)
	}

	// 3. 组装带关注状态的用户信息列表
	return s.assembleUserList(ctx, ids, viewerID)
}

// assembleUserList 按给定 ID 顺序批量拉取静态资料，并填充观众的关注状态（动态计数留给 user:stats）。
func (s *relationService) assembleUserList(ctx context.Context, orderedIDs []uint64, viewerID uint64) ([]dto.UserInfoResp, error) {
	if len(orderedIDs) == 0 {
		return []dto.UserInfoResp{}, nil
	}

	// 1. 一行拿齐用户头像/昵称
	users, err := s.userRepo.GetByIDs(ctx, orderedIDs)
	if err != nil {
		return nil, err
	}

	userByID := make(map[uint64]*model.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	// 2. 批量查询观众对这些用户的关注状态
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, orderedIDs)
	if err != nil {
		return nil, fmt.Errorf("list followed: %w", err)
	}

	// 3. 按原 ID 顺序组装响应（缺失用户跳过）
	out := make([]dto.UserInfoResp, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		u, ok := userByID[id]
		if !ok {
			continue
		}
		out = append(out, dto.UserInfoResp{
			ID:       u.ID,
			Username: u.Username,
			Avatar:   u.Avatar,
			IsFollow: followMap[u.ID],
		})
	}
	return out, nil
}
