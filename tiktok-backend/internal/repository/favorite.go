package repository

import (
	"context"
	"mini-tiktok/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FavoriteRepository 点赞读写（写：事务维护 likes + 计数；读：批量 is_favorite / 喜欢列表）
type FavoriteRepository interface {
	Like(ctx context.Context, userID, videoID, authorID uint64) error
	Unlike(ctx context.Context, userID, videoID, authorID uint64) error
	// GetLikedVideoIDs 返回 userID 在 videoIDs 中已点赞的集合；游客或空列表不查库
	GetLikedVideoIDs(ctx context.Context, userID uint64, videoIDs []uint64) (map[uint64]bool, error)
	// ListLikedUserIDsByVideoID 某视频全部点赞用户（冷启动预热 Set 用）
	ListLikedUserIDsByVideoID(ctx context.Context, videoID uint64) ([]uint64, error)
	// GetListLikedVideos 某用户喜欢的视频，按点赞时间倒序（JOIN，调用方无需再重排）
	GetListLikedVideos(ctx context.Context, userID uint64) ([]*model.Video, error)
}

// favoriteRepository 点赞读写（写：事务维护 likes + 计数；读：批量 is_favorite / 喜欢列表）。
type favoriteRepository struct {
	db *gorm.DB
}

func NewFavoriteRepository(db *gorm.DB) FavoriteRepository {
	return &favoriteRepository{
		db: db,
	}
}

// GetLikedVideoIDs 返回用户在给定视频列表中已点赞的集合。
func (r *favoriteRepository) GetLikedVideoIDs(ctx context.Context, userID uint64, videoIDs []uint64) (map[uint64]bool, error) {
	// 游客或空列表不查库
	if userID == 0 || len(videoIDs) == 0 {
		return map[uint64]bool{}, nil
	}

	var likedIDs []uint64
	// 1. 批量捞出已点赞的 video_id
	err := r.db.WithContext(ctx).Model(&model.Like{}).
		Where("user_id = ? AND video_id IN ?", userID, videoIDs).
		// Pluck：只要一列 → []uint64
		Pluck("video_id", &likedIDs).Error
	if err != nil {
		return nil, err
	}
	// 2. 转成 map 便于 O(1) 判断 is_favorite
	out := make(map[uint64]bool, len(likedIDs))
	for _, id := range likedIDs {
		out[id] = true
	}
	return out, nil
}

// ListLikedUserIDsByVideoID 查出某视频全部点赞用户，供 Redis likes Set 冷启动预热。
func (r *favoriteRepository) ListLikedUserIDsByVideoID(ctx context.Context, videoID uint64) ([]uint64, error) {
	if videoID == 0 {
		return nil, nil
	}
	// 按 video_id 抽出所有 user_id
	var userIDs []uint64
	err := r.db.WithContext(ctx).Model(&model.Like{}).
		Where("video_id = ?", videoID).
		Pluck("user_id", &userIDs).Error
	return userIDs, err
}

// GetListLikedVideos 返回某用户喜欢的视频，按点赞时间倒序。
func (r *favoriteRepository) GetListLikedVideos(ctx context.Context, userID uint64) ([]*model.Video, error) {
	if userID == 0 {
		return nil, nil
	}
	var videos []*model.Video
	// Model(Video) 自带 soft-delete；按 likes.created_at 倒序，顺序在 SQL 里定死
	err := r.db.WithContext(ctx).
		Model(&model.Video{}).
		Joins("JOIN likes ON likes.video_id = videos.id AND likes.user_id = ?", userID).
		Order("likes.created_at DESC").
		Find(&videos).Error
	if err != nil {
		return nil, err
	}
	return videos, nil
}

// Like 点赞：事务内插入 likes 并同步视频/作者计数。
func (r *favoriteRepository) Like(ctx context.Context, userID, videoID, authorID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return r.like(tx, userID, videoID, authorID)
	})
}

// Unlike 取消点赞：事务内删除 likes 并同步视频/作者计数。
func (r *favoriteRepository) Unlike(ctx context.Context, userID, videoID, authorID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return r.unlike(tx, userID, videoID, authorID)
	})
}

func (r *favoriteRepository) like(tx *gorm.DB, userID, videoID, authorID uint64) error {
	// 1. 插入点赞关系；撞上 uk_user_video 时静默跳过
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.Like{
		UserID:  userID,
		VideoID: videoID,
	})
	if res.Error != nil {
		return res.Error
	}
	// 2. 只有真正插入成功才加计数，避免并发重复点赞把数刷高
	if res.RowsAffected != 1 {
		return nil
	}

	// 3. 视频 favorite_count +1（UpdateColumn 跳过 Hooks / 不刷 UpdatedAt）
	if err := tx.Model(&model.Video{}).
		Where("id = ?", videoID).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error; err != nil {
		return err
	}
	// 4. 作者 total_favorited +1
	return tx.Model(&model.User{}).
		Where("id = ?", authorID).
		UpdateColumn("total_favorited", gorm.Expr("total_favorited + 1")).Error
}

func (r *favoriteRepository) unlike(tx *gorm.DB, userID, videoID, authorID uint64) error {
	// 1. 删除点赞关系
	res := tx.Where("user_id = ? AND video_id = ?", userID, videoID).Delete(&model.Like{})
	if res.Error != nil {
		return res.Error
	}
	// 2. 只有确实删掉一条才扣计数，防并发连点取消扣成负数
	if res.RowsAffected != 1 {
		return nil
	}

	// 3. 视频 favorite_count -1（带 >0 防下溢）
	if err := tx.Model(&model.Video{}).
		Where("id = ? AND favorite_count > 0", videoID).
		UpdateColumn("favorite_count", gorm.Expr("favorite_count - 1")).Error; err != nil {
		return err
	}
	// 4. 作者 total_favorited -1（带 >0 防下溢）
	return tx.Model(&model.User{}).
		Where("id = ? AND total_favorited > 0", authorID).
		UpdateColumn("total_favorited", gorm.Expr("total_favorited - 1")).Error
}
