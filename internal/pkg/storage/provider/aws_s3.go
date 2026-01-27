package provider

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

)

// AWSS3 AWS S3适配器
type AWSS3 struct {
	client     *s3.Client
	bucketName string
	config     *ProviderConfig
	region     string
}

// NewAWSS3 创建AWS S3实例
func NewAWSS3(cfg *ProviderConfig) (*AWSS3, error) {
	awsCfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion(cfg.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		o.UsePathStyle = true
	})

	return &AWSS3{
		client:     client,
		bucketName: cfg.BucketName,
		config:     cfg,
		region:     cfg.Region,
	}, nil
}

// PutObject 上传对象
func (a *AWSS3) PutObject(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error {
	fullKey := a.config.BuildKey(key)

	_, err := a.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(a.bucketName),
		Key:           aws.String(fullKey),
		Body:          reader,
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUploadFailed, err)
	}

	return nil
}

// GetObject 获取对象
func (a *AWSS3) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	fullKey := a.config.BuildKey(key)

	result, err := a.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(a.bucketName),
		Key:    aws.String(fullKey),
	})
	if err != nil {
		if isS3NotFoundError(err) {
			return nil, ErrObjectNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	return result.Body, nil
}

// DeleteObject 删除对象
func (a *AWSS3) DeleteObject(ctx context.Context, key string) error {
	fullKey := a.config.BuildKey(key)

	_, err := a.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(a.bucketName),
		Key:    aws.String(fullKey),
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDeleteFailed, err)
	}

	return nil
}

// ObjectExists 检查对象是否存在
func (a *AWSS3) ObjectExists(ctx context.Context, key string) (bool, error) {
	fullKey := a.config.BuildKey(key)

	_, err := a.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(a.bucketName),
		Key:    aws.String(fullKey),
	})
	if err != nil {
		if isS3NotFoundError(err) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// GetObjectURL 获取对象签名URL
func (a *AWSS3) GetObjectURL(ctx context.Context, key string, expires time.Duration) (string, error) {
	fullKey := a.config.BuildKey(key)

	presignClient := s3.NewPresignClient(a.client)
	presignResult, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(a.bucketName),
		Key:    aws.String(fullKey),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expires
	})
	if err != nil {
		return "", err
	}

	return presignResult.URL, nil
}

// GetPublicURL 获取公开访问URL
func (a *AWSS3) GetPublicURL(key string) string {
	fullKey := a.config.BuildKey(key)
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", a.bucketName, a.region, fullKey)
}

// CopyObject 复制对象
func (a *AWSS3) CopyObject(ctx context.Context, srcKey, dstKey string) error {
	srcFullKey := a.config.BuildKey(srcKey)
	dstFullKey := a.config.BuildKey(dstKey)

	copySource := fmt.Sprintf("%s/%s", a.bucketName, srcFullKey)
	_, err := a.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(a.bucketName),
		CopySource: aws.String(copySource),
		Key:        aws.String(dstFullKey),
	})
	if err != nil {
		return err
	}

	return nil
}

// ListObjects 列出对象
func (a *AWSS3) ListObjects(ctx context.Context, prefix string, maxKeys int) ([]ObjectInfo, error) {
	fullPrefix := a.config.BuildKey(prefix)

	var objects []ObjectInfo
	var continuationToken *string

	for {
		input := &s3.ListObjectsV2Input{
			Bucket:            aws.String(a.bucketName),
			Prefix:            aws.String(fullPrefix),
			MaxKeys:           aws.Int32(int32(maxKeys)),
			ContinuationToken: continuationToken,
		}

		result, err := a.client.ListObjectsV2(ctx, input)
		if err != nil {
			return nil, err
		}

		for _, obj := range result.Contents {
			objects = append(objects, ObjectInfo{
				Key:          *obj.Key,
				Size:         *obj.Size,
				LastModified: *obj.LastModified,
				ETag:         *obj.ETag,
			})
		}

		if !*result.IsTruncated {
			break
		}
		continuationToken = result.NextContinuationToken
	}

	return objects, nil
}

// InitiateMultipartUpload 初始化分片上传
func (a *AWSS3) InitiateMultipartUpload(ctx context.Context, key string) (string, error) {
	fullKey := a.config.BuildKey(key)

	result, err := a.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: aws.String(a.bucketName),
		Key:    aws.String(fullKey),
	})
	if err != nil {
		return "", err
	}

	return *result.UploadId, nil
}

// UploadPart 上传分片
func (a *AWSS3) UploadPart(ctx context.Context, key string, uploadID string, partNumber int, reader io.Reader, size int64) (string, error) {
	fullKey := a.config.BuildKey(key)

	result, err := a.client.UploadPart(ctx, &s3.UploadPartInput{
		Bucket:        aws.String(a.bucketName),
		Key:           aws.String(fullKey),
		UploadId:      aws.String(uploadID),
		PartNumber:    aws.Int32(int32(partNumber)),
		Body:          reader,
		ContentLength: aws.Int64(size),
	})
	if err != nil {
		return "", err
	}

	return *result.ETag, nil
}

// CompleteMultipartUpload 完成分片上传
func (a *AWSS3) CompleteMultipartUpload(ctx context.Context, key string, uploadID string, parts []CompletedPart) error {
	fullKey := a.config.BuildKey(key)

	var completedParts []types.CompletedPart
	for _, part := range parts {
		completedParts = append(completedParts, types.CompletedPart{
			PartNumber: aws.Int32(int32(part.PartNumber)),
			ETag:       aws.String(part.ETag),
		})
	}

	_, err := a.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(a.bucketName),
		Key:      aws.String(fullKey),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completedParts,
		},
	})

	return err
}

// AbortMultipartUpload 取消分片上传
func (a *AWSS3) AbortMultipartUpload(ctx context.Context, key string, uploadID string) error {
	fullKey := a.config.BuildKey(key)

	_, err := a.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(a.bucketName),
		Key:      aws.String(fullKey),
		UploadId: aws.String(uploadID),
	})

	return err
}

// GetProviderName 获取提供商名称
func (a *AWSS3) GetProviderName() string {
	return "aws-s3"
}

// IsPublicBucket 判断是否为公有桶
func (a *AWSS3) IsPublicBucket() bool {
	return a.config.PublicRead
}

// Close 关闭连接
func (a *AWSS3) Close() error {
	// S3 SDK 不需要显式关闭
	return nil
}

// isS3NotFoundError 判断是否为对象不存在错误
func isS3NotFoundError(err error) bool {
	// AWS SDK v2 错误处理
	return err != nil && (err.Error() == "NotFound" || err.Error() == "NoSuchKey")
}
