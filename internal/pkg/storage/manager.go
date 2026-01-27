package storage

import (
	"fmt"

	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/pkg/storage/provider"
)

// ProviderType 存储提供商类型
type ProviderType string

const (
	ProviderAliyunOSS  ProviderType = "oss"
	ProviderTencentCOS ProviderType = "cos"
	ProviderAWSS3      ProviderType = "s3"
	ProviderHuaweiOBS  ProviderType = "obs"
	ProviderVolcaneTOS ProviderType = "tos"
)

// StorageManager 存储管理器，管理公有桶和私有桶两个客户端
type StorageManager struct {
	publicStorage  Storage // 公有桶客户端
	privateStorage Storage // 私有桶客户端
}

// NewStorageManager 创建存储管理器
func NewStorageManager(cfg *config.Config) (*StorageManager, error) {
	if cfg.Storage.Provider == "" {
		return nil, fmt.Errorf("%w: provider not configured", ErrInvalidProvider)
	}

	providerType := ProviderType(cfg.Storage.Provider)

	// 创建公有桶客户端
	publicStorage, err := createStorageClientFromConfig(cfg, providerType, cfg.Storage.Public, true)
	if err != nil {
		return nil, fmt.Errorf("failed to create public storage client: %w", err)
	}

	// 创建私有桶客户端
	privateStorage, err := createStorageClientFromConfig(cfg, providerType, cfg.Storage.Private, false)
	if err != nil {
		return nil, fmt.Errorf("failed to create private storage client: %w", err)
	}

	return &StorageManager{
		publicStorage:  publicStorage,
		privateStorage: privateStorage,
	}, nil
}

// GetPublicStorage 获取公有桶客户端
func (m *StorageManager) GetPublicStorage() Storage {
	return m.publicStorage
}

// GetPrivateStorage 获取私有桶客户端
func (m *StorageManager) GetPrivateStorage() Storage {
	return m.privateStorage
}

// Close 关闭所有存储客户端
func (m *StorageManager) Close() error {
	var errs []error

	// 使用辅助函数关闭存储客户端
	errs = append(errs, closeStorage(m.publicStorage, "public")...)
	errs = append(errs, closeStorage(m.privateStorage, "private")...)

	if len(errs) > 0 {
		return fmt.Errorf("errors closing storage clients: %v", errs)
	}

	return nil
}

// closeStorage 关闭单个存储客户端的辅助函数
func closeStorage(storage Storage, name string) []error {
	var errs []error
	if storage != nil {
		if err := storage.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close %s storage: %w", name, err))
		}
	}
	return errs
}

// createStorageClientFromConfig 从配置创建存储客户端的辅助函数
func createStorageClientFromConfig(
	cfg *config.Config,
	providerType ProviderType,
	bucketCfg config.BucketConfig,
	publicRead bool,
) (Storage, error) {
	// 构建 ProviderConfig
	providerCfg := &provider.ProviderConfig{
		Endpoint:   bucketCfg.Endpoint,
		AccessKey:  cfg.Storage.AccessKey,
		SecretKey:  cfg.Storage.SecretKey,
		BucketName: bucketCfg.BucketName,
		Region:     cfg.Storage.Region,
		BasePath:   bucketCfg.BasePath,
		PublicRead: publicRead,
	}

	return createStorageClient(providerType, providerCfg)
}

// createStorageClient 创建存储客户端的底层函数
func createStorageClient(providerType ProviderType, cfg *provider.ProviderConfig) (Storage, error) {
	switch providerType {
	case ProviderAliyunOSS:
		return provider.NewAliyunOSS(cfg)

	case ProviderTencentCOS:
		return provider.NewTencentCOS(cfg)

	case ProviderAWSS3:
		return provider.NewAWSS3(cfg)

	case ProviderHuaweiOBS:
		return provider.NewHuaweiOBS(cfg)

	case ProviderVolcaneTOS:
		return provider.NewVolcaneTOS(cfg)

	default:
		return nil, fmt.Errorf("%w: %s", ErrProviderNotSupported, providerType)
	}
}
