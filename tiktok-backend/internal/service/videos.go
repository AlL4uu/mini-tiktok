package service

import (
	"context"
	"fmt"
	"io"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	"mini-tiktok/internal/pkg/storage"
	"mini-tiktok/internal/repository"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

type VideoService interface {
	PublishVideo(ctx context.Context, req dto.PublishReq) (*dto.PublishResp, error)
	Feed(ctx context.Context, latestTime int64, viewerID uint64) (*dto.FeedResp, error)
	PublishList(ctx context.Context, authorID, viewerID uint64) ([]dto.VideoItem, error)
}

// videoService 视频业务服务（投稿/Feed/作品列表）；启动时探测 ffmpeg。
type videoService struct {
	store      storage.ObjectStorage
	repo       repository.VideoRepository
	favRepo    repository.FavoriteRepository
	followRepo repository.RelationRepository
	userCache  *cache.UserCache
	videoCache *cache.VideoCache
	interact   *cache.InteractionCache
	hasFFmpeg  bool // 启动时 LookPath 一次；未安装则跳过抽帧，避免每次白跑 exec
}

func NewVideoService(
	store storage.ObjectStorage,
	repo repository.VideoRepository,
	favRepo repository.FavoriteRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
) VideoService {
	_, err := exec.LookPath("ffmpeg")
	return &videoService{
		store:      store,
		repo:       repo,
		favRepo:    favRepo,
		followRepo: followRepo,
		userCache:  userCache,
		videoCache: videoCache,
		interact:   interact,
		hasFFmpeg:  err == nil,
	}
}

// PublishVideo 投稿：落临时文件 → 上传视频 → 抽帧/封面 → 写库；库失败则尽量清理已传对象。
func (s *videoService) PublishVideo(ctx context.Context, req dto.PublishReq) (*dto.PublishResp, error) {
	// 1. 校验投稿必填字段
	if req.AuthorID == 0 || req.Title == "" || req.VideoReader == nil {
		return nil, fmt.Errorf("invalid publish request")
	}

	// 2. Reader 只能读一次：先落到临时文件，供上传与 ffmpeg 复用
	videoPath, err := saveReaderToTemp(req.VideoReader, "tiktok-vid-*.mp4")
	if err != nil {
		return nil, fmt.Errorf("save video temp file: %w", err)
	}
	defer os.Remove(videoPath)

	// 按日期与 UUID 生成对象存储 key
	day := time.Now().Format("20060102")
	id := uuid.NewString()
	videoKey := fmt.Sprintf("videos/%s/%s.mp4", day, id)
	coverKey := fmt.Sprintf("covers/%s/%s.jpg", day, id)

	contentType := req.VideoContentType
	if contentType == "" {
		contentType = "video/mp4"
	}

	// 3. 先上传视频到对象存储
	videoOut, err := s.store.FPutObject(ctx, storage.FPutObjectInput{
		ObjectName:  videoKey,
		FilePath:    videoPath,
		ContentType: contentType,
	})
	if err != nil {
		return nil, fmt.Errorf("upload video: %w", err)
	}
	playURL := videoOut.URL

	// 4. 处理封面：优先客户端上传；否则有 ffmpeg 时抽帧；失败则 cover_url 为空仍允许投稿成功
	coverURL := ""
	coverUploadedKey := ""
	if req.CoverReader != nil && req.CoverSize > 0 {
		coverCT := req.CoverContentType
		if coverCT == "" {
			coverCT = "image/jpeg"
		}
		out, upErr := s.store.PutObject(ctx, storage.PutObjectInput{
			ObjectName:  coverKey,
			Reader:      req.CoverReader,
			ObjectSize:  req.CoverSize,
			ContentType: coverCT,
		})
		if upErr == nil {
			coverURL = out.URL
			coverUploadedKey = coverKey
		}
	} else if s.hasFFmpeg {
		if coverPath, extErr := extractCoverJPEG(ctx, videoPath); extErr == nil {
			defer os.Remove(coverPath)
			out, upErr := s.store.FPutObject(ctx, storage.FPutObjectInput{
				ObjectName:  coverKey,
				FilePath:    coverPath,
				ContentType: "image/jpeg",
			})
			if upErr == nil {
				coverURL = out.URL
				coverUploadedKey = coverKey
			}
		}
	}

	// 5. 写入视频记录
	video := &model.Video{
		AuthorID: req.AuthorID,
		PlayURL:  playURL,
		CoverURL: coverURL,
		Title:    req.Title,
	}
	if err := s.repo.CreateVideo(ctx, video); err != nil {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		// DB 失败时尽量删除已上传对象，避免孤儿文件
		_ = s.store.RemoveObject(cleanCtx, storage.RemoveObjectInput{ObjectName: videoKey})
		if coverUploadedKey != "" {
			_ = s.store.RemoveObject(cleanCtx, storage.RemoveObjectInput{ObjectName: coverUploadedKey})
		}
		return nil, fmt.Errorf("create video record: %w", err)
	}

	// 6. 写库成功后失效视频静态缓存（新稿通常无旧缓存，防御旁路残留）
	if s.videoCache != nil {
		_ = s.videoCache.Del(ctx, video.ID)
	}

	return &dto.PublishResp{
		VideoID:  video.ID,
		PlayURL:  playURL,
		CoverURL: coverURL,
	}, nil
}

// PublishList 返回指定作者的投稿列表，并填充观众的点赞与关注状态。
func (s *videoService) PublishList(ctx context.Context, authorID, viewerID uint64) ([]dto.VideoItem, error) {
	// 1. 查询该作者的全部视频
	videos, err := s.repo.GetVideosByAuthorID(ctx, authorID)
	if err != nil {
		return nil, fmt.Errorf("get videos by author id: %w", err)
	}

	// 2. 查询作者资料
	authorById, err := s.userCache.BatchGet(ctx, []uint64{authorID})
	if err != nil {
		return nil, fmt.Errorf("get user by id: %w", err)
	}

	// 3. 查询观众是否已关注该作者
	videoIDs := make([]uint64, 0, len(videos))
	for _, v := range videos {
		videoIDs = append(videoIDs, v.ID)
	}
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, []uint64{authorID})
	if err != nil {
		return nil, fmt.Errorf("get follow state: %w", err)
	}

	// 4. Redis：观众是否已赞 + 实时点赞/评论计数
	likedMap, err := s.interact.BatchIsLiked(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list liked videos: %w", err)
	}
	statsByID, err := s.interact.BatchGetStats(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list video stats: %w", err)
	}

	// 5. 组装 VideoItem 列表
	out := make([]dto.VideoItem, 0, len(videos))
	for _, v := range videos {
		var userProfile *cache.UserProfileCache
		if p, ok := authorById[v.AuthorID]; ok {
			userProfile = &p
		}
		out = append(out, toVideoItem(v, userProfile, likedMap[v.ID], followMap[v.AuthorID], statsByID[v.ID]))
	}
	return out, nil
}

