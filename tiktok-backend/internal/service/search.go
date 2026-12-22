package service

import (
	"context"
	"fmt"
	"strings"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/repository"
	"mini-tiktok/internal/search"
)

type SearchService interface {
	SearchUsers(ctx context.Context, keyword string, page, size int, viewerID uint64) (*dto.SearchUsersResp, error)
	SearchVideos(ctx context.Context, keyword string, page, size int, viewerID uint64) (*dto.SearchVideosResp, error)
}

type searchService struct {
	idx        search.Indexer
	userCache  *cache.UserCache
	videoCache *cache.VideoCache
	interact   *cache.InteractionCache
	followRepo repository.RelationRepository
}

func NewSearchService(
	idx search.Indexer,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
	followRepo repository.RelationRepository,
) SearchService {
	return &searchService{
		idx:        idx,
		userCache:  userCache,
		videoCache: videoCache,
		interact:   interact,
		followRepo: followRepo,
	}
}

// SearchUsers ES 搜用户 → 回源组装（含 is_follow）。
func (s *searchService) SearchUsers(ctx context.Context, keyword string, page, size int, viewerID uint64) (*dto.SearchUsersResp, error) {
	keyword = strings.TrimSpace(keyword)
	size = search.ClampSize(size)
	from := search.PageToFrom(page, size)
	if keyword == "" {
		return &dto.SearchUsersResp{UserList: []dto.UserInfoResp{}}, nil
	}

	ids, err := s.idx.SearchUserIDs(ctx, keyword, from, size)
	if err != nil {
		return nil, fmt.Errorf("search users: %w", err)
	}
	users, err := assembleUserInfos(ctx, s.userCache, s.followRepo, ids, viewerID)
	if err != nil {
		return nil, err
	}
	return &dto.SearchUsersResp{
		UserList: users,
		HasMore:  len(ids) >= size,
	}, nil
}

// SearchVideos ES 搜视频（title 高亮）→ 回源组装后覆盖 Title。
func (s *searchService) SearchVideos(ctx context.Context, keyword string, page, size int, viewerID uint64) (*dto.SearchVideosResp, error) {
	keyword = strings.TrimSpace(keyword)
	size = search.ClampSize(size)
	from := search.PageToFrom(page, size)
	if keyword == "" {
		return &dto.SearchVideosResp{VideoList: []dto.VideoItem{}}, nil
	}

	ids, titleHL, err := s.idx.SearchVideoHits(ctx, keyword, from, size)
	if err != nil {
		return nil, fmt.Errorf("search videos: %w", err)
	}
	videos, err := assembleVideoItems(ctx, s.videoCache, s.userCache, s.interact, s.followRepo, ids, viewerID, false)
	if err != nil {
		return nil, err
	}
	for i := range videos {
		if hl, ok := titleHL[videos[i].ID]; ok && hl != "" {
			videos[i].Title = hl
		}
	}
	return &dto.SearchVideosResp{
		VideoList: videos,
		HasMore:   len(ids) >= size,
	}, nil
}
