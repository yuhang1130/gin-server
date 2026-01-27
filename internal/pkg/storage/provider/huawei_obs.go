package provider

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/huaweicloud/huaweicloud-sdk-go-obs/obs"

)

// HuaweiOBS 华为云OBS适配器
type HuaweiOBS struct {
	client     *obs.ObsClient
	bucketName string
	config     *ProviderConfig
	endpoint   string
}

// NewHuaweiOBS 创建华为云OBS实例
func NewHuaweiOBS(cfg *ProviderConfig) (*HuaweiOBS, error) {
	client, err := obs.New(cfg.AccessKey, cfg.SecretKey, cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	return &HuaweiOBS{
		client:     client,
		bucketName: cfg.BucketName,
		config:     cfg,
		endpoint:   cfg.Endpoint,
	}, nil
}

// PutObject 上传对象
func (h *HuaweiOBS) PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	fullKey := h.config.BuildKey(key)

	input := &obs.PutObjectInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey
	input.Body = reader
	input.ContentType = contentType

	_, err := h.client.PutObject(input)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUploadFailed, err)
	}

	return nil
}

// GetObject 获取对象
func (h *HuaweiOBS) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey := h.config.BuildKey(key)

	input := &obs.GetObjectInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey

	output, err := h.client.GetObject(input)
	if err != nil {
		if isOBSNotFoundError(err) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	return output.Body, nil
}

// DeleteObject 删除对象
func (h *HuaweiOBS) DeleteObject(ctx context.Context, key string) error {
	fullKey := h.config.BuildKey(key)

	input := &obs.DeleteObjectInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey

	_, err := h.client.DeleteObject(input)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}

	return nil
}

// ObjectExists 检查对象是否存在
func (h *HuaweiOBS) ObjectExists(ctx context.Context, key string) (bool, error) {
	fullKey := h.config.BuildKey(key)

	input := &obs.GetObjectMetadataInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey

	_, err := h.client.GetObjectMetadata(input)
	if err != nil {
		if isOBSNotFoundError(err) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// GetObjectURL 获取对象签名URL
func (h *HuaweiOBS) GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	fullKey := h.config.BuildKey(key)

	input := &obs.CreateSignedUrlInput{}
	input.Method = obs.HttpMethodGet
	input.Bucket = h.bucketName
	input.Key = fullKey
	input.Expires = int(expires.Seconds())

	output, err := h.client.CreateSignedUrl(input)
	if err != nil {
		return "", err
	}

	return output.SignedUrl, nil
}

// GetPublicURL 获取公开访问URL
func (h *HuaweiOBS) GetPublicURL(key string) string {
	fullKey := h.config.BuildKey(key)
	return fmt.Sprintf("https://%s.%s/%s", h.bucketName, h.endpoint, fullKey)
}

// CopyObject 复制对象
func (h *HuaweiOBS) CopyObject(ctx context.Context, srcKey, dstKey string) error {
	srcFullKey := h.config.BuildKey(srcKey)
	dstFullKey := h.config.BuildKey(dstKey)

	input := &obs.CopyObjectInput{}
	input.Bucket = h.bucketName
	input.Key = dstFullKey
	input.CopySourceBucket = h.bucketName
	input.CopySourceKey = srcFullKey

	_, err := h.client.CopyObject(input)
	if err != nil {
		return err
	}

	return nil
}

// ListObjects 列出对象
func (h *HuaweiOBS) ListObjects(ctx context.Context, prefix string, maxKeys int) ([]ObjectInfo, error) {
	fullPrefix := h.config.BuildKey(prefix)

	input := &obs.ListObjectsInput{}
	input.Bucket = h.bucketName
	input.Prefix = fullPrefix
	input.MaxKeys = maxKeys

	var objects []ObjectInfo
	marker := ""

	for {
		input.Marker = marker
		output, err := h.client.ListObjects(input)
		if err != nil {
			return nil, err
		}

		for _, obj := range output.Contents {
			objects = append(objects, ObjectInfo{
				Key:          obj.Key,
				Size:         obj.Size,
				LastModified: obj.LastModified,
				ETag:         obj.ETag,
			})
		}

		if !output.IsTruncated {
			break
		}
		marker = output.NextMarker
	}

	return objects, nil
}

// InitiateMultipartUpload 初始化分片上传
func (h *HuaweiOBS) InitiateMultipartUpload(ctx context.Context, key string) (string, error) {
	fullKey := h.config.BuildKey(key)

	input := &obs.InitiateMultipartUploadInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey

	output, err := h.client.InitiateMultipartUpload(input)
	if err != nil {
		return "", err
	}

	return output.UploadId, nil
}

// UploadPart 上传分片
func (h *HuaweiOBS) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error) {
	fullKey := h.config.BuildKey(key)

	input := &obs.UploadPartInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey
	input.UploadId = uploadID
	input.PartNumber = partNumber
	input.Body = reader
	input.PartSize = size

	output, err := h.client.UploadPart(input)
	if err != nil {
		return "", err
	}

	return output.ETag, nil
}

// CompleteMultipartUpload 完成分片上传
func (h *HuaweiOBS) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []CompletedPart) error {
	fullKey := h.config.BuildKey(key)

	input := &obs.CompleteMultipartUploadInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey
	input.UploadId = uploadID

	for _, part := range parts {
		input.Parts = append(input.Parts, obs.Part{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		})
	}

	_, err := h.client.CompleteMultipartUpload(input)
	return err
}

// AbortMultipartUpload 取消分片上传
func (h *HuaweiOBS) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	fullKey := h.config.BuildKey(key)

	input := &obs.AbortMultipartUploadInput{}
	input.Bucket = h.bucketName
	input.Key = fullKey
	input.UploadId = uploadID

	_, err := h.client.AbortMultipartUpload(input)
	return err
}

// GetProviderName 获取提供商名称
func (h *HuaweiOBS) GetProviderName() string {
	return "huawei-obs"
}

// IsPublicBucket 判断是否为公有桶
func (h *HuaweiOBS) IsPublicBucket() bool {
	return h.config.PublicRead
}

// Close 关闭连接
func (h *HuaweiOBS) Close() error {
	if h.client != nil {
		h.client.Close()
	}
	return nil
}

// isOBSNotFoundError 判断是否为对象不存在错误
func isOBSNotFoundError(err error) bool {
	if obsErr, ok := err.(obs.ObsError); ok {
		return obsErr.StatusCode == 404
	}
	return false
}