// Feed 按时间游标拉取推荐流，并批量填充作者信息。
func (s *videoService) Feed(ctx context.Context, latestTime int64, viewerID uint64) (*dto.FeedResp, error) {
	// 1. 确定时间游标；未传则从当前时间开始
	cursor := time.Now()
	if latestTime > 0 {
		cursor = time.UnixMilli(latestTime)
	}

	// 2. 按游标查询一页视频
	videos, err := s.repo.GetVideosByLastTime(ctx, cursor)
	if err != nil {
		return nil, fmt.Errorf("list feed videos: %w", err)
	}

	if len(videos) == 0 {
		return &dto.FeedResp{
			NextTime:  0,
			HasMore:   false,
			VideoList: []dto.VideoItem{},
		}, nil
	}

	// 3. 收集去重后的作者 ID / 视频 ID，批量查用户与关系，避免 N+1
	authorIDs := make([]uint64, 0, len(videos))
	videoIDs := make([]uint64, 0, len(videos))
	seen := make(map[uint64]struct{}, len(videos))
	for _, v := range videos {
		videoIDs = append(videoIDs, v.ID)
		if _, ok := seen[v.AuthorID]; ok {
			continue
		}
		seen[v.AuthorID] = struct{}{}
		authorIDs = append(authorIDs, v.AuthorID)
	}

	authorByID, err := s.userCache.BatchGet(ctx, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list feed authors: %w", err)
	}

	likedMap, err := s.interact.BatchIsLiked(ctx, viewerID, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer likes: %w", err)
	}
	statsByID, err := s.interact.BatchGetStats(ctx, videoIDs)
	if err != nil {
		return nil, fmt.Errorf("list video stats: %w", err)
	}
	followMap, err := s.followRepo.GetFollowedUserIDs(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, fmt.Errorf("list viewer follows: %w", err)
	}

	// 4. 组装列表并计算下一页游标
	out := make([]dto.VideoItem, 0, len(videos))
	for _, v := range videos {
		var userProfile *cache.UserProfileCache
		if p, ok := authorByID[v.AuthorID]; ok {
			userProfile = &p
		}
		out = append(out, toVideoItem(v, userProfile, likedMap[v.ID], followMap[v.AuthorID], statsByID[v.ID]))
	}

	return &dto.FeedResp{
		NextTime:  out[len(out)-1].CreatedAt,
		HasMore:   len(out) >= repository.FeedPageSize,
		VideoList: out,
	}, nil
}

// ======================================== 辅助函数 ========================================

// toVideoItem 将视频与作者资料组装为前端所需的 VideoItem。
func toVideoItem(v *model.Video, author *cache.UserProfileCache, liked, isFollow bool, stats cache.VideoStats) dto.VideoItem {
	item := dto.VideoItem{
		ID:            v.ID,
		Author:        dto.VideoAuthor{ID: v.AuthorID},
		PlayURL:       v.PlayURL,
		CoverURL:      v.CoverURL,
		Title:         v.Title,
		FavoriteCount: stats.FavoriteCount,
		CommentCount:  stats.CommentCount,
		IsFavorite:    liked,
		CreatedAt:     v.CreatedAt.UnixMilli(),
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

// saveReaderToTemp 将 Reader 内容写入临时文件并返回路径。
func saveReaderToTemp(r io.Reader, pattern string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	path := f.Name()
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// extractCoverJPEG 用 ffmpeg 从视频抽一帧封面：先尝试 1s，失败再试 0s。
func extractCoverJPEG(parentCtx context.Context, videoPath string) (string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 30*time.Second)
	defer cancel()

	coverPath := filepath.Join(os.TempDir(), fmt.Sprintf("tiktok-cover-%s.jpg", uuid.NewString()))
	try := func(ss string) error {
		cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-ss", ss, "-i", videoPath, "-vframes", "1", "-q:v", "2", coverPath)
		cmd.Stdout = nil
		cmd.Stderr = nil
		return cmd.Run()
	}
	// 先抽第 1 秒；失败则回退到第 0 秒
	if err := try("00:00:01"); err != nil {
		if err2 := try("00:00:00"); err2 != nil {
			_ = os.Remove(coverPath)
			return "", err2
		}
	}
	return coverPath, nil
}
