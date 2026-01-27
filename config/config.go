package config

import (
	"log"
	"strings"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

type Config struct {
	Server struct {
		Port                string `mapstructure:"port"`
		Mode                string `mapstructure:"mode"`
		CorsAllowed         string `mapstructure:"cors_allowed"`
		MaxBodySize         int64  `mapstructure:"max_body_size"`         // 最大请求体大小，单位字节
		MaxMultipartMemory  int64  `mapstructure:"max_multipart_memory"`  // 文件上传内存阈值，单位字节，超过此大小的文件会存储在临时文件中
		IsDev               bool   `mapstructure:"is_dev"`
		IsQa                bool   `mapstructure:"is_qa"`
		IsProd              bool   `mapstructure:"is_prod"`
	} `mapstructure:"server"`

	Storage struct {
		Provider  string       `mapstructure:"provider"`   // oss, cos, s3, obs, tos
		AccessKey string       `mapstructure:"access_key"` // 访问密钥
		SecretKey string       `mapstructure:"secret_key"` // 密钥
		Region    string       `mapstructure:"region"`     // 区域
		Public    BucketConfig `mapstructure:"public"`     // 公有桶配置
		Private   BucketConfig `mapstructure:"private"`    // 私有桶配置
	} `mapstructure:"storage"`
}

// BucketConfig 存储桶配置
type BucketConfig struct {
	Endpoint   string `mapstructure:"endpoint"`    // 服务端点
	BucketName string `mapstructure:"bucket_name"` // 存储桶名称
	BasePath   string `mapstructure:"base_path"`   // 基础路径前缀
}

func LoadConfig() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("./config")
	viper.AddConfigPath("/etc/app/config")
	viper.AddConfigPath("$HOME/.app/config")

	// 读取环境变量
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			log.Println("No config file found, using environment variables")
		} else {
			return nil, err
		}
	}

	// 监听配置文件变化
	viper.OnConfigChange(func(e fsnotify.Event) {
		log.Println("Config file changed:", e.Name)
	})
	viper.WatchConfig()

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	// 设置默认值
	setDefaults(&config)
	// log.Printf("Parse Config Success. %+v \n", config)

	return &config, nil
}

func setDefaults(config *Config) {
	if config.Server.Port == "" {
		config.Server.Port = "8080"
	}
	if config.Server.Mode == "" {
		config.Server.Mode = "dev"
	}
	if config.Server.MaxBodySize == 0 {
		config.Server.MaxBodySize = 50 * 1024 * 1024 // 默认 50MB
	}
	if config.Server.MaxMultipartMemory == 0 {
		config.Server.MaxMultipartMemory = 10 * 1024 * 1024 // 默认 10MB，超过此大小的文件会存储在临时文件中
	}
	switch config.Server.Mode {
	case "debug", "dev":
		config.Server.IsDev = true
	case "qa":
		config.Server.IsQa = true
	case "production":
		config.Server.IsProd = true
	}
	// 其他默认值设置...
}
