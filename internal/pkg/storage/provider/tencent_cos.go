package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

// TencentCOS 腾讯云COS适配器
type TencentCOS struct {
	client    *cos.Client
	config    *ProviderConfig
	accessKey string
	secretKey string
}

// NewTencentCOS 创建腾讯云COS实例
func NewTencentCOS(cfg *ProviderConfig) (*TencentCOS, error) {
	// 构建 Bucket URL
	var bucketURL string
	if cfg.Endpoint != "" {
		bucketURL = cfg.Endpoint
	} else {
		bucketURL = fmt.Sprintf("https://%s.cos.%s.myqcloud.com", cfg.BucketName, cfg.Region)
	}

	u, err := url.Parse(bucketURL)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid endpoint", ErrConnectionFailed)
	}

	b := &cos.BaseURL{BucketURL: u}
	client := cos.NewClient(b, &http.Client{
		Transport: &cos.AuthorizationTransport{
			SecretID:  cfg.AccessKey,
			SecretKey: cfg.SecretKey,
		},
	})

	return &TencentCOS{
		client:    client,
		config:    cfg,
		accessKey: cfg.AccessKey,
		secretKey: cfg.SecretKey,
	}, nil
}

// PutObject 上传对象
func (t *TencentCOS) PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	fullKey := t.config.BuildKey(key)

	opt := &cos.ObjectPutOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{
			ContentType: contentType,
		},
	}

	_, err := t.client.Object.Put(ctx, fullKey, reader, opt)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUploadFailed, err)
	}

	return nil
}

// GetObject 获取对象
func (t *TencentCOS) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey := t.config.BuildKey(key)

	resp, err := t.client.Object.Get(ctx, fullKey, nil)
	if err != nil {
		if isCOSNotFoundError(err) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	return resp.Body, nil
}

// DeleteObject 删除对象
func (t *TencentCOS) DeleteObject(ctx context.Context, key string) error {
	fullKey := t.config.BuildKey(key)

	_, err := t.client.Object.Delete(ctx, fullKey)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}

	return nil
}

// ObjectExists 检查对象是否存在
func (t *TencentCOS) ObjectExists(ctx context.Context, key string) (bool, error) {
	fullKey := t.config.BuildKey(key)

	_, err := t.client.Object.Head(ctx, fullKey, nil)
	if err != nil {
		if isCOSNotFoundError(err) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// GetObjectURL 获取对象签名URL
func (t *TencentCOS) GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	fullKey := t.config.BuildKey(key)

	presignedURL, err := t.client.Object.GetPresignedURL(ctx, http.MethodGet, fullKey, t.accessKey, t.secretKey, expires, nil)
	if err != nil {
		return "", err
	}

	return presignedURL.String(), nil
}

// GetPublicURL 获取公开访问URL
func (t *TencentCOS) GetPublicURL(key string) string {
	fullKey := t.config.BuildKey(key)
	return fmt.Sprintf("%s/%s", t.client.BaseURL.BucketURL.String(), fullKey)
}

// CopyObject 复制对象
func (t *TencentCOS) CopyObject(ctx context.Context, srcKey, dstKey string) error {
	srcFullKey := t.config.BuildKey(srcKey)
	dstFullKey := t.config.BuildKey(dstKey)

	sourceURL := fmt.Sprintf("%s/%s", t.client.BaseURL.BucketURL.Host, srcFullKey)
	_, _, err := t.client.Object.Copy(ctx, dstFullKey, sourceURL, nil)
	if err != nil {
		return err
	}

	return nil
}

// ListObjects 列出对象
func (t *TencentCOS) ListObjects(ctx context.Context, prefix string, maxKeys int) ([]ObjectInfo, error) {
	fullPrefix := t.config.BuildKey(prefix)

	opt := &cos.BucketGetOptions{
		Prefix:  fullPrefix,
		MaxKeys: maxKeys,
	}

	var objects []ObjectInfo
	marker := ""

	for {
		opt.Marker = marker
		result, _, err := t.client.Bucket.Get(ctx, opt)
		if err != nil {
			return nil, err
		}

		for _, obj := range result.Contents {
			lastModified, _ := time.Parse(time.RFC3339, obj.LastModified)
			objects = append(objects, ObjectInfo{
				Key:          obj.Key,
				Size:         int64(obj.Size),
				LastModified: lastModified,
				ETag:         obj.ETag,
			})
		}

		if !result.IsTruncated {
			break
		}
		marker = result.NextMarker
	}

	return objects, nil
}

// InitiateMultipartUpload 初始化分片上传
func (t *TencentCOS) InitiateMultipartUpload(ctx context.Context, key string) (string, error) {
	fullKey := t.config.BuildKey(key)

	result, _, err := t.client.Object.InitiateMultipartUpload(ctx, fullKey, nil)
	if err != nil {
		return "", err
	}

	return result.UploadID, nil
}

// UploadPart 上传分片
func (t *TencentCOS) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error) {
	fullKey := t.config.BuildKey(key)

	resp, err := t.client.Object.UploadPart(ctx, fullKey, uploadID, partNumber, reader, nil)
	if err != nil {
		return "", err
	}

	return resp.Header.Get("ETag"), nil
}

// CompleteMultipartUpload 完成分片上传
func (t *TencentCOS) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []CompletedPart) error {
	fullKey := t.config.BuildKey(key)

	opt := &cos.CompleteMultipartUploadOptions{}
	for _, part := range parts {
		opt.Parts = append(opt.Parts, cos.Object{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		})
	}

	_, _, err := t.client.Object.CompleteMultipartUpload(ctx, fullKey, uploadID, opt)
	return err
}

// AbortMultipartUpload 取消分片上传
func (t *TencentCOS) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	fullKey := t.config.BuildKey(key)

	_, err := t.client.Object.AbortMultipartUpload(ctx, fullKey, uploadID)
	return err
}

// GetProviderName 获取提供商名称
func (t *TencentCOS) GetProviderName() string {
	return "tencent-cos"
}

// IsPublicBucket 判断是否为公有桶
func (t *TencentCOS) IsPublicBucket() bool {
	return t.config.PublicRead
}

// Close 关闭连接
func (t *TencentCOS) Close() error {
	// COS SDK 不需要显式关闭
	return nil
}

// isCOSNotFoundError 判断是否为对象不存在错误
func isCOSNotFoundError(err error) bool {
	if cosErr, ok := err.(*cos.ErrorResponse); ok {
		return cosErr.Response.StatusCode == 404
	}
	return false
}

// 注意：GetObjectURL 方法中的 accessKey 和 secretKey 需要从 client 中获取
// 由于 cos.Client 不直接暴露这些信息，我们需要在结构体中保存
