package storage

import (
	"io"
	"time"
)

// PutObjectInput 流式上传入参
type PutObjectInput struct {
	BucketName   string            // 可选：为空时使用配置中的默认 Bucket
	ObjectName   string            // 必填：对象存储路径（Key）
	Reader       io.Reader         // 必填：文件数据流
	ObjectSize   int64             // 必填：文件字节大小（未知传 -1）
	ContentType  string            // 可选：MIME 类型，默认 application/octet-stream
	UserMetadata map[string]string // 可选：自定义元数据
}

// FPutObjectInput 本地文件上传入参
type FPutObjectInput struct {
	BucketName   string            // 可选：为空时使用默认 Bucket
	ObjectName   string            // 必填：对象存储路径（Key）
	FilePath     string            // 必填：本地文件路径
	ContentType  string            // 可选：MIME 类型
	UserMetadata map[string]string // 可选：自定义元数据
}

// PutObjectOutput 上传返回结果
type PutObjectOutput struct {
	Bucket string // 实际存入的 Bucket
	Key    string // 对象 Key
	URL    string // 拼接后的访问地址（适用于公开桶）
	ETag   string // 文件校验标识
	Size   int64  // 实际上传字节数
}

// GetObjectInput 下载入参
type GetObjectInput struct {
	BucketName string // 可选：为空时使用默认 Bucket
	ObjectName string // 必填：对象 Key
}

// RemoveObjectInput 删除入参
type RemoveObjectInput struct {
	BucketName string // 可选：为空时使用默认 Bucket
	ObjectName string // 必填：对象 Key
}

// PresignedInput 预签名链接入参
type PresignedInput struct {
	BucketName string        // 可选：为空时使用默认 Bucket
	ObjectName string        // 必填：对象 Key
	Expires    time.Duration // 可选：有效期，默认 15 分钟
}
