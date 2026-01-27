package dto

import "mime/multipart"

// UploadFileRequest 上传文件请求
type UploadFileRequest struct {
	File       *multipart.FileHeader `form:"file" binding:"required"`                    // 上传的文件
	Folder     string                `form:"folder"`                                     // 文件夹路径（可选，默认 "files"）
	BucketType string                `form:"bucket_type" binding:"oneof=public private"` // 桶类型：public 或 private（可选，默认 "private"）
}

// UploadFileResponse 上传文件响应
type UploadFileResponse struct {
	Key        string `json:"key"`         // 文件唯一标识
	URL        string `json:"url"`         // 文件访问URL
	Size       int64  `json:"size"`        // 文件大小（字节）
	Filename   string `json:"filename"`    // 原始文件名
	Provider   string `json:"provider"`    // 存储提供商
	BucketType string `json:"bucket_type"` // 桶类型
	IsPublic   bool   `json:"is_public"`   // 是否为公有桶
}

// DownloadFileRequest 下载文件请求
type DownloadFileRequest struct {
	Key        string `form:"key" binding:"required"` // 文件key
	BucketType string `form:"bucket_type"`            // 桶类型：public 或 private（可选，默认 "private"）
}

// DeleteFileRequest 删除文件请求
type DeleteFileRequest struct {
	Key        string `form:"key" binding:"required"` // 文件key
	BucketType string `form:"bucket_type"`            // 桶类型：public 或 private（可选，默认 "private"）
}

// DeleteFileResponse 删除文件响应
type DeleteFileResponse struct {
	Message string `json:"message"` // 删除结果消息
	Key     string `json:"key"`     // 被删除的文件key
}

// GetFileURLRequest 获取文件URL请求
type GetFileURLRequest struct {
	Key        string `form:"key" binding:"required"` // 文件key
	Expires    int    `form:"expires"`                // 过期时间（秒），默认3600
	BucketType string `form:"bucket_type"`            // 桶类型：public 或 private（可选，默认 "private"）
}

// GetFileURLResponse 获取文件URL响应
type GetFileURLResponse struct {
	URL     string `json:"url"`     // 文件访问URL
	Key     string `json:"key"`     // 文件key
	Expires int    `json:"expires"` // 过期时间（秒）
}

// ListFilesRequest 列出文件请求
type ListFilesRequest struct {
	Prefix     string `form:"prefix"`      // 文件前缀（可选）
	MaxKeys    int    `form:"max_keys"`    // 最大返回数量（可选，默认100，最大1000）
	BucketType string `form:"bucket_type"` // 桶类型：public 或 private（可选，默认 "private"）
}

// FileObject 文件对象信息
type FileObject struct {
	Key          string `json:"key"`           // 文件key
	Size         int64  `json:"size"`          // 文件大小（字节）
	LastModified string `json:"last_modified"` // 最后修改时间
	ETag         string `json:"etag"`          // 文件ETag
}

// ListFilesResponse 列出文件响应
type ListFilesResponse struct {
	Files      []FileObject `json:"files"`       // 文件列表
	Count      int          `json:"count"`       // 文件数量
	Prefix     string       `json:"prefix"`      // 查询前缀
	BucketType string       `json:"bucket_type"` // 桶类型
}

// BucketInfo 存储桶信息
type BucketInfo struct {
	Available bool `json:"available"` // 是否可用
	IsPublic  bool `json:"is_public"` // 是否为公有桶
}

// GetStorageInfoResponse 获取存储信息响应
type GetStorageInfoResponse struct {
	Provider string                `json:"provider"` // 存储提供商
	Status   string                `json:"status"`   // 服务状态
	Buckets  map[string]BucketInfo `json:"buckets"`  // 存储桶信息
}
