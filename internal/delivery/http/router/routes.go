package router

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/delivery/http/handler"
	"github.com/yuhang1130/gin-server/internal/delivery/http/middleware"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
	"gorm.io/gorm"
)

// Register 注册所有应用路由
// 遵循分层安全设计：公共路由 -> 认证路由 -> 敏感操作路由
func Register(
	r *gin.Engine,
	cfg *config.Config,
	db *gorm.DB,
	redis *redis.Client,
	userRepo repository.UserRepository,
	sessionRepo repository.SessionRepository,
) {
	// 全局速率限制 (防DDoS)
	r.Use(middleware.GlobalRateLimit(sessionRepo, 1000, time.Minute))
	// 请求ID注入 (用于分布式追踪)
	r.Use(middleware.RequestID())

	// 创建所有处理程序 (统一实例化)
	authHandler := handler.NewAuthHandler(userRepo, sessionRepo, cfg)
	userHandler := handler.NewUserHandler(userRepo)

	// 健康检查
	r.GET("/health", healthCheck)
	r.GET("/ready", readyCheck(db, redis))

	// 公共路由 (无需认证)
	public := r.Group("/api/v1")
	{
		// 用户注册 (带IP限流)
		registerGroup := public.Group("/register")
		registerGroup.Use(middleware.RateLimitPerIP(sessionRepo, 5, 15*time.Minute))
		{
			registerGroup.POST("", userHandler.Register)
		}

		// 认证相关路由 (特殊限流策略)
		authGroup := public.Group("/auth")
		authGroup.Use(middleware.RateLimitPerIP(sessionRepo, 10, 15*time.Minute))
		{
			authGroup.POST("/login", authHandler.Login)
			authGroup.POST("/refresh", authHandler.RefreshToken)
			// authGroup.POST("/forgot-password", authHandler.ForgotPassword)
			// authGroup.POST("/reset-password", authHandler.ResetPassword)
		}
	}

	// 认证路由 (需要JWT)
	jwtMW := middleware.JWTAuth(&cfg.JWT, userRepo, sessionRepo)
	protected := r.Group("/api/v1")
	protected.Use(jwtMW)

	// 会话管理中间件 (在JWT验证后应用)
	sessionConfig := middleware.SessionConfig{
		MaxSessionsPerUser: 5,
		MaxDevicesPerUser:  3,
		SessionIdleTimeout: 30 * time.Minute,
		CleanupInterval:    1 * time.Hour,
	}
	sessionMW := middleware.NewSessionMiddleware(sessionRepo, userRepo, sessionConfig)

	sessionGroup := protected.Group("/")
	sessionGroup.Use(sessionMW.Handle())
	sessionGroup.Use(middleware.AuditSession(sessionRepo))
	{
		// 用户资料路由
		sessionGroup.POST("/profile/info", userHandler.GetProfile)
		// sessionGroup.POST("/profile/update", userHandler.UpdateProfile)

		// 会话管理路由
		sessionGroup.POST("/logout", authHandler.Logout)
		// sessionGroup.POST("/sessions/list", userHandler.ListSessions)
		// sessionGroup.POST("/sessions/remove", userHandler.RevokeSession)

		// 敏感操作路由组 (额外保护)
		sensitive := sessionGroup.Group("/sensitive")

		// 速率限制 (5次/分钟)
		// sensitive.Use(middleware.RateLimitPerSession(sessionRepo, 5, time.Minute))

		// 敏感操作审计
		// sensitive.Use(middleware.SensitiveOperationAudit())

		{
			sensitive.POST("/change-password", userHandler.ChangePassword)
			// sensitive.POST("/delete-account", userHandler.DeleteAccount)
		}

		// 管理路由 (仅限管理员)
		// admin := sessionGroup.Group("/admin")
		// admin.Use(middleware.RoleRequired("admin"))
		// {
		// 	admin.POST("/users/list", userHandler.ListAllUsers)
		// 	admin.POST("/users/info", userHandler.GetUserByID)
		// 	admin.POST("/users/update", userHandler.UpdateUser)
		// 	admin.POST("/users/delete", userHandler.DeleteUser)
		// }
	}

	// 调试路由 (仅开发环境)
	if cfg.Server.Env == "development" {
		debug := r.Group("/debug")
		{
			debug.GET("/pprof/*any", gin.WrapH(http.DefaultServeMux))
			debug.POST("/error", simulateError)
			debug.GET("/config", func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"config": cfg})
			})
		}
	}

	// 全局错误处理
	r.NoRoute(func(c *gin.Context) {
		errorx.AbortWithAppError(c, errorx.NotFound("route not found"))
	})

	r.NoMethod(func(c *gin.Context) {
		errorx.AbortWithAppError(c, errorx.NotFound("method not allowed"))
	})

}

// healthCheck 健康检查端点
func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"version": "1.0.0",
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

// readyCheck 就绪检查端点 (验证依赖服务)
func readyCheck(
	db *gorm.DB,
	redis *redis.Client,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		// 1. 检查数据库连接
		sqlDB, err := db.DB()
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":   "database not ready",
				"details": err.Error(),
			})
			return
		}

		if err := sqlDB.Ping(); err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":   "database not ready",
				"details": err.Error(),
			})
			return
		}

		// 2. 检查Redis连接
		if _, err := redis.Ping(ctx).Result(); err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error":   "redis not ready",
				"details": err.Error(),
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":       "ready",
			"dependencies": []string{"database", "redis"},
			"time":         time.Now().UTC().Format(time.RFC3339),
		})
	}
}

// simulateError 模拟错误 (开发环境专用)
func simulateError(c *gin.Context) {
	var req struct {
		ErrorType string `json:"error_type" binding:"required,oneof=validation database security internal"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		errorx.AbortWithValidationError(c, err)
		return
	}

	switch req.ErrorType {
	case "validation":
		errorx.AbortWithValidationError(c, fmt.Errorf("field is required (simulated)"))
	case "database":
		errorx.AbortWithAppError(c, errorx.DatabaseError("simulated database failure", fmt.Errorf("connection timeout")))
	case "security":
		errorx.AbortWithAppError(c, errorx.SecurityError("simulated security violation"))
	case "internal":
		panic("simulated panic") // 触发全局panic恢复
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid error type"})
	}
}
