package repository

import (
	"context"
	"errors"
	"mini-tiktok/internal/model"
	"time"

	"gorm.io/gorm"
)

const FeedPageSize = 10 // TechDesign：LIMIT 10

var ErrVideoNotFound = errors.New("video not found")

// VideoRepository 视频表访问
type VideoRepository interface {
	CreateVideo(ctx context.Context, video *model.Video) error
	GetVideoByID(ctx context.Context, id uint64) (*model.Video, error)
	GetVideosByIDs(ctx context.Context, ids []uint64) ([]*model.Video, error)
	GetVideosByAuthorID(ctx context.Context, authorID uint64) ([]*model.Video, error)
	// ListByAuthorIDs 关注流：多作者按 created_at 倒序；before 为零值表示首页，否则取更早一页。
	ListByAuthorIDs(ctx context.Context, authorIDs []uint64, before time.Time, limit int) ([]*model.Video, error)
	ListAfterID(ctx context.Context, afterID uint64, limit int) ([]*model.Video, error)
}

// videoRepository 视频表访问。
type videoRepository struct {
	db *gorm.DB
}

func NewVideoRepository(db *gorm.DB) VideoRepository {
	return &videoRepository{
		db: db,
	}
}

// CreateVideo 插入一条视频记录。
func (r *videoRepository) CreateVideo(ctx context.Context, video *model.Video) error {
	return r.db.WithContext(ctx).Create(video).Error
}

// GetVideoByID 按主键查询视频。
func (r *videoRepository) GetVideoByID(ctx context.Context, id uint64) (*model.Video, error) {
	var video model.Video
	// 1. 按主键查询
	err := r.db.WithContext(ctx).First(&video, id).Error
	if err != nil {
		// 2. 未找到映射为业务错误
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVideoNotFound
		}
		return nil, err
	}
	return &video, nil
}

// GetVideosByIDs 批量按 ID 查询视频。
func (r *videoRepository) GetVideosByIDs(ctx context.Context, ids []uint64) ([]*model.Video, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var videos []*model.Video
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&videos).Error
	return videos, err
}

// GetVideosByAuthorID 查询某作者的全部视频，按发布时间倒序。
func (r *videoRepository) GetVideosByAuthorID(ctx context.Context, authorID uint64) ([]*model.Video, error) {
	var videos []*model.Video
	// 1. 按作者过滤并按发布时间倒序
	err := r.db.WithContext(ctx).
		Where("author_id = ?", authorID).
		Order("created_at DESC").
		Find(&videos).Error
	if err != nil {
		return nil, err
	}
	return videos, nil
}

// ListByAuthorIDs 拉取多个作者的视频，按发布时间倒序分页。
func (r *videoRepository) ListByAuthorIDs(ctx context.Context, authorIDs []uint64, before time.Time, limit int) ([]*model.Video, error) {
	if len(authorIDs) == 0 || limit <= 0 {
		return nil, nil
	}

	q := r.db.WithContext(ctx).Where("author_id IN ?", authorIDs)
	if !before.IsZero() {
		q = q.Where("created_at < ?", before)
	}
	var videos []*model.Video
	err := q.Order("created_at DESC").Limit(limit).Find(&videos).Error
	return videos, err
}

// ListAfterID 按主键游标分页列出视频（ES 冷启动灌库用）。
func (r *videoRepository) ListAfterID(ctx context.Context, afterID uint64, limit int) ([]*model.Video, error) {
	if limit <= 0 {
		return nil, nil
	}
	var videos []*model.Video
	err := r.db.WithContext(ctx).
		Where("id > ?", afterID).
		Order("id ASC").
		Limit(limit).
		Find(&videos).Error
	return videos, err
}
