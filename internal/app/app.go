package app

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/delivery/http/router"
	gormimpl "github.com/yuhang1130/gin-server/internal/infrastructure/database/gorm"
	redisimpl "github.com/yuhang1130/gin-server/internal/infrastructure/database/redis"
	"gorm.io/gorm"
)

// Server 应用服务结构体 (关键修正：导出结构体)
type Server struct {
	Engine *gin.Engine
	Config *config.Config
	server *http.Server
}

// NewServer 创建新的应用服务实例 (关键修正：工厂函数)
func NewServer(engine *gin.Engine, cfg *config.Config) *Server {
	return &Server{
		Engine: engine,
		Config: cfg,
		server: &http.Server{
			Addr:    ":" + cfg.Server.Port,
			Handler: engine,
			// 重要生产配置
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
			// 防止缓慢loris攻击
			ReadHeaderTimeout: 5 * time.Second,
		},
	}
}

// Run 启动HTTP服务器
func (s *Server) Run() error {
	log.Printf("Server starting on %s (env: %s)", s.server.Addr, s.Config.Server.Env)
	return s.server.ListenAndServe()
}

// Shutdown 优雅关闭服务器
func (s *Server) Shutdown(ctx context.Context) error {
	log.Println("Shutting down server...")

	// 关闭HTTP服务器
	if err := s.server.Shutdown(ctx); err != nil {
		return err
	}

	// 应用层清理逻辑
	cleanup()

	log.Println("Server shutdown complete")
	return nil
}

// RegisterRoutes 注册所有路由
func RegisterRoutes(r *gin.Engine, cfg *config.Config, db *gorm.DB) {
	// 1. 初始化基础设施
	redisConn := redisimpl.RDB // 从初始化包获取连接

	// 2. 创建仓库实例
	userRepo := gormimpl.NewUserRepository(db)
	sessionRepo := redisimpl.NewSessionRepository(redisConn)

	// 3. 注册路由
	router.Register(
		r,
		cfg,
		db,
		redisConn,
		userRepo,
		sessionRepo,
	)
}

// cleanup 应用级清理函数
func cleanup() {
	// 这里可以添加全局清理逻辑
	// 例如：发送关闭事件到消息队列
	// 例如：清理临时文件
}
