package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mini-tiktok/config"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ObjectStorage 通用对象存储接口（入参见 types.go）
type ObjectStorage interface {
	// PutObject 上传文件流
	PutObject(ctx context.Context, input PutObjectInput) (*PutObjectOutput, error)
	// FPutObject 上传本地文件
	FPutObject(ctx context.Context, input FPutObjectInput) (*PutObjectOutput, error)
	// GetObject 获取文件流（调用方需负责 Close）
	GetObject(ctx context.Context, input GetObjectInput) (io.ReadCloser, error)
	// RemoveObject 删除单个文件
	RemoveObject(ctx context.Context, input RemoveObjectInput) error
	// PresignedGetObject 生成临时下载/访问链接
	PresignedGetObject(ctx context.Context, input PresignedInput) (*url.URL, error)
	// PresignedPutObject 生成前端直传预签名链接
	PresignedPutObject(ctx context.Context, input PresignedInput) (*url.URL, error)
}

// minioStorage MinIO 对象存储实现；初始化时确保 Bucket 存在。
type minioStorage struct {
	client *minio.Client
	cfg    config.MinioConfig
}

func NewMinIOStorage(ctx context.Context, cfg config.MinioConfig) (ObjectStorage, error) {
	// 1. 校验必要配置
	if cfg.Endpoint == "" || cfg.Bucket == "" {
		return nil, errors.New("minio endpoint and bucket are required")
	}

	// 2. 创建 MinIO 客户端
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.SSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("init minio client failed: %w", err)
	}

	// 3. 检查并按需创建 Bucket
	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("check bucket exists failed: %w", err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil {
			return nil, fmt.Errorf("create bucket %s failed: %w", cfg.Bucket, err)
		}
	}

	return &minioStorage{client: client, cfg: cfg}, nil
}

// PutObject 将内存/流式数据上传到对象存储。
func (m *minioStorage) PutObject(ctx context.Context, input PutObjectInput) (*PutObjectOutput, error) {
	// 1. 校验必填参数
	if input.ObjectName == "" || input.Reader == nil {
		return nil, errors.New("objectName and reader are required")
	}

	// 2. 解析 Bucket 与 Content-Type
	bucket := m.resolveBucket(input.BucketName)
	contentType := input.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// 3. 执行上传并组装返回
	info, err := m.client.PutObject(ctx, bucket, input.ObjectName, input.Reader, input.ObjectSize, minio.PutObjectOptions{
		ContentType:  contentType,
		UserMetadata: input.UserMetadata,
	})
	if err != nil {
		return nil, fmt.Errorf("minio put object %s/%s failed: %w", bucket, input.ObjectName, err)
	}

	return &PutObjectOutput{
		Bucket: bucket,
		Key:    info.Key,
		URL:    m.buildObjectURL(bucket, info.Key),
		ETag:   info.ETag,
		Size:   info.Size,
	}, nil
}

// FPutObject 将本地文件上传到对象存储。
func (m *minioStorage) FPutObject(ctx context.Context, input FPutObjectInput) (*PutObjectOutput, error) {
	// 1. 校验必填参数
	if input.ObjectName == "" || input.FilePath == "" {
		return nil, errors.New("objectName and filePath are required")
	}

	// 2. 解析 Bucket 与 Content-Type
	bucket := m.resolveBucket(input.BucketName)
	contentType := input.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	// 3. 执行本地文件上传并组装返回
	info, err := m.client.FPutObject(ctx, bucket, input.ObjectName, input.FilePath, minio.PutObjectOptions{
		ContentType:  contentType,
		UserMetadata: input.UserMetadata,
	})
	if err != nil {
		return nil, fmt.Errorf("minio fput object %s/%s failed: %w", bucket, input.ObjectName, err)
	}

	return &PutObjectOutput{
		Bucket: bucket,
		Key:    info.Key,
		URL:    m.buildObjectURL(bucket, info.Key),
		ETag:   info.ETag,
		Size:   info.Size,
	}, nil
}

// GetObject 下载对象并返回可读流（调用方负责 Close）。
func (m *minioStorage) GetObject(ctx context.Context, input GetObjectInput) (io.ReadCloser, error) {
	// 1. 校验对象名
	if input.ObjectName == "" {
		return nil, errors.New("objectName is required")
	}

	// 2. 获取对象流
	bucket := m.resolveBucket(input.BucketName)
	obj, err := m.client.GetObject(ctx, bucket, input.ObjectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("minio get object %s/%s failed: %w", bucket, input.ObjectName, err)
	}

	// 3. Stat 确认对象存在，否则关闭并返回错误
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		return nil, fmt.Errorf("minio stat object %s/%s failed: %w", bucket, input.ObjectName, err)
	}
	return obj, nil
}

// RemoveObject 删除单个对象。
func (m *minioStorage) RemoveObject(ctx context.Context, input RemoveObjectInput) error {
	// 1. 校验对象名
	if input.ObjectName == "" {
		return errors.New("objectName is required")
	}

	// 2. 执行删除
	bucket := m.resolveBucket(input.BucketName)
	if err := m.client.RemoveObject(ctx, bucket, input.ObjectName, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("minio remove object %s/%s failed: %w", bucket, input.ObjectName, err)
	}
	return nil
}

// PresignedGetObject 生成临时下载/访问预签名 URL。
func (m *minioStorage) PresignedGetObject(ctx context.Context, input PresignedInput) (*url.URL, error) {
	// 1. 校验对象名
	if input.ObjectName == "" {
		return nil, errors.New("objectName is required")
	}

	// 2. 解析 Bucket 与有效期（默认 15 分钟）
	bucket := m.resolveBucket(input.BucketName)
	expires := input.Expires
	if expires <= 0 {
		expires = 15 * time.Minute
	}

	// 3. 生成预签名 GET URL
	u, err := m.client.PresignedGetObject(ctx, bucket, input.ObjectName, expires, url.Values{})
	if err != nil {
		return nil, fmt.Errorf("minio presigned get %s/%s failed: %w", bucket, input.ObjectName, err)
	}
	return u, nil
}

// PresignedPutObject 生成前端直传用的预签名 PUT URL。
func (m *minioStorage) PresignedPutObject(ctx context.Context, input PresignedInput) (*url.URL, error) {
	// 1. 校验对象名
	if input.ObjectName == "" {
		return nil, errors.New("objectName is required")
	}

	// 2. 解析 Bucket 与有效期（默认 15 分钟）
	bucket := m.resolveBucket(input.BucketName)
	expires := input.Expires
	if expires <= 0 {
		expires = 15 * time.Minute
	}

	// 3. 生成预签名 PUT URL
	u, err := m.client.PresignedPutObject(ctx, bucket, input.ObjectName, expires)
	if err != nil {
		return nil, fmt.Errorf("minio presigned put %s/%s failed: %w", bucket, input.ObjectName, err)
	}
	return u, nil
}

// resolveBucket 优先使用入参 Bucket，否则回落到配置默认值。
func (m *minioStorage) resolveBucket(bucket string) string {
	if bucket != "" {
		return bucket
	}
	return m.cfg.Bucket
}

// buildObjectURL 拼接公开访问地址。
func (m *minioStorage) buildObjectURL(bucket, objectName string) string {
	objectName = strings.TrimPrefix(objectName, "/")
	scheme := "http"
	if m.cfg.SSL {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/%s/%s", scheme, m.cfg.PublicHost(), bucket, objectName)
}
