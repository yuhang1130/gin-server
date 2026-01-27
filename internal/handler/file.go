package handler

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuhang1130/gin-server/internal/dto"
	"github.com/yuhang1130/gin-server/internal/pkg/response"
	"github.com/yuhang1130/gin-server/internal/pkg/storage"
	"github.com/yuhang1130/gin-server/internal/pkg/validation"
	"go.uber.org/zap"
)

type FileHandler struct {
	storageManager *storage.StorageManager
	logger         *zap.Logger
}

func NewFileHandler(storageManager *storage.StorageManager, logger *zap.Logger) *FileHandler {
	return &FileHandler{
		storageManager: storageManager,
		logger:         logger,
	}
}

// getStorage 根据查询参数选择存储客户端（公有桶或私有桶）
// bucket_type: public 或 private，默认为 private
func (h *FileHandler) getStorage(c *gin.Context) storage.Storage {
	bucketType := c.DefaultQuery("bucket_type", "private")
	if bucketType == "public" {
		return h.storageManager.GetPublicStorage()
	}
	return h.storageManager.GetPrivateStorage()
}

// UploadFile 上传文件
// @Summary 上传文件
// @Description 上传单个文件到云存储
// @Tags 文件管理
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "文件"
// @Param folder query string false "文件夹路径（可选）"
// @Param bucket_type query string false "桶类型：public 或 private，默认 private"
// @Success 200 {object} response.Response{data=dto.UploadFileResponse}
// @Router /api/v1/files/upload [post]
func (h *FileHandler) UploadFile(c *gin.Context) {
	var req dto.UploadFileRequest
	// 使用DTO进行绑定和验证
	if err := c.ShouldBind(&req); err != nil {
		h.logger.Warn("Invalid upload request", zap.Error(err))
		response.ValidationErrorFunc(c, "Invalid request: "+validation.TranslateValidationError(err))
		return
	}
	response.SuccessFunc(c, dto.UploadFileResponse{})

	// 检查存储管理器是否初始化
	if h.storageManager == nil {
		h.logger.Error("Storage manager not initialized")
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	// 获取存储客户端
	storageClient := h.getStorage(c)
	if storageClient == nil {
		h.logger.Error("Storage client not initialized")
		response.ErrorFunc(c, response.InternalServerError, "存储客户端未初始化")
		return
	}

	// 使用DTO中的文件
	file := req.File
	if file == nil {
		h.logger.Warn("No file uploaded")
		response.ErrorFunc(c, response.BadRequest, "请选择要上传的文件")
		return
	}

	// 检查文件大小（默认最大 50MB）
	maxSize := int64(50 * 1024 * 1024)
	if file.Size > maxSize {
		response.ErrorFunc(c, response.BadRequest, fmt.Sprintf("文件大小不能超过 %dMB", maxSize/(1024*1024)))
		return
	}

	// 打开文件
	src, err := file.Open()
	if err != nil {
		h.logger.Error("Failed to open uploaded file", zap.Error(err))
		response.ErrorFunc(c, response.InternalServerError, "文件处理失败")
		return
	}
	defer src.Close()

	// 生成唯一文件名
	folder := req.Folder
	if folder == "" {
		folder = "files"
	}
	ext := filepath.Ext(file.Filename)
	timestamp := time.Now().UnixNano()
	key := fmt.Sprintf("%s/%d%s", folder, timestamp, ext)

	// 上传到云存储
	ctx := c.Request.Context()
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	err = storageClient.PutObject(ctx, key, src, file.Size, contentType)
	if err != nil {
		h.logger.Error("Failed to upload file to storage",
			zap.Error(err),
			zap.String("key", key),
			zap.String("filename", file.Filename),
		)
		response.ErrorFunc(c, response.InternalServerError, "文件上传失败")
		return
	}

	// 根据桶类型获取访问URL
	var url string
	var bucketType = "private"
	if storageClient.IsPublicBucket() {
		bucketType = "public"
		// 公有桶：返回永久公开URL
		url = storageClient.GetPublicURL(key)
		h.logger.Info("Generated public URL for file", zap.String("key", key), zap.String("url", url))
	} else {
		bucketType = "private"
		// 私有桶：返回临时签名URL（1天有效期）
		signedURL, err := storageClient.GetObjectURL(ctx, key, 24*time.Hour)
		if err != nil {
			h.logger.Warn("Failed to get signed URL", zap.Error(err), zap.String("key", key))
			// URL 获取失败不影响上传成功
			url = ""
		} else {
			url = signedURL
			h.logger.Info("Generated signed URL for file", zap.String("key", key), zap.Duration("expires", 7*24*time.Hour))
		}
	}

	h.logger.Info("File uploaded successfully",
		zap.String("key", key),
		zap.String("filename", file.Filename),
		zap.Int64("size", file.Size),
		zap.Bool("is_public", storageClient.IsPublicBucket()),
	)

	// 使用DTO构造响应
	resp := dto.UploadFileResponse{
		Key:        key,
		URL:        url,
		Size:       file.Size,
		Filename:   file.Filename,
		Provider:   storageClient.GetProviderName(),
		BucketType: bucketType,
		IsPublic:   storageClient.IsPublicBucket(),
	}
	response.SuccessFunc(c, resp)
}

// DownloadFile 下载文件
// @Summary 下载文件
// @Description 从云存储下载文件
// @Tags 文件管理
// @Produce application/octet-stream
// @Param key query string true "文件key"
// @Param bucket_type query string false "桶类型：public 或 private，默认 private"
// @Success 200 {file} binary
// @Router /api/v1/files/download [get]
func (h *FileHandler) DownloadFile(c *gin.Context) {
	var req dto.DownloadFileRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.logger.Warn("Invalid download request", zap.Error(err))
		response.ErrorFunc(c, response.BadRequest, "请求参数错误: "+err.Error())
		return
	}

	if h.storageManager == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	storageClient := h.getStorage(c)
	if storageClient == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储客户端未初始化")
		return
	}

	key := req.Key
	if key == "" {
		response.ErrorFunc(c, response.BadRequest, "文件key不能为空")
		return
	}

	ctx := c.Request.Context()

	// 检查文件是否存在
	exists, err := storageClient.ObjectExists(ctx, key)
	if err != nil {
		h.logger.Error("Failed to check file existence", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "文件检查失败")
		return
	}
	if !exists {
		response.ErrorFunc(c, response.NotFound, "文件不存在")
		return
	}

	// 获取文件
	reader, err := storageClient.GetObject(ctx, key)
	if err != nil {
		h.logger.Error("Failed to get file from storage", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "文件下载失败")
		return
	}
	defer reader.Close()

	// 设置响应头
	filename := filepath.Base(key)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	c.Header("Content-Type", "application/octet-stream")

	// 流式传输文件
	c.DataFromReader(http.StatusOK, -1, "application/octet-stream", reader, nil)

	h.logger.Info("File downloaded", zap.String("key", key))
}

