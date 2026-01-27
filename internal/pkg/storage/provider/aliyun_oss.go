package provider

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// AliyunOSS 阿里云OSS适配器
type AliyunOSS struct {
	client *oss.Client
	bucket *oss.Bucket
	config *ProviderConfig
}

// NewAliyunOSS 创建阿里云OSS实例
func NewAliyunOSS(cfg *ProviderConfig) (*AliyunOSS, error) {
	client, err := oss.New(cfg.Endpoint, cfg.AccessKey, cfg.SecretKey)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	bucket, err := client.Bucket(cfg.BucketName)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBucketNotFound, err)
	}

	return &AliyunOSS{
		client: client,
		bucket: bucket,
		config: cfg,
	}, nil
}

// PutObject 上传对象
func (a *AliyunOSS) PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	fullKey := a.config.BuildKey(key)

	options := []oss.Option{
		oss.ContentType(contentType),
	}

	err := a.bucket.PutObject(fullKey, reader, options...)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUploadFailed, err)
	}

	return nil
}

// GetObject 获取对象
func (a *AliyunOSS) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey := a.config.BuildKey(key)

	reader, err := a.bucket.GetObject(fullKey)
	if err != nil {
		if isNotFoundError(err) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	return reader, nil
}

// DeleteObject 删除对象
func (a *AliyunOSS) DeleteObject(ctx context.Context, key string) error {
	fullKey := a.config.BuildKey(key)

	err := a.bucket.DeleteObject(fullKey)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}

	return nil
}

// ObjectExists 检查对象是否存在
func (a *AliyunOSS) ObjectExists(ctx context.Context, key string) (bool, error) {
	fullKey := a.config.BuildKey(key)

	exists, err := a.bucket.IsObjectExist(fullKey)
	if err != nil {
		return false, err
	}

	return exists, nil
}

// GetObjectURL 获取对象签名URL
func (a *AliyunOSS) GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	fullKey := a.config.BuildKey(key)

	signedURL, err := a.bucket.SignURL(fullKey, oss.HTTPGet, int64(expires.Seconds()))
	if err != nil {
		return "", err
	}

	return signedURL, nil
}

// GetPublicURL 获取公开访问URL
func (a *AliyunOSS) GetPublicURL(key string) string {
	fullKey := a.config.BuildKey(key)
	return fmt.Sprintf("https://%s.%s/%s", a.bucket.BucketName, a.client.Config.Endpoint, fullKey)
}

// CopyObject 复制对象
func (a *AliyunOSS) CopyObject(ctx context.Context, srcKey, dstKey string) error {
	srcFullKey := a.config.BuildKey(srcKey)
	dstFullKey := a.config.BuildKey(dstKey)

	_, err := a.bucket.CopyObject(srcFullKey, dstFullKey)
	if err != nil {
		return err
	}

	return nil
}

// ListObjects 列出对象
func (a *AliyunOSS) ListObjects(ctx context.Context, prefix string, maxKeys int) ([]ObjectInfo, error) {
	fullPrefix := a.config.BuildKey(prefix)

	marker := ""
	var objects []ObjectInfo

	for {
		lsRes, err := a.bucket.ListObjects(
			oss.Prefix(fullPrefix),
			oss.Marker(marker),
			oss.MaxKeys(maxKeys),
		)
		if err != nil {
			return nil, err
		}

		for _, obj := range lsRes.Objects {
			objects = append(objects, ObjectInfo{
				Key:          obj.Key,
				Size:         obj.Size,
				LastModified: obj.LastModified,
				ETag:         obj.ETag,
				ContentType:  obj.Type,
			})
		}

		if !lsRes.IsTruncated {
			break
		}
		marker = lsRes.NextMarker
	}

	return objects, nil
}

// InitiateMultipartUpload 初始化分片上传
func (a *AliyunOSS) InitiateMultipartUpload(ctx context.Context, key string) (string, error) {
	fullKey := a.config.BuildKey(key)

	imur, err := a.bucket.InitiateMultipartUpload(fullKey)
	if err != nil {
		return "", err
	}

	return imur.UploadID, nil
}

// UploadPart 上传分片
func (a *AliyunOSS) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error) {
	fullKey := a.config.BuildKey(key)

	part, err := a.bucket.UploadPart(
		oss.InitiateMultipartUploadResult{
			Key:      fullKey,
			UploadID: uploadID,
		},
		reader,
		size,
		partNumber,
	)
	if err != nil {
		return "", err
	}

	return part.ETag, nil
}

// CompleteMultipartUpload 完成分片上传
func (a *AliyunOSS) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []CompletedPart) error {
	fullKey := a.config.BuildKey(key)

	var ossParts []oss.UploadPart
	for _, part := range parts {
		ossParts = append(ossParts, oss.UploadPart{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		})
	}

	_, err := a.bucket.CompleteMultipartUpload(
		oss.InitiateMultipartUploadResult{
			Key:      fullKey,
			UploadID: uploadID,
		},
		ossParts,
	)

	return err
}

// AbortMultipartUpload 取消分片上传
func (a *AliyunOSS) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	fullKey := a.config.BuildKey(key)

	err := a.bucket.AbortMultipartUpload(
		oss.InitiateMultipartUploadResult{
			Key:      fullKey,
			UploadID: uploadID,
		},
	)

	return err
}

// GetProviderName 获取提供商名称
func (a *AliyunOSS) GetProviderName() string {
	return "aliyun-oss"
}

// IsPublicBucket 判断是否为公有桶
func (a *AliyunOSS) IsPublicBucket() bool {
	return a.config.PublicRead
}

// Close 关闭连接
func (a *AliyunOSS) Close() error {
	// OSS SDK 不需要显式关闭
	return nil
}

// isNotFoundError 判断是否为对象不存在错误
func isNotFoundError(err error) bool {
	if serviceErr, ok := err.(oss.ServiceError); ok {
		return serviceErr.StatusCode == 404
	}
	return false
}
