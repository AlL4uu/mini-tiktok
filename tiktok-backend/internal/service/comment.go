package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/repository"
	"strings"
	"unicode/utf8"
)

const (
	minCommentLen = 1
	maxCommentLen = 500
)

var (
	ErrCommentNotFound    = errors.New("comment not found")
	ErrCommentTextInvalid = errors.New("comment text invalid")
	ErrCommentIDRequired  = errors.New("comment id required")
)

type CommentService interface {
	CommentAction(ctx context.Context, userID uint64, req *dto.CommentActionReq) (*dto.CommentItem, error)
	CommentList(ctx context.Context, videoID uint64) ([]dto.CommentItem, error)
}

// commentService 评论业务服务（发表/删除/列表）。
type commentService struct {
	commentRepo repository.CommentRepository
	videoRepo   repository.VideoRepository
	userRepo    repository.UserRepository
}

func NewCommentService(
	commentRepo repository.CommentRepository,
	videoRepo repository.VideoRepository,
	userRepo repository.UserRepository,
) CommentService {
	return &commentService{
		commentRepo: commentRepo,
		videoRepo:   videoRepo,
		userRepo:    userRepo,
	}
}

// CommentList 按视频 ID 拉取评论列表，并批量填充评论者信息。
func (s *commentService) CommentList(ctx context.Context, videoID uint64) ([]dto.CommentItem, error) {
	// 1. 校验视频 ID
	if videoID == 0 {
		return nil, fmt.Errorf("invalid video_id")
	}

	// 2. 查询该视频下的评论
	comments, err := s.commentRepo.ListByVideoID(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	if len(comments) == 0 {
		return []dto.CommentItem{}, nil
	}

	// 3. 去重收集评论者 ID，避免 N+1
	userIDs := make([]uint64, 0, len(comments))
	seen := make(map[uint64]struct{}, len(comments))
	for _, c := range comments {
		if _, ok := seen[c.UserID]; ok {
			continue
		}
		seen[c.UserID] = struct{}{}
		userIDs = append(userIDs, c.UserID)
	}

	// 4. 批量查评论者资料
	users, err := s.userRepo.GetByIDs(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("list commenters: %w", err)
	}
	userByID := make(map[uint64]*model.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	// 5. 组装评论项列表
	out := make([]dto.CommentItem, 0, len(comments))
	for _, c := range comments {
		out = append(out, toCommentItem(c, userByID[c.UserID]))
	}
	return out, nil
}

// CommentAction 对评论执行发表或删除。
func (s *commentService) CommentAction(ctx context.Context, userID uint64, req *dto.CommentActionReq) (*dto.CommentItem, error) {
	// 1. 校验请求参数
	if userID == 0 || req == nil || req.VideoID == 0 {
		return nil, fmt.Errorf("invalid comment request")
	}

	// 2. 确认目标视频存在
	if _, err := s.videoRepo.GetVideoByID(ctx, req.VideoID); err != nil {
		if errors.Is(err, repository.ErrVideoNotFound) {
			return nil, ErrVideoNotFound
		}
		return nil, fmt.Errorf("get video: %w", err)
	}

	// 3. 按 action_type 分发创建 / 删除
	switch req.ActionType {
	case dto.CommentActionCreate:
		return s.create(ctx, userID, req)
	case dto.CommentActionDelete:
		return nil, s.delete(ctx, userID, req)
	default:
		return nil, fmt.Errorf("invalid action_type: %d", req.ActionType)
	}
}

// create 校验正文后创建评论，并返回带评论者信息的项。
func (s *commentService) create(ctx context.Context, userID uint64, req *dto.CommentActionReq) (*dto.CommentItem, error) {
	// 1. 去除首尾空白并校验字数范围
	text := strings.TrimSpace(req.CommentText)
	n := utf8.RuneCountInString(text)
	if n < minCommentLen || n > maxCommentLen {
		return nil, ErrCommentTextInvalid
	}

	// 2. 落库创建评论
	c, err := s.commentRepo.Create(ctx, userID, req.VideoID, text)
	if err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}

	// 3. 查询评论者资料并组装返回项
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil && !errors.Is(err, repository.ErrUserNotFound) {
		return nil, fmt.Errorf("get commenter: %w", err)
	}
	item := toCommentItem(c, user)
	return &item, nil
}

// delete 删除当前用户在指定视频下的评论。
func (s *commentService) delete(ctx context.Context, userID uint64, req *dto.CommentActionReq) error {
	// 1. 删除操作必须带评论 ID
	if req.CommentID == 0 {
		return ErrCommentIDRequired
	}

	// 2. 执行删除；不存在则映射为业务错误
	if err := s.commentRepo.Delete(ctx, userID, req.CommentID, req.VideoID); err != nil {
		if errors.Is(err, repository.ErrCommentNotFound) {
			return ErrCommentNotFound
		}
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}

// toCommentItem 将评论与用户静态资料组装为 CommentItem；用户缺失时用占位信息。
func toCommentItem(c *model.Comment, u *model.User) dto.CommentItem {
	item := dto.CommentItem{
		ID:        c.ID,
		VideoID:   c.VideoID,
		Content:   c.Content,
		CreatedAt: c.CreatedAt.UnixMilli(),
		User: dto.CommentUser{
			ID:       c.UserID,
			Username: "用户已注销",
			Avatar:   "",
		},
	}
	if u != nil {
		item.User = dto.CommentUser{
			ID:       u.ID,
			Username: u.Username,
			Avatar:   u.Avatar,
		}
	}
	return item
}
