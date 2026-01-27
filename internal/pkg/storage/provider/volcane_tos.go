package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

// VolcaneTOS 火山引擎TOS适配器
type VolcaneTOS struct {
	client     *tos.ClientV2
	bucketName string
	config     *ProviderConfig
	region     string
}

// NewVolcaneTOS 创建火山引擎TOS实例
func NewVolcaneTOS(cfg *ProviderConfig) (*VolcaneTOS, error) {
	client, err := tos.NewClientV2(cfg.Endpoint, tos.WithRegion(cfg.Region), tos.WithCredentials(tos.NewStaticCredentials(cfg.AccessKey, cfg.SecretKey)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	return &VolcaneTOS{
		client:     client,
		bucketName: cfg.BucketName,
		config:     cfg,
		region:     cfg.Region,
	}, nil
}

// PutObject 上传对象
func (v *VolcaneTOS) PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	fullKey := v.config.BuildKey(key)

	_, err := v.client.PutObjectV2(ctx, &tos.PutObjectV2Input{
		PutObjectBasicInput: tos.PutObjectBasicInput{
			Bucket:      v.bucketName,
			Key:         fullKey,
			ContentType: contentType,
		},
		Content: reader,
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUploadFailed, err)
	}

	return nil
}

// GetObject 获取对象
func (v *VolcaneTOS) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey := v.config.BuildKey(key)

	output, err := v.client.GetObjectV2(ctx, &tos.GetObjectV2Input{
		Bucket: v.bucketName,
		Key:    fullKey,
	})
	if err != nil {
		if isTOSNotFoundError(err) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	return output.Content, nil
}

// DeleteObject 删除对象
func (v *VolcaneTOS) DeleteObject(ctx context.Context, key string) error {
	fullKey := v.config.BuildKey(key)

	_, err := v.client.DeleteObjectV2(ctx, &tos.DeleteObjectV2Input{
		Bucket: v.bucketName,
		Key:    fullKey,
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}

	return nil
}

// ObjectExists 检查对象是否存在
func (v *VolcaneTOS) ObjectExists(ctx context.Context, key string) (bool, error) {
	fullKey := v.config.BuildKey(key)

	_, err := v.client.HeadObjectV2(ctx, &tos.HeadObjectV2Input{
		Bucket: v.bucketName,
		Key:    fullKey,
	})
	if err != nil {
		if isTOSNotFoundError(err) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// GetObjectURL 获取对象签名URL
func (v *VolcaneTOS) GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	fullKey := v.config.BuildKey(key)

	output, err := v.client.PreSignedURL(&tos.PreSignedURLInput{
		HTTPMethod: http.MethodGet,
		Bucket:     v.bucketName,
		Key:        fullKey,
		Expires:    int64(expires.Seconds()),
	})
	if err != nil {
		return "", err
	}

	return output.SignedUrl, nil
}

// GetPublicURL 获取公开访问URL
func (v *VolcaneTOS) GetPublicURL(key string) string {
	fullKey := v.config.BuildKey(key)
	return fmt.Sprintf("https://%s.%s.volces.com/%s", v.bucketName, v.region, fullKey)
}

// CopyObject 复制对象
func (v *VolcaneTOS) CopyObject(ctx context.Context, srcKey, dstKey string) error {
	srcFullKey := v.config.BuildKey(srcKey)
	dstFullKey := v.config.BuildKey(dstKey)

	_, err := v.client.CopyObject(ctx, &tos.CopyObjectInput{
		Bucket:    v.bucketName,
		Key:       dstFullKey,
		SrcBucket: v.bucketName,
		SrcKey:    srcFullKey,
	})
	if err != nil {
		return err
	}

	return nil
}

// ListObjects 列出对象
func (v *VolcaneTOS) ListObjects(ctx context.Context, prefix string, maxKeys int) ([]ObjectInfo, error) {
	fullPrefix := v.config.BuildKey(prefix)

	var objects []ObjectInfo
	marker := ""

	for {
		output, err := v.client.ListObjectsV2(ctx, &tos.ListObjectsV2Input{
			Bucket: v.bucketName,
			ListObjectsInput: tos.ListObjectsInput{
				Prefix:  fullPrefix,
				MaxKeys: maxKeys,
				Marker:  marker,
			},
		})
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
func (v *VolcaneTOS) InitiateMultipartUpload(ctx context.Context, key string) (string, error) {
	fullKey := v.config.BuildKey(key)

	output, err := v.client.CreateMultipartUploadV2(ctx, &tos.CreateMultipartUploadV2Input{
		Bucket: v.bucketName,
		Key:    fullKey,
	})
	if err != nil {
		return "", err
	}

	return output.UploadID, nil
}

// UploadPart 上传分片
func (v *VolcaneTOS) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error) {
	fullKey := v.config.BuildKey(key)

	output, err := v.client.UploadPartV2(ctx, &tos.UploadPartV2Input{
		UploadPartBasicInput: tos.UploadPartBasicInput{
			Bucket:     v.bucketName,
			Key:        fullKey,
			UploadID:   uploadID,
			PartNumber: partNumber,
		},
		Content:       reader,
		ContentLength: size,
	})
	if err != nil {
		return "", err
	}

	return output.ETag, nil
}

// CompleteMultipartUpload 完成分片上传
func (v *VolcaneTOS) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []CompletedPart) error {
	fullKey := v.config.BuildKey(key)

	var tosParts []tos.UploadedPartV2
	for _, part := range parts {
		tosParts = append(tosParts, tos.UploadedPartV2{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		})
	}

	_, err := v.client.CompleteMultipartUploadV2(ctx, &tos.CompleteMultipartUploadV2Input{
		Bucket:   v.bucketName,
		Key:      fullKey,
		UploadID: uploadID,
		Parts:    tosParts,
	})

	return err
}

// AbortMultipartUpload 取消分片上传
func (v *VolcaneTOS) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	fullKey := v.config.BuildKey(key)

	_, err := v.client.AbortMultipartUpload(ctx, &tos.AbortMultipartUploadInput{
		Bucket:   v.bucketName,
		Key:      fullKey,
		UploadID: uploadID,
	})

	return err
}

// GetProviderName 获取提供商名称
func (v *VolcaneTOS) GetProviderName() string {
	return "volcane-tos"
}

// IsPublicBucket 判断是否为公有桶
func (v *VolcaneTOS) IsPublicBucket() bool {
	return v.config.PublicRead
}

// Close 关闭连接
func (v *VolcaneTOS) Close() error {
	// TOS SDK 不需要显式关闭
	return nil
}

// isTOSNotFoundError 判断是否为对象不存在错误
func isTOSNotFoundError(err error) bool {
	if tosErr, ok := err.(*tos.TosServerError); ok {
		return tosErr.StatusCode == 404
	}
	return false
}