// DeleteFile 删除文件
// @Summary 删除文件
// @Description 从云存储删除文件
// @Tags 文件管理
// @Produce json
// @Param key query string true "文件key"
// @Param bucket_type query string false "桶类型：public 或 private，默认 private"
// @Success 200 {object} response.Response{data=dto.DeleteFileResponse}
// @Router /api/v1/files/delete [delete]
func (h *FileHandler) DeleteFile(c *gin.Context) {
	var req dto.DeleteFileRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.logger.Warn("Invalid delete request", zap.Error(err))
		response.ErrorFunc(c, response.BadRequest, "请求参数错误: "+err.Error())
		return
	}

	if h.storageManager == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	storageClient := h.getStorage(c)
	if storageClient == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储客户端未初始化")
		return
	}

	key := req.Key
	if key == "" {
		response.ErrorFunc(c, response.BadRequest, "文件key不能为空")
		return
	}

	ctx := c.Request.Context()

	// 检查文件是否存在
	exists, err := storageClient.ObjectExists(ctx, key)
	if err != nil {
		h.logger.Error("Failed to check file existence", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "文件检查失败")
		return
	}
	if !exists {
		response.ErrorFunc(c, response.NotFound, "文件不存在")
		return
	}

	// 删除文件
	err = storageClient.DeleteObject(ctx, key)
	if err != nil {
		h.logger.Error("Failed to delete file from storage", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "文件删除失败")
		return
	}

	h.logger.Info("File deleted", zap.String("key", key))

	// 使用DTO构造响应
	resp := dto.DeleteFileResponse{
		Message: "文件删除成功",
		Key:     req.Key,
	}
	response.SuccessFunc(c, resp)
}

