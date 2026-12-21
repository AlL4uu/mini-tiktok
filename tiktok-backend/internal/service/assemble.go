package service

import (
	"context"
	"fmt"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/repository"
)

// assembleVideoItems：上层只拿到有序 videoID（Feed/关注流），这里拼成完整卡片。
// assumeFollowing=true：关注流专用，作者均来自已关注列表，跳过关注反查并置 is_follow=true。
func assembleVideoItems(ctx context.Context, videoCache *cache.VideoCache, userCache *cache.UserCache, interact *cache.InteractionCache,
	followRepo repository.RelationRepository, videoIDs []uint64, viewerID uint64, assumeFollowing bool) ([]dto.VideoItem, error) {

	if len(videoIDs) == 0 {
		return []dto.VideoItem{}, nil
	}

	infoByID, err := videoCache.BatchGet(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list videos: %w", err)
	}

	likedMap, err := interact.BatchIsLiked(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list liked: %w", err)
	}
	statsByID, err := interact.BatchGetStats(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list stats: %w", err)
	}

	infos := make([]cache.VideoInfoCache, 0, len(videoIDs))
	authorIDs := make([]uint64, 0, len(videoIDs))
	seenAuthor := make(map[uint64]struct{}, len(videoIDs))
	for _, id := range videoIDs {
		info, ok := infoByID[id]
		if !ok {
			continue
		}
		infos = append(infos, info)
		if _, dup := seenAuthor[info.AuthorID]; !dup {
			seenAuthor[info.AuthorID] = struct{}{}
			authorIDs = append(authorIDs, info.AuthorID)
		}
	}
	if len(infos) == 0 {
		return []dto.VideoItem{}, nil
	}

	authorByID, err := userCache.BatchGet(ctx, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list authors: %w", err)
	}

	var followMap map[uint64]bool
	if !assumeFollowing {
		followMap, err = followRepo.GetFollowedUserIDs(ctx, viewerID, authorIDs)
		if err != nil {
			return nil, fmt.Errorf("list followed authors: %w", err)
		}
	}

	out := make([]dto.VideoItem, 0, len(infos))
	for _, info := range infos {
		var authorPtr *cache.UserProfileCache
		if p, ok := authorByID[info.AuthorID]; ok {
			authorPtr = &p
		}
		isFollow := assumeFollowing || followMap[info.AuthorID]
		out = append(out, toVideoItem(info, authorPtr, statsByID[info.ID], likedMap[info.ID], isFollow))
	}
	return out, nil
}

// toVideoItem 把静态视频信息 + 观众态拼成响应 DTO。
func toVideoItem(v cache.VideoInfoCache, author *cache.UserProfileCache, stats cache.VideoStats, liked, isFollow bool) dto.VideoItem {
	item := dto.VideoItem{
		ID:            v.ID,
		Author:        dto.VideoAuthor{ID: v.AuthorID},
		PlayURL:       v.PlayURL,
		CoverURL:      v.CoverURL,
		Title:         v.Title,
		FavoriteCount: stats.FavoriteCount,
		CommentCount:  stats.CommentCount,
		IsFavorite:    liked,
		CreatedAt:     v.CreatedAt,
	}
	if author != nil {
		item.Author = dto.VideoAuthor{
			ID:       author.ID,
			Username: author.Username,
			Avatar:   author.Avatar,
			IsFollow: isFollow,
		}
	}
	return item
}

// assembleUserInfos 按 userIDs 顺序拉静态资料，并填观众关注态（关粉列表共用；后续搜索也可复用）。
func assembleUserInfos(ctx context.Context, userCache *cache.UserCache, followRepo repository.RelationRepository,
	userIDs []uint64, viewerID uint64) ([]dto.UserInfoResp, error) {

	if len(userIDs) == 0 {
		return []dto.UserInfoResp{}, nil
	}

	userByID, err := userCache.BatchGet(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	followMap, err := followRepo.GetFollowedUserIDs(ctx, viewerID, userIDs)
	if err != nil {
		return nil, fmt.Errorf("list followed: %w", err)
	}

	out := make([]dto.UserInfoResp, 0, len(userIDs))
	for _, id := range userIDs {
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
