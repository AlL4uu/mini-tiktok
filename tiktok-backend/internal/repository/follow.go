package repository

import (
	"context"
	"mini-tiktok/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// FollowRepository 关注读写（写：事务维护 follows + 计数；读：批量 is_follow / 关粉列表）
type RelationRepository interface {
	Follow(ctx context.Context, userID, toUserID uint64) error
	Unfollow(ctx context.Context, userID, toUserID uint64) error
	// GetFollowedUserIDs 返回 viewer 在 targetUserIDs 中已关注的集合；游客或空列表不查库
	GetFollowedUserIDs(ctx context.Context, viewerID uint64, targetUserIDs []uint64) (map[uint64]bool, error)
	// ListFollowingIDs 某用户关注的人，按关注时间倒序
	ListFollowingIDs(ctx context.Context, userID uint64) ([]uint64, error)
	// ListFollowerIDs 某用户的粉丝，按关注时间倒序
	ListFollowerIDs(ctx context.Context, userID uint64) ([]uint64, error)
}

// followRepository 关注读写（写：事务维护 follows + 计数；读：批量 is_follow / 关粉列表）。
type relationRepository struct {
	db *gorm.DB
}

func NewRelationRepository(db *gorm.DB) RelationRepository {
	return &relationRepository{db: db}
}

// GetFollowedUserIDs 返回观众在给定用户列表中已关注的集合。
func (r *relationRepository) GetFollowedUserIDs(ctx context.Context, viewerID uint64, targetUserIDs []uint64) (map[uint64]bool, error) {
	// 游客或空列表不查库
	if viewerID == 0 || len(targetUserIDs) == 0 {
		return map[uint64]bool{}, nil
	}
	var ids []uint64
	// 1. 批量捞出已关注的 to_user_id
	err := r.db.WithContext(ctx).Model(&model.Follow{}).
		Where("user_id = ? AND to_user_id IN ?", viewerID, targetUserIDs).
		Pluck("to_user_id", &ids).Error
	if err != nil {
		return nil, err
	}
	// 2. 转成 map 便于 O(1) 判断 is_follow
	out := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// ListFollowingIDs 返回某用户关注的人 ID，按关注时间倒序。
func (r *relationRepository) ListFollowingIDs(ctx context.Context, userID uint64) ([]uint64, error) {
	if userID == 0 {
		return nil, nil
	}
	var ids []uint64
	err := r.db.WithContext(ctx).Model(&model.Follow{}).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Pluck("to_user_id", &ids).Error
	return ids, err
}

// ListFollowerIDs 返回某用户的粉丝 ID，按关注时间倒序。
func (r *relationRepository) ListFollowerIDs(ctx context.Context, userID uint64) ([]uint64, error) {
	if userID == 0 {
		return nil, nil
	}
	var ids []uint64
	err := r.db.WithContext(ctx).Model(&model.Follow{}).
		Where("to_user_id = ?", userID).
		Order("created_at DESC").
		Pluck("user_id", &ids).Error
	return ids, err
}

// Follow 关注：事务内插入 follows 并同步双方计数。
func (r *relationRepository) Follow(ctx context.Context, userID, toUserID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 插入关注关系；撞上唯一约束时静默跳过
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&model.Follow{
			UserID:   userID,
			ToUserID: toUserID,
		})
		if res.Error != nil {
			return res.Error
		}
		// 2. 只有真正插入成功才加计数
		if res.RowsAffected != 1 {
			return nil
		}
		// 3. 关注者 follow_count +1
		if err := tx.Model(&model.User{}).
			Where("id = ?", userID).
			UpdateColumn("follow_count", gorm.Expr("follow_count + 1")).Error; err != nil {
			return err
		}
		// 4. 被关注者 follower_count +1
		return tx.Model(&model.User{}).
			Where("id = ?", toUserID).
			UpdateColumn("follower_count", gorm.Expr("follower_count + 1")).Error
	})
}

// Unfollow 取消关注：事务内物理删除 follows 并同步双方计数。
func (r *relationRepository) Unfollow(ctx context.Context, userID, toUserID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 物理删除关注关系
		res := tx.Where("user_id = ? AND to_user_id = ?", userID, toUserID).Delete(&model.Follow{})
		if res.Error != nil {
			return res.Error
		}
		// 2. 只有确实删掉一条才扣计数
		if res.RowsAffected != 1 {
			return nil
		}
		// 3. 关注者 follow_count -1（带 >0 防下溢）
		if err := tx.Model(&model.User{}).
			Where("id = ? AND follow_count > 0", userID).
			UpdateColumn("follow_count", gorm.Expr("follow_count - 1")).Error; err != nil {
			return err
		}
		// 4. 被关注者 follower_count -1（带 >0 防下溢）
		return tx.Model(&model.User{}).
			Where("id = ? AND follower_count > 0", toUserID).
			UpdateColumn("follower_count", gorm.Expr("follower_count - 1")).Error
	})
}
