package provider

import (
	"path"
	"time"
)

// ProviderConfig 存储提供商配置
type ProviderConfig struct {
	Endpoint   string // 服务端点
	AccessKey  string // 访问密钥
	SecretKey  string // 密钥
	BucketName string // 存储桶名称
	Region     string // 区域
	BasePath   string // 基础路径前缀
	PublicRead bool   // 是否公开读
}

// BuildKey 构建完整的对象键（添加basePath前缀）
func (c *ProviderConfig) BuildKey(key string) string {
	if c.BasePath == "" {
		return key
	}
	return path.Join(c.BasePath, key)
}

// ObjectInfo 对象信息
type ObjectInfo struct {
	Key          string    // 对象键
	Size         int64     // 文件大小（字节）
	LastModified time.Time // 最后修改时间
	ETag         string    // ETag
	ContentType  string    // 内容类型
}

// CompletedPart 已完成的分片信息
type CompletedPart struct {
	PartNumber int    // 分片编号
	ETag       string // 分片ETag
}
