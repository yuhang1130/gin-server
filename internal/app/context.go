package app

import (
	"context"
	"sync"

	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/handler"
	"github.com/yuhang1130/gin-server/internal/pkg/storage"
	"go.uber.org/zap"
)

// AppContext 应用上下文，管理所有应用级别的依赖和单例对象
type AppContext struct {
	// 基础设施
	Config *config.Config

	// zap logger（全局使用）
	zapLogger *zap.Logger

	// Handler 单例
	fileHandler     *handler.FileHandler
	fileHandlerOnce sync.Once

	// StorageManager 单例
	storageManager     *storage.StorageManager
	storageManagerOnce sync.Once
}

var (
	appCtx *AppContext
)

// InitApp 初始化应用上下文
func InitApp() error {
	cfg, err := config.LoadConfig()
	if err != nil {
		return err
	}

	// 初始化 zap logger
	var zapLogger *zap.Logger
	if cfg.Server.Mode == "production" {
		zapLogger, err = zap.NewProduction()
	} else {
		zapLogger, err = zap.NewDevelopment()
	}
	if err != nil {
		return err
	}

	appCtx = &AppContext{
		Config:    cfg,
		zapLogger: zapLogger,
	}

	return nil
}

// GetAppContext 获取全局 AppContext 实例
func GetAppContext() *AppContext {
	return appCtx
}

// GetConfig 获取配置
func GetConfig() *config.Config {
	return appCtx.Config
}

// GetLogger 获取 zap logger（兼容旧代码）
func GetLogger() *zap.Logger {
	return appCtx.GetZapLogger()
}

// GetZapLogger 获取 zap logger 单例
func (ctx *AppContext) GetZapLogger() *zap.Logger {
	return ctx.zapLogger
}

// GetStorageManager 获取存储管理器单例
func (ctx *AppContext) GetStorageManager() *storage.StorageManager {
	ctx.storageManagerOnce.Do(func() {
		manager, err := storage.NewStorageManager(ctx.Config)
		if err != nil {
			ctx.zapLogger.Error("Failed to initialize storage manager", zap.Error(err))
			ctx.storageManager = nil
			return
		}
		ctx.storageManager = manager
		ctx.zapLogger.Info("Storage manager initialized successfully",
			zap.String("provider", ctx.Config.Storage.Provider),
			zap.String("public_bucket", ctx.Config.Storage.Public.BucketName),
			zap.String("private_bucket", ctx.Config.Storage.Private.BucketName))
	})
	return ctx.storageManager
}

// GetFileHandler 获取文件处理器单例
func (ctx *AppContext) GetFileHandler() *handler.FileHandler {
	ctx.fileHandlerOnce.Do(func() {
		ctx.fileHandler = handler.NewFileHandler(ctx.GetStorageManager(), ctx.zapLogger)
	})
	return ctx.fileHandler
}

// GetContext 获取基础上下文
func GetContext() context.Context {
	return context.Background()
}

// Close 关闭资源
func Close() error {
	// 先同步 zap logger
	if appCtx.zapLogger != nil {
		_ = appCtx.zapLogger.Sync()
	}

	// 关闭存储连接
	if appCtx.storageManager != nil {
		if err := appCtx.storageManager.Close(); err != nil {
			appCtx.zapLogger.Warn("Failed to close storage manager", zap.Error(err))
		}
	}

	return nil
}
