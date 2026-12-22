package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/repository"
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
// 评论本体同步写 MySQL；热度在写路径同步更新。
type commentService struct {
	commentRepo repository.CommentRepository
	userCache   *cache.UserCache
	videoCache  *cache.VideoCache
	interact    *cache.InteractionCache
}

func NewCommentService(
	commentRepo repository.CommentRepository,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
) CommentService {
	return &commentService{
		commentRepo: commentRepo,
		userCache:   userCache,
		videoCache:  videoCache,
		interact:    interact,
	}
}

// CommentList 按视频 ID 拉取评论列表，并批量填充评论者信息。
func (s *commentService) CommentList(ctx context.Context, videoID uint64) ([]dto.CommentItem, error) {
	if videoID == 0 {
		return nil, fmt.Errorf("invalid video_id")
	}

	comments, err := s.commentRepo.ListByVideoID(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	if len(comments) == 0 {
		return []dto.CommentItem{}, nil
	}

	userIDs := make([]uint64, 0, len(comments))
	seen := make(map[uint64]struct{}, len(comments))
	for _, c := range comments {
		if _, ok := seen[c.UserID]; ok {
			continue
		}
		seen[c.UserID] = struct{}{}
		userIDs = append(userIDs, c.UserID)
	}

	userByID, err := s.userCache.BatchGet(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("list commenters: %w", err)
	}

	out := make([]dto.CommentItem, 0, len(comments))
	for _, c := range comments {
		var profile *cache.UserProfileCache
		if p, ok := userByID[c.UserID]; ok {
			profile = &p
		}
		out = append(out, toCommentItem(c, profile))
	}
	return out, nil
}

// CommentAction 对评论执行发表或删除。
func (s *commentService) CommentAction(ctx context.Context, userID uint64, req *dto.CommentActionReq) (*dto.CommentItem, error) {
	if userID == 0 || req == nil || req.VideoID == 0 {
		return nil, fmt.Errorf("invalid comment request")
	}

	videos, err := s.videoCache.BatchGet(ctx, []uint64{req.VideoID})
	if err != nil {
		return nil, fmt.Errorf("get video: %w", err)
	}
	if _, ok := videos[req.VideoID]; !ok {
		return nil, ErrVideoNotFound
	}

	switch req.ActionType {
	case dto.CommentActionCreate:
		return s.create(ctx, userID, req)
	case dto.CommentActionDelete:
		return nil, s.delete(ctx, userID, req)
	default:
		return nil, fmt.Errorf("invalid action_type: %d", req.ActionType)
	}
}

func (s *commentService) create(ctx context.Context, userID uint64, req *dto.CommentActionReq) (*dto.CommentItem, error) {
	text := strings.TrimSpace(req.CommentText)
	n := utf8.RuneCountInString(text)
	if n < minCommentLen || n > maxCommentLen {
		return nil, ErrCommentTextInvalid
	}

	c, err := s.commentRepo.Create(ctx, userID, req.VideoID, text)
	if err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}

	if err := s.interact.IncrCommentCount(ctx, req.VideoID, 1); err != nil {
		log.Printf("incr comment_count video=%d: %v", req.VideoID, err)
	}
	if err := s.interact.IncrHotRank(ctx, req.VideoID, cache.HotRankCommentDelta); err != nil {
		log.Printf("incr hot rank comment video=%d: %v", req.VideoID, err)
	}

	profiles, err := s.userCache.BatchGet(ctx, []uint64{userID})
	if err != nil {
		return nil, fmt.Errorf("get commenter: %w", err)
	}
	var profile *cache.UserProfileCache
	if p, ok := profiles[userID]; ok {
		profile = &p
	}
	item := toCommentItem(c, profile)
	return &item, nil
}

func (s *commentService) delete(ctx context.Context, userID uint64, req *dto.CommentActionReq) error {
	if req.CommentID == 0 {
		return ErrCommentIDRequired
	}

	if err := s.commentRepo.Delete(ctx, userID, req.CommentID, req.VideoID); err != nil {
		if errors.Is(err, repository.ErrCommentNotFound) {
			return ErrCommentNotFound
		}
		return fmt.Errorf("delete comment: %w", err)
	}

	if err := s.interact.IncrCommentCount(ctx, req.VideoID, -1); err != nil {
		log.Printf("decr comment_count video=%d: %v", req.VideoID, err)
	}
	if err := s.interact.IncrHotRank(ctx, req.VideoID, -cache.HotRankCommentDelta); err != nil {
		log.Printf("decr hot rank comment video=%d: %v", req.VideoID, err)
	}
	return nil
}

func toCommentItem(c *model.Comment, u *cache.UserProfileCache) dto.CommentItem {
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
