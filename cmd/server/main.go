package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/app"
	gormimpl "github.com/yuhang1130/gin-server/internal/infrastructure/database/gorm"
	redisimpl "github.com/yuhang1130/gin-server/internal/infrastructure/database/redis"
	"github.com/yuhang1130/gin-server/internal/infrastructure/logger"
)

func main() {
	// 1. 初始化配置
	cfg := config.Load()

	// 2. 设置Gin模式
	switch cfg.Server.Env {
	case "debug":
		gin.SetMode(gin.DebugMode)
	case "production":
		gin.SetMode(gin.ReleaseMode)
	default:
		gin.SetMode(gin.TestMode)
	}

	// 3. 初始化日志
	logger.Init()
	defer func() {
		_ = logger.Log.Sync()
	}()

	// 4. 初始化数据库
	db := gormimpl.Init(&cfg.Database)
	defer func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}()

	// 5. 初始化Redis
	redisimpl.Init(&cfg.Redis)
	defer func() {
		_ = redisimpl.RDB.Close()
	}()

	// 6. 创建HTTP引擎
	engine := gin.New()
	engine.Use(gin.Recovery())
	engine.Use(logger.GinLogger())

	// 7. 注册路由 (关键修正：使用app包函数而非变量)
	app.RegisterRoutes(engine, cfg, db)

	// 8. 创建应用服务 (关键修正：使用app.Server结构体)
	server := app.NewServer(engine, cfg)

	// 9. 启动服务
	go func() {
		if err := server.Run(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	// 10. 优雅关机
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("server shutdown failed: %v", err)
	}

	log.Println("Server gracefully stopped")
}
