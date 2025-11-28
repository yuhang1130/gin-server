package redisimpl

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"
	"github.com/yuhang1130/gin-server/config"
)

// RDB 全局Redis客户端 (仅用于初始化)
var RDB *redis.Client

// Init 初始化Redis连接
func Init(cfg *config.RedisConfig) {
	opt := &redis.Options{
		Addr:            cfg.Addr,
		Password:        cfg.Password,
		DB:              cfg.DB,
		PoolSize:        cfg.PoolSize,
		ConnMaxIdleTime: cfg.IdleTimeout,
		DialTimeout:     5 * time.Second, // 连接超时
		ReadTimeout:     3 * time.Second, // 读超时
		MaintNotificationsConfig: &maintnotifications.Config{
			Mode: maintnotifications.ModeDisabled, // 禁用维护通知（避免标准 Redis 服务器的警告）
		},
	}

	RDB = redis.NewClient(opt)

	// 测试连接
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if _, err := RDB.Ping(ctx).Result(); err != nil {
		panic("failed to connect redis: " + err.Error())
	} else {
		log.Println("Redis connected successfully")
	}

	// 启动后台健康检查
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			if _, err := RDB.Ping(ctx).Result(); err != nil {
				// 实际生产环境应触发告警
				fmt.Printf("redis health check failed: %v\n", err)
			}
			cancel()
		}
	}()
}
