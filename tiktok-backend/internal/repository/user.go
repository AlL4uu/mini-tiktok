package repository

import (
	"context"
	"errors"
	"mini-tiktok/internal/model"

	"gorm.io/gorm"
)

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrDuplicateUsername = errors.New("duplicate username")
)

type UserRepository interface {
	CreateUser(ctx context.Context, user *model.User) error
	GetByUsername(ctx context.Context, username string) (*model.User, error)
	GetByID(ctx context.Context, id uint64) (*model.User, error)
	GetByIDs(ctx context.Context, ids []uint64) ([]*model.User, error)
	ListAfterID(ctx context.Context, afterID uint64, limit int) ([]*model.User, error)
	UpdatePasswordHash(ctx context.Context, userID uint64, passwordHash string) error
	UpdateAvatar(ctx context.Context, userID uint64, avatarURL string) error
}

// userRepository 用户表访问。
type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) UserRepository {
	return &userRepository{
		db: db,
	}
}

// CreateUser 插入新用户，用户名冲突时返回 ErrDuplicateUsername。
func (repo *userRepository) CreateUser(ctx context.Context, user *model.User) error {
	// 1. 写入 users 表
	err := repo.db.WithContext(ctx).Create(user).Error
	if err != nil {
		// 并发下两个请求都过了「查重」，第二个会被 uk_username 拦住（MySQL 1062）
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrDuplicateUsername
		}
		return err
	}
	return nil
}

// GetByUsername 按用户名查询用户。
func (repo *userRepository) GetByUsername(ctx context.Context, username string) (*model.User, error) {
	var user model.User
	// 1. 按 username 查唯一用户
	res := repo.db.WithContext(ctx).
		Where("username = ?", username).
		First(&user)

	if res.Error != nil {
		// 2. 未找到映射为业务错误
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, res.Error
	}

	return &user, nil
}

// GetByID 按主键查询用户。
func (repo *userRepository) GetByID(ctx context.Context, id uint64) (*model.User, error) {
	var user model.User
	// 1. 按主键查询
	res := repo.db.WithContext(ctx).First(&user, id)
	if res.Error != nil {
		// 2. 未找到映射为业务错误
		if errors.Is(res.Error, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, res.Error
	}
	return &user, nil
}

// GetByIDs 批量按 ID 查询用户。
func (repo *userRepository) GetByIDs(ctx context.Context, ids []uint64) ([]*model.User, error) {
	// 空列表直接返回，避免无效 IN ()
	if len(ids) == 0 {
		return nil, nil
	}
	var users []*model.User
	err := repo.db.WithContext(ctx).Where("id IN ?", ids).Find(&users).Error
	return users, err
}

// ListAfterID 按主键游标分页列出用户（ES 冷启动灌库用）。
func (repo *userRepository) ListAfterID(ctx context.Context, afterID uint64, limit int) ([]*model.User, error) {
	if limit <= 0 {
		return nil, nil
	}
	var users []*model.User
	err := repo.db.WithContext(ctx).
		Where("id > ?", afterID).
		Order("id ASC").
		Limit(limit).
		Find(&users).Error
	return users, err
}

// UpdatePasswordHash 更新用户密码哈希；影响行数为 0 时视为用户不存在。
func (repo *userRepository) UpdatePasswordHash(ctx context.Context, userID uint64, passwordHash string) error {
	res := repo.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID).
		Update("password_hash", passwordHash)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}

// UpdateAvatar 更新用户头像 URL；影响行数为 0 时视为用户不存在。
func (repo *userRepository) UpdateAvatar(ctx context.Context, userID uint64, avatarURL string) error {
	res := repo.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID).
		Update("avatar", avatarURL)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrUserNotFound
	}
	return nil
}
