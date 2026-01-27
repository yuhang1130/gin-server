package storage

import (
	"context"
	"io"
	"time"

	"github.com/yuhang1130/gin-server/internal/pkg/storage/provider"
)

// Storage 云存储统一接口
type Storage interface {
	// 基础操作
	PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	GetObject(ctx context.Context, key string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, key string) error
	ObjectExists(ctx context.Context, key string) (bool, error)

	// URL操作
	GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error)
	GetPublicURL(key string) string

	// 高级操作（可选实现）
	CopyObject(ctx context.Context, srcKey, dstKey string) error
	ListObjects(ctx context.Context, prefix string, maxKeys int) ([]provider.ObjectInfo, error)

	// 分片上传（预留接口，用于大文件上传）
	InitiateMultipartUpload(ctx context.Context, key string) (string, error)
	UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error)
	CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []provider.CompletedPart) error
	AbortMultipartUpload(ctx context.Context, key string, uploadID string) error

	// 工具方法
	GetProviderName() string
	IsPublicBucket() bool // 判断是否为公有桶
	Close() error
}

// ObjectInfo 对象信息（别名）
type ObjectInfo = provider.ObjectInfo

// CompletedPart 已完成的分片信息（别名）
type CompletedPart = provider.CompletedPart

// UploadOptions 上传选项
type UploadOptions struct {
	ContentType        string            // 内容类型
	ContentDisposition string            // 内容处置
	CacheControl       string            // 缓存控制
	Metadata           map[string]string // 自定义元数据
}
