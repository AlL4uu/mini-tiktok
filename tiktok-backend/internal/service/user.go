package service

import (
	"context"
	"errors"
	"fmt"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/pkg/jwt"
	"mini-tiktok/internal/repository"

	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserExists         = errors.New("username already exists")
	ErrUserAndPwdRequired = errors.New("username and password are required")
	// ErrAuthFailed 用户名不存在或密码错误共用，避免被用来枚举用户名
	ErrAuthFailed   = errors.New("invalid username or password")
	ErrUserNotFound = errors.New("user not found")
)

type UserService interface {
	RegisterUser(ctx context.Context, req *dto.RegisterReq) (*dto.AuthResp, error)
	LoginUser(ctx context.Context, req *dto.LoginReq) (*dto.AuthResp, error)
	// GetUserInfo targetUserID=要查看的用户；viewerUserID=当前登录用户（0=游客）
	GetUserInfo(ctx context.Context, targetUserID, viewerUserID uint64) (*dto.UserInfoResp, error)
}

// userService 用户业务服务（注册/登录/资料）。
type userService struct {
	repo       repository.UserRepository
	followRepo repository.RelationRepository
	userCache  *cache.UserCache

	jwtSecret string
	tokenTTL  time.Duration
}

func NewUserService(
	repo repository.UserRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,

	jwtSecret string,
	tokenTTL time.Duration,
) UserService {
	return &userService{
		repo:       repo,
		followRepo: followRepo,
		userCache:  userCache,
		jwtSecret:  jwtSecret,
		tokenTTL:   tokenTTL,
	}
}

// RegisterUser 注册新用户并直接签发登录 Token。
func (s *userService) RegisterUser(ctx context.Context, req *dto.RegisterReq) (*dto.AuthResp, error) {
	// 1. 校验用户名与密码非空
	if req.Username == "" || req.Password == "" {
		return nil, ErrUserAndPwdRequired
	}

	// 2. 检查用户名是否已被占用
	_, err := s.repo.GetByUsername(ctx, req.Username)
	if err == nil {
		return nil, ErrUserExists
	}
	if !errors.Is(err, repository.ErrUserNotFound) {
		return nil, fmt.Errorf("check username error: %w", err)
	}

	// 3. 对密码做 bcrypt 哈希
	hashedPwd, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password error: %w", err)
	}

	// 4. 组装用户模型并填充默认头像
	user := &model.User{
		Username:     req.Username,
		PasswordHash: string(hashedPwd),
		Avatar:       "https://api.dicebear.com/7.x/avataaars/svg?seed=" + req.Username,
	}

	// 5. 落库；并发重名由唯一索引拦截后映射为「用户已存在」
	if err := s.repo.CreateUser(ctx, user); err != nil {
		if errors.Is(err, repository.ErrDuplicateUsername) {
			return nil, ErrUserExists
		}
		return nil, fmt.Errorf("create user error: %w", err)
	}

	if s.userCache != nil {
		_ = s.userCache.Delete(ctx, user.ID)
	}

	// 6. 注册成功后直接签发 Token，免去再次登录
	token, err := jwt.GenerateToken(s.jwtSecret, s.tokenTTL, user.ID)
	if err != nil {
		return nil, fmt.Errorf("generate token error: %w", err)
	}

	return &dto.AuthResp{
		UserID: user.ID,
		Token:  token,
	}, nil
}

// LoginUser 校验凭据并签发登录 Token。
func (s *userService) LoginUser(ctx context.Context, req *dto.LoginReq) (*dto.AuthResp, error) {
	// 1. 校验用户名与密码非空
	if req.Username == "" || req.Password == "" {
		return nil, ErrUserAndPwdRequired
	}

	// 2. 按用户名查用户；不存在统一返回 AuthFailed，避免枚举用户名
	user, err := s.repo.GetByUsername(ctx, req.Username)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrAuthFailed
		}
		return nil, fmt.Errorf("get user by username error: %w", err)
	}

	// 3. 校验密码；失败同样返回 AuthFailed
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrAuthFailed
	}

	// 4. 签发 Token
	token, err := jwt.GenerateToken(s.jwtSecret, s.tokenTTL, user.ID)
	if err != nil {
		return nil, fmt.Errorf("generate token error: %w", err)
	}

	return &dto.AuthResp{
		UserID: user.ID,
		Token:  token,
	}, nil
}

// GetUserInfo 查询目标用户资料，并附带观众对其的关注状态。
func (s *userService) GetUserInfo(ctx context.Context, targetUserID, viewerUserID uint64) (*dto.UserInfoResp, error) {
	// 1. 校验目标用户 ID
	if targetUserID == 0 {
		return nil, ErrUserNotFound
	}

	// 2. 主页需要实时计数字段：直查 MySQL（静态资料缓存不承载动态计数）
	user, err := s.repo.GetByID(ctx, targetUserID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user by id error: %w", err)
	}

	// 3. 查询观众是否已关注该用户（游客/空列表由仓库直接返回空 map）
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerUserID, []uint64{targetUserID})
	if err != nil {
		return nil, fmt.Errorf("check follow status: %w", err)
	}

	// 4. 组装响应
	return &dto.UserInfoResp{
		ID:             user.ID,
		Username:       user.Username,
		Avatar:         user.Avatar,
		FollowCount:    user.FollowCount,
		FollowerCount:  user.FollowerCount,
		TotalFavorited: user.TotalFavorited,
		IsFollow:       followMap[targetUserID],
	}, nil
}
