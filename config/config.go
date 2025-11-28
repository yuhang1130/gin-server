package config

import (
	"log"
	"os"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	JWT      JWTConfig
}

type ServerConfig struct {
	Port string
	Env  string
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	MaxIdleConns    int
	MaxOpenConns    int
	ConnMaxLifetime time.Duration
}

type RedisConfig struct {
	Addr        string
	Password    string
	DB          int
	PoolSize    int
	IdleTimeout time.Duration
}

type JWTConfig struct {
	SecretKey          string
	AccessTokenExpire  time.Duration
	RefreshTokenExpire time.Duration
}

func Load() *Config {
	viper.SetConfigFile("config/config.yaml")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("Error reading config file: %s", err)
	}

	// 优先使用环境变量覆盖
	viper.SetDefault("JWT_SECRET_KEY", os.Getenv("JWT_SECRET_KEY"))

	cfg := &Config{
		Server: ServerConfig{
			Port: viper.GetString("server.port"),
			Env:  viper.GetString("server.env"),
		},
		Database: DatabaseConfig{
			Host:            viper.GetString("database.host"),
			Port:            viper.GetString("database.port"),
			User:            viper.GetString("database.user"),
			Password:        viper.GetString("database.password"),
			Name:            viper.GetString("database.name"),
			MaxIdleConns:    viper.GetInt("database.max_idle_conns"),
			MaxOpenConns:    viper.GetInt("database.max_open_conns"),
			ConnMaxLifetime: viper.GetDuration("database.conn_max_lifetime") * time.Second,
		},
		Redis: RedisConfig{
			Addr:        viper.GetString("redis.addr"),
			Password:    viper.GetString("redis.password"),
			DB:          viper.GetInt("redis.db"),
			PoolSize:    viper.GetInt("redis.pool_size"),
			IdleTimeout: viper.GetDuration("redis.idle_timeout") * time.Second,
		},
		JWT: JWTConfig{
			SecretKey:          viper.GetString("jwt.secret_key"),
			AccessTokenExpire:  viper.GetDuration("jwt.access_token_expire") * time.Hour,
			RefreshTokenExpire: viper.GetDuration("jwt.refresh_token_expire") * time.Hour,
		},
	}

	if cfg.JWT.SecretKey == "" {
		log.Fatal("JWT secret key is required")
	}

	return cfg
}
