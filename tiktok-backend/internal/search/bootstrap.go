package search

import (
	"context"
	"fmt"
	"log"

	"mini-tiktok/internal/repository"
)

const reindexBatch = 200

// Bootstrap 确保索引存在；若用户索引为空则从 MySQL 灌入存量（只在冷启动空索引时跑）。
func Bootstrap(
	ctx context.Context,
	idx Indexer,
	userRepo repository.UserRepository,
	videoRepo repository.VideoRepository,
) error {
	if err := idx.EnsureIndices(ctx); err != nil {
		return fmt.Errorf("ensure indices: %w", err)
	}

	userCount, err := idx.CountUsers(ctx)
	if err != nil {
		return fmt.Errorf("count users index: %w", err)
	}
	if userCount > 0 {
		return nil
	}

	log.Println("elasticsearch: empty users index, reindexing from mysql...")
	if err := reindexAll(ctx, idx, userRepo, videoRepo); err != nil {
		return fmt.Errorf("reindex: %w", err)
	}
	log.Println("elasticsearch: reindex done")
	return nil
}

func reindexAll(
	ctx context.Context,
	idx Indexer,
	userRepo repository.UserRepository,
	videoRepo repository.VideoRepository,
) error {
	// 1. 先灌用户，并记下 id→username，后面写视频文档要用作者名
	var afterUser uint64
	usernameByID := make(map[uint64]string)
	for {
		users, err := userRepo.ListAfterID(ctx, afterUser, reindexBatch)
		if err != nil {
			return fmt.Errorf("list users: %w", err)
		}
		if len(users) == 0 {
			break
		}
		for _, u := range users {
			if err := idx.IndexUser(ctx, UserDoc{
				ID:       u.ID,
				Username: u.Username,
				Avatar:   u.Avatar,
			}); err != nil {
				return fmt.Errorf("index user %d: %w", u.ID, err)
			}
			usernameByID[u.ID] = u.Username
			afterUser = u.ID
		}
		if len(users) < reindexBatch {
			break
		}
	}

	// 2. 再灌视频；作者名直接从上面的 map 取（作者已删则空串）
	var afterVideo uint64
	for {
		videos, err := videoRepo.ListAfterID(ctx, afterVideo, reindexBatch)
		if err != nil {
			return fmt.Errorf("list videos: %w", err)
		}
		if len(videos) == 0 {
			break
		}
		for _, v := range videos {
			if err := idx.IndexVideo(ctx, VideoDoc{
				ID:             v.ID,
				Title:          v.Title,
				AuthorID:       v.AuthorID,
				AuthorUsername: usernameByID[v.AuthorID],
			}); err != nil {
				return fmt.Errorf("index video %d: %w", v.ID, err)
			}
			afterVideo = v.ID
		}
		if len(videos) < reindexBatch {
			break
		}
	}
	return nil
}
