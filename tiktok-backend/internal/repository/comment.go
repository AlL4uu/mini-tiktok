package repository

import (
	"context"
	"errors"
	"mini-tiktok/internal/model"

	"gorm.io/gorm"
)

var ErrCommentNotFound = errors.New("comment not found")

// CommentRepository 评论增删（事务同步 comment_count）与按视频列表
type CommentRepository interface {
	Create(ctx context.Context, userID, videoID uint64, content string) (*model.Comment, error)
	Delete(ctx context.Context, userID, commentID, videoID uint64) error
	ListByVideoID(ctx context.Context, videoID uint64) ([]*model.Comment, error)
}

// commentRepository 评论增删（事务同步 comment_count）与按视频列表。
type commentRepository struct {
	db *gorm.DB
}

func NewCommentRepository(db *gorm.DB) CommentRepository {
	return &commentRepository{db: db}
}

// Create 插入评论并同步 videos.comment_count +1。
func (r *commentRepository) Create(ctx context.Context, userID, videoID uint64, content string) (*model.Comment, error) {
	var comment model.Comment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 写入 comments
		comment = model.Comment{
			UserID:  userID,
			VideoID: videoID,
			Content: content,
		}
		if err := tx.Create(&comment).Error; err != nil {
			return err
		}
		// 2. 视频 comment_count +1（UpdateColumn：只改计数，不刷 updated_at / 不跑 Hooks）
		return tx.Model(&model.Video{}).
			Where("id = ?", videoID).
			UpdateColumn("comment_count", gorm.Expr("comment_count + 1")).Error
	})
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

// Delete 软删自己的评论并同步 videos.comment_count -1。
func (r *commentRepository) Delete(ctx context.Context, userID, commentID, videoID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 软删本人评论（GORM 自动带 deleted_at IS NULL；带 user_id 防误删他人）
		res := tx.Where("id = ? AND user_id = ? AND video_id = ?", commentID, userID, videoID).Delete(&model.Comment{})
		if res.Error != nil {
			return res.Error
		}
		// 2. 未删到记录则视为评论不存在
		if res.RowsAffected != 1 {
			return ErrCommentNotFound
		}
		// 3. 视频 comment_count -1（带 >0 防下溢）
		return tx.Model(&model.Video{}).
			Where("id = ? AND comment_count > 0", videoID).
			UpdateColumn("comment_count", gorm.Expr("comment_count - 1")).Error
	})
}

// ListByVideoID 按视频查询评论，按创建时间倒序。
func (r *commentRepository) ListByVideoID(ctx context.Context, videoID uint64) ([]*model.Comment, error) {
	var list []*model.Comment
	// 1. 按视频过滤并按创建时间倒序（软删记录由 GORM 自动排除）
	err := r.db.WithContext(ctx).
		Where("video_id = ?", videoID).
		Order("created_at DESC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}
