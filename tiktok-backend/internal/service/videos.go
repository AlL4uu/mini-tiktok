package service

import (
	"context"
	"fmt"
	"io"
	"mini-tiktok/internal/cache"
	"mini-tiktok/internal/dto"
	"mini-tiktok/internal/model"
	kafkapkg "mini-tiktok/internal/pkg/kafka"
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
	FollowFeed(ctx context.Context, latestTime int64, viewerID uint64) (*dto.FeedResp, error)
	PublishList(ctx context.Context, authorID, viewerID uint64) ([]dto.VideoItem, error)
}

// videoService 视频业务服务（投稿/Feed/作品列表）；启动时探测 ffmpeg。
type videoService struct {
	store           storage.ObjectStorage
	repo            repository.VideoRepository
	favRepo         repository.FavoriteRepository
	followRepo      repository.RelationRepository
	userCache       *cache.UserCache
	videoCache      *cache.VideoCache
	interact        *cache.InteractionCache
	producer        *kafkapkg.Producer
	searchSyncTopic string
	hasFFmpeg       bool // 启动时 LookPath 一次；未安装则跳过抽帧，避免每次白跑 exec
}

func NewVideoService(
	store storage.ObjectStorage,
	repo repository.VideoRepository,
	favRepo repository.FavoriteRepository,
	followRepo repository.RelationRepository,
	userCache *cache.UserCache,
	videoCache *cache.VideoCache,
	interact *cache.InteractionCache,
	producer *kafkapkg.Producer,
	searchSyncTopic string,
) VideoService {
	_, err := exec.LookPath("ffmpeg")
	return &videoService{
		store:           store,
		repo:            repo,
		favRepo:         favRepo,
		followRepo:      followRepo,
		userCache:       userCache,
		videoCache:      videoCache,
		interact:        interact,
		producer:        producer,
		searchSyncTopic: searchSyncTopic,
		hasFFmpeg:       err == nil,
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
	// 7. 入热度榜（时间偏置分），否则无人互动时 Feed 看不到新稿
	if s.interact != nil {
		if err := s.interact.AddToHotRank(ctx, video.ID, cache.HotRankScore(video.CreatedAt, 0, 0)); err != nil {
			return nil, fmt.Errorf("add hot rank: %w", err)
		}
	}

	// 异步同步 ES：发 Kafka，失败只打日志，不阻断投稿。
	authorUsername := ""
	if s.userCache != nil {
		if authors, getErr := s.userCache.BatchGet(ctx, []uint64{req.AuthorID}); getErr == nil {
			if a, ok := authors[req.AuthorID]; ok {
				authorUsername = a.Username
			}
		}
	}
	publishSearchSync(ctx, s.producer, s.searchSyncTopic, newVideoSearchSync(
		video.ID, video.AuthorID, video.Title, authorUsername,
	))

	return &dto.PublishResp{
		VideoID:  video.ID,
		PlayURL:  playURL,
		CoverURL: coverURL,
	}, nil
}

// PublishList 返回指定作者的投稿列表，并填充观众的点赞与关注状态。
func (s *videoService) PublishList(ctx context.Context, authorID, viewerID uint64) ([]dto.VideoItem, error) {
	videos, err := s.repo.GetVideosByAuthorID(ctx, authorID)
	if err != nil {
		return nil, fmt.Errorf("get videos by author id: %w", err)
	}
	ids := make([]uint64, 0, len(videos))
	for _, v := range videos {
		ids = append(ids, v.ID)
	}
	return assembleVideoItems(ctx, s.videoCache, s.userCache, s.interact, s.followRepo, ids, viewerID, false)
}

// Feed 按热度榜分页拉取推荐流；latestTime 复用为 ZSET offset（0=首页）。
func (s *videoService) Feed(ctx context.Context, latestTime int64, viewerID uint64) (*dto.FeedResp, error) {
	offset := latestTime
	if offset < 0 {
		offset = 0
	}

	videoIDs, err := s.interact.ListHotVideoIDs(ctx, offset, int64(repository.FeedPageSize))
	if err != nil {
		return nil, fmt.Errorf("list hot video ids: %w", err)
	}

	out, err := assembleVideoItems(ctx, s.videoCache, s.userCache, s.interact, s.followRepo, videoIDs, viewerID, false)
	if err != nil {
		return nil, err
	}

	nextTime := int64(0)
	if len(videoIDs) >= repository.FeedPageSize {
		nextTime = offset + int64(len(videoIDs))
	}
	return &dto.FeedResp{
		NextTime:  nextTime,
		HasMore:   nextTime > 0,
		VideoList: out,
	}, nil
}

// FollowFeed 关注信息流：关注列表 → 多作者视频按时间倒序 → assemble。
// latestTime 为上一页最后一条的 created_at 毫秒时间戳（首页传 0）。
func (s *videoService) FollowFeed(ctx context.Context, latestTime int64, viewerID uint64) (*dto.FeedResp, error) {
	if viewerID == 0 {
		return &dto.FeedResp{VideoList: []dto.VideoItem{}}, nil
	}

	authorIDs, err := s.followRepo.ListFollowingIDs(ctx, viewerID)
	if err != nil {
		return nil, fmt.Errorf("list following ids: %w", err)
	}
	if len(authorIDs) == 0 {
		return &dto.FeedResp{VideoList: []dto.VideoItem{}}, nil
	}

	var before time.Time
	if latestTime > 0 {
		before = time.UnixMilli(latestTime)
	}
	videos, err := s.repo.ListByAuthorIDs(ctx, authorIDs, before, repository.FeedPageSize)
	if err != nil {
		return nil, fmt.Errorf("list videos by authors: %w", err)
	}

	ids := make([]uint64, 0, len(videos))
	for _, v := range videos {
		ids = append(ids, v.ID)
	}
	out, err := assembleVideoItems(ctx, s.videoCache, s.userCache, s.interact, s.followRepo, ids, viewerID, true)
	if err != nil {
		return nil, err
	}

	nextTime := int64(0)
	if len(videos) >= repository.FeedPageSize {
		nextTime = videos[len(videos)-1].CreatedAt.UnixMilli()
	}
	return &dto.FeedResp{
		NextTime:  nextTime,
		HasMore:   nextTime > 0,
		VideoList: out,
	}, nil
}

// ======================================== 辅助函数 ========================================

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