// GetFileURL 获取文件访问URL
// @Summary 获取文件访问URL
// @Description 获取文件的临时访问URL
// @Tags 文件管理
// @Produce json
// @Param key query string true "文件key"
// @Param expires query int false "过期时间（秒），默认3600"
// @Param bucket_type query string false "桶类型：public 或 private，默认 private"
// @Success 200 {object} response.Response{data=dto.GetFileURLResponse}
// @Router /api/v1/files/url [get]
func (h *FileHandler) GetFileURL(c *gin.Context) {
	var req dto.GetFileURLRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.logger.Warn("Invalid get URL request", zap.Error(err))
		response.ErrorFunc(c, response.BadRequest, "请求参数错误: "+err.Error())
		return
	}

	if h.storageManager == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	storageClient := h.getStorage(c)
	if storageClient == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储客户端未初始化")
		return
	}

	key := req.Key
	if key == "" {
		response.ErrorFunc(c, response.BadRequest, "文件key不能为空")
		return
	}

	// 获取过期时间（默认1小时）
	expiresIn := 3600
	if exp := c.Query("expires"); exp != "" {
		if val, err := strconv.Atoi(exp); err == nil && val > 0 {
			expiresIn = val
		}
	}

	ctx := c.Request.Context()

	// 检查文件是否存在
	exists, err := storageClient.ObjectExists(ctx, key)
	if err != nil {
		h.logger.Error("Failed to check file existence", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "文件检查失败")
		return
	}
	if !exists {
		response.ErrorFunc(c, response.NotFound, "文件不存在")
		return
	}

	// 获取签名URL
	url, err := storageClient.GetObjectURL(ctx, key, time.Duration(expiresIn)*time.Second)
	if err != nil {
		h.logger.Error("Failed to get file URL", zap.Error(err), zap.String("key", key))
		response.ErrorFunc(c, response.InternalServerError, "获取文件URL失败")
		return
	}

	// 使用DTO构造响应
	resp := dto.GetFileURLResponse{
		URL:     url,
		Key:     req.Key,
		Expires: expiresIn,
	}
	response.SuccessFunc(c, resp)
}

// ListFiles 列出文件
// @Summary 列出文件
// @Description 列出指定前缀的文件
// @Tags 文件管理
// @Produce json
// @Param prefix query string false "文件前缀"
// @Param max_keys query int false "最大返回数量，默认100"
// @Param bucket_type query string false "桶类型：public 或 private，默认 private"
// @Success 200 {object} response.Response{data=dto.ListFilesResponse}
// @Router /api/v1/files/list [get]
func (h *FileHandler) ListFiles(c *gin.Context) {
	var req dto.ListFilesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		h.logger.Warn("Invalid list files request", zap.Error(err))
		response.ErrorFunc(c, response.BadRequest, "请求参数错误: "+err.Error())
		return
	}

	if h.storageManager == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	storageClient := h.getStorage(c)
	if storageClient == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储客户端未初始化")
		return
	}

	prefix := req.Prefix
	maxKeys := 100
	if mk := c.Query("max_keys"); mk != "" {
		if val, err := strconv.Atoi(mk); err == nil && val > 0 && val <= 1000 {
			maxKeys = val
		}
	}

	ctx := c.Request.Context()

	// 列出文件
	objects, err := storageClient.ListObjects(ctx, prefix, maxKeys)
	if err != nil {
		h.logger.Error("Failed to list files", zap.Error(err), zap.String("prefix", prefix))
		response.ErrorFunc(c, response.InternalServerError, "文件列表获取失败")
		return
	}

	// 转换对象列表
	files := make([]dto.FileObject, len(objects))
	for i, obj := range objects {
		files[i] = dto.FileObject{
			Key:          obj.Key,
			Size:         obj.Size,
			LastModified: obj.LastModified.Format(time.RFC3339),
			ETag:         obj.ETag,
		}
	}

	// 使用DTO构造响应
	resp := dto.ListFilesResponse{
		Files:      files,
		Count:      len(files),
		Prefix:     req.Prefix,
		BucketType: req.BucketType,
	}
	response.SuccessFunc(c, resp)
}

// GetStorageInfo 获取存储信息
// @Summary 获取存储信息
// @Description 获取当前使用的存储提供商信息
// @Tags 文件管理
// @Produce json
// @Success 200 {object} response.Response{data=dto.GetStorageInfoResponse}
// @Router /api/v1/files/info [get]
func (h *FileHandler) GetStorageInfo(c *gin.Context) {
	if h.storageManager == nil {
		response.ErrorFunc(c, response.InternalServerError, "存储服务未初始化")
		return
	}

	publicStorage := h.storageManager.GetPublicStorage()
	privateStorage := h.storageManager.GetPrivateStorage()

	// 使用DTO构造响应
	resp := dto.GetStorageInfoResponse{
		Provider: publicStorage.GetProviderName(),
		Status:   "active",
		Buckets: map[string]dto.BucketInfo{
			"public": {
				Available: publicStorage != nil,
				IsPublic:  publicStorage.IsPublicBucket(),
			},
			"private": {
				Available: privateStorage != nil,
				IsPublic:  privateStorage.IsPublicBucket(),
			},
		},
	}
	response.SuccessFunc(c, resp)
}
