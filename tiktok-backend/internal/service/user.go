package service

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/pkg/jwt"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
	"mini-tiktok/internal/pkg/storage"
	"mini-tiktok/internal/repository"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const maxAvatarSize = 2 << 20 // 2MB

var (
	ErrUserExists         = errors.New("username already exists")
	ErrUserAndPwdRequired = errors.New("username and password are required")
	// ErrAuthFailed 用户名不存在或密码错误共用，避免被用来枚举用户名
	ErrAuthFailed   = errors.New("invalid username or password")
	ErrUserNotFound = errors.New("user not found")
	// ErrWrongOldPassword 改密时旧密码不正确
	ErrWrongOldPassword = errors.New("wrong old password")
	// ErrSamePassword 新旧密码相同
	ErrSamePassword = errors.New("new password same as old")
	// ErrInvalidAvatar 头像类型或大小不合法
	ErrInvalidAvatar = errors.New("invalid avatar")
)

type UserService interface {
	RegisterUser(ctx context.Context, req *dto.RegisterReq) (*dto.AuthResp, error)
	LoginUser(ctx context.Context, req *dto.LoginReq) (*dto.AuthResp, error)
	LogoutUser(ctx context.Context, userID uint64, jti string) error
	ChangePassword(ctx context.Context, userID uint64, req *dto.ChangePasswordReq) error
	// GetUserInfo targetUserID=要查看的用户；viewerUserID=当前登录用户（0=游客）
	GetUserInfo(ctx context.Context, targetUserID, viewerUserID uint64) (*dto.UserInfoResp, error)
	UpdateAvatar(ctx context.Context, userID uint64, req *dto.UpdateAvatarReq) (*dto.UpdateAvatarResp, error)
}

// userService 用户业务服务（注册/登录/资料）。
type userService struct {
	repo            repository.UserRepository
	followRepo      repository.RelationRepository
	userCache       *cache.UserCache
	sessions        *cache.AuthSession
	store           storage.ObjectStorage
	producer        *kafkapkg.Producer
	searchSyncTopic string
	jwtSecret       string
	tokenTTL        time.Duration
}

func NewUserService(
	repo repository.UserRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,
	sessions *cache.AuthSession,
	store storage.ObjectStorage,
	producer *kafkapkg.Producer,
	searchSyncTopic string,
	jwtSecret string,
	tokenTTL time.Duration,
) UserService {
	return &userService{
		repo:            repo,
		followRepo:      followRepo,
		userCache:       userCache,
		sessions:        sessions,
		store:           store,
		producer:        producer,
		searchSyncTopic: searchSyncTopic,
		jwtSecret:       jwtSecret,
		tokenTTL:        tokenTTL,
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

	// 异步同步 ES：发 Kafka，失败只打日志，不阻断注册。
	publishSearchSync(ctx, s.producer, s.searchSyncTopic, newUserSearchSync(user.ID, user.Username, user.Avatar))

	// 6. 注册成功后直接签发 Token，免去再次登录
	if s.userCache != nil {
		_ = s.userCache.Delete(ctx, user.ID)
	}

	return s.issueAuth(ctx, user.ID)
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
	return s.issueAuth(ctx, user.ID)
}

// LogoutUser 吊销当前 jti 对应的 Redis 会话。
func (s *userService) LogoutUser(ctx context.Context, userID uint64, jti string) error {
	if userID == 0 || jti == "" {
		return fmt.Errorf("invalid logout args")
	}
	if err := s.sessions.Revoke(ctx, userID, jti); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

// ChangePassword 校验旧密码、更新哈希，并吊销该用户全部 Redis 会话（踢全端）。
func (s *userService) ChangePassword(ctx context.Context, userID uint64, req *dto.ChangePasswordReq) error {
	if userID == 0 || req == nil {
		return fmt.Errorf("invalid change password args")
	}
	if req.OldPassword == "" || req.NewPassword == "" {
		return ErrUserAndPwdRequired
	}
	if req.OldPassword == req.NewPassword {
		return ErrSamePassword
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("get user by id error: %w", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		return ErrWrongOldPassword
	}

	hashedPwd, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password error: %w", err)
	}

	if err := s.repo.UpdatePasswordHash(ctx, userID, string(hashedPwd)); err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("update password error: %w", err)
	}

	// 密码已改：旧票全部作废，各端需重新登录
	if err := s.sessions.RevokeAll(ctx, userID); err != nil {
		return fmt.Errorf("revoke all sessions: %w", err)
	}
	return nil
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

// UpdateAvatar 校验 JPG/PNG 且 ≤2MB → MinIO → MySQL → 删缓存。
func (s *userService) UpdateAvatar(ctx context.Context, userID uint64, req *dto.UpdateAvatarReq) (*dto.UpdateAvatarResp, error) {
	if userID == 0 || req == nil || req.Reader == nil {
		return nil, ErrInvalidAvatar
	}
	ext, mime, ok := avatarFormat(req.ContentType, req.Filename)
	if !ok || req.Size <= 0 || req.Size > maxAvatarSize {
		return nil, ErrInvalidAvatar
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user: %w", err)
	}

	day := time.Now().Format("20060102")
	objectKey := fmt.Sprintf("avatars/%s/%s%s", day, uuid.NewString(), ext)
	out, err := s.store.PutObject(ctx, storage.PutObjectInput{
		ObjectName:  objectKey,
		Reader:      req.Reader,
		ObjectSize:  req.Size,
		ContentType: mime,
	})
	if err != nil {
		return nil, fmt.Errorf("upload avatar: %w", err)
	}

	if err := s.repo.UpdateAvatar(ctx, userID, out.URL); err != nil {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.store.RemoveObject(cleanCtx, storage.RemoveObjectInput{ObjectName: objectKey})
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("update avatar: %w", err)
	}

	if s.userCache != nil {
		_ = s.userCache.Delete(ctx, userID)
	}

	publishSearchSync(ctx, s.producer, s.searchSyncTopic, newUserSearchSync(user.ID, user.Username, out.URL))

	return &dto.UpdateAvatarResp{AvatarURL: out.URL}, nil
}

// issueAuth 签发 JWT 并写入 Redis 会话白名单。
func (s *userService) issueAuth(ctx context.Context, userID uint64) (*dto.AuthResp, error) {
	tok, err := jwt.GenerateToken(s.jwtSecret, s.tokenTTL, userID)
	if err != nil {
		return nil, fmt.Errorf("generate token error: %w", err)
	}

	if err := s.sessions.Create(ctx, tok.UserID, tok.JTI, tok.TTL); err != nil {
		// 会话写失败则登录不可用（否则发出的票无法被中间件认）
		return nil, fmt.Errorf("create auth session: %w", err)
	}

	return &dto.AuthResp{
		UserID: userID,
		Token:  tok.Signed,
	}, nil
}

// avatarFormat 仅允许 JPG/PNG；返回扩展名、规范化 MIME。
func avatarFormat(contentType, filename string) (ext, mime string, ok bool) {
	ct := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch ct {
	case "image/jpeg", "image/jpg":
		return ".jpg", "image/jpeg", true
	case "image/png":
		return ".png", "image/png", true
	}

	switch strings.ToLower(path.Ext(filename)) {
	case ".jpg", ".jpeg":
		return ".jpg", "image/jpeg", true
	case ".png":
		return ".png", "image/png", true
	}
	return "", "", false
}
