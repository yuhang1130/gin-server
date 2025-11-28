package middleware

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
)

// SessionConfig 会话策略配置
type SessionConfig struct {
	MaxSessionsPerUser int           // 单个用户最大会话数 (0=无限制)
	SessionIdleTimeout time.Duration // 会话空闲超时 (0=不检查)
	MaxDevicesPerUser  int           // 单个用户最大设备类型数 (0=无限制)
	CleanupInterval    time.Duration // 会话清理间隔
}

// SessionMiddleware 会话管理中间件
type SessionMiddleware struct {
	sessionRepo repository.SessionRepository
	userRepo    repository.UserRepository
	config      SessionConfig
}

// NewSessionMiddleware 创建新的会话中间件
func NewSessionMiddleware(
	sessionRepo repository.SessionRepository,
	userRepo repository.UserRepository,
	cfg SessionConfig,
) *SessionMiddleware {
	// 启动后台清理任务
	if cfg.CleanupInterval > 0 {
		go startSessionCleanup(sessionRepo, cfg.CleanupInterval)
	}

	return &SessionMiddleware{
		sessionRepo: sessionRepo,
		userRepo:    userRepo,
		config:      cfg,
	}
}

// Handle 会话中间件主逻辑
func (m *SessionMiddleware) Handle() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 仅处理认证请求
		if currentUser, exists := c.Get("currentUser"); exists {
			ctx := c.Request.Context()
			user := currentUser.(*model.ContextUser)

			// 2. 获取当前会话ID
			sessionID := c.GetString("sessionID")
			if sessionID == "" {
				errorx.AbortWithAppError(c, errorx.Unauthorized("missing session identifier"))
				return
			}

			// 3. 检查会话限制
			if err := m.checkSessionLimits(ctx, user.ID, sessionID); err != nil {
				errorx.AbortWithAppError(c, err)
				return
			}

			// 4. 更新会话活动时间
			m.updateSessionActivity(ctx, sessionID)
		}

		c.Next()
	}
}

// checkSessionLimits 检查会话限制
func (m *SessionMiddleware) checkSessionLimits(ctx context.Context, userID uint, currentSessionID string) error {
	// 1. 获取用户所有活跃会话
	sessions, err := m.sessionRepo.ListUserSessions(ctx, userID)
	if err != nil {
		return errorx.InternalServerError("session validation failed").WithInternal(err)
	}

	// 2. 会话数量限制
	if m.config.MaxSessionsPerUser > 0 && len(sessions) > m.config.MaxSessionsPerUser {
		// 3. 移除最旧的会话 (保留当前会话)
		sessions = removeOldestSessions(sessions, m.config.MaxSessionsPerUser, currentSessionID)

		// 4. 使多余会话失效
		for _, session := range sessions {
			if session.SessionID != currentSessionID {
				if err := m.sessionRepo.Delete(ctx, session.SessionID); err != nil {
					// 记录错误但不中断当前请求
					fmt.Printf("warning: failed to delete session %s: %v\n", session.SessionID, err)
				}
			}
		}

		return errorx.SecurityError("too many active sessions").WithDetails(
			fmt.Sprintf("maximum %d concurrent sessions allowed", m.config.MaxSessionsPerUser),
		)
	}

	// 5. 设备类型限制
	if m.config.MaxDevicesPerUser > 0 {
		devices := make(map[string]bool)
		for _, session := range sessions {
			devices[session.Device] = true
		}

		if len(devices) > m.config.MaxDevicesPerUser {
			return errorx.SecurityError("too many device types").WithDetails(
				fmt.Sprintf("maximum %d different device types allowed", m.config.MaxDevicesPerUser),
			)
		}
	}

	return nil
}

// updateSessionActivity 更新会话最后活动时间
func (m *SessionMiddleware) updateSessionActivity(ctx context.Context, sessionID string) {
	// 实际项目应使用异步更新或批处理
	// 这里简化实现
	go func() {
		// 1. 获取当前会话
		session, err := m.sessionRepo.GetByToken(context.Background(), sessionID)
		if err != nil {
			return
		}

		// 2. 更新活动时间 (延长过期时间)
		session.ExpiresAt = time.Now().Add(m.config.SessionIdleTimeout)

		// 3. 重建会话 (实际应使用更新操作)
		if err := m.sessionRepo.Delete(context.Background(), sessionID); err == nil {
			m.sessionRepo.Create(context.Background(), session)
		}
	}()
}

// startSessionCleanup 启动后台会话清理
func startSessionCleanup(repo repository.SessionRepository, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cleanupExpiredSessions(ctx, repo)
		cancel()
	}
}

// cleanupExpiredSessions 清理过期会话
func cleanupExpiredSessions(ctx context.Context, repo repository.SessionRepository) {
	// 1. 扫描所有用户会话 (生产环境应使用游标分批处理)
	// 这里简化实现，实际应使用SCAN命令
	userIDs := []uint{1, 2, 3} // 实际应从数据库获取活跃用户列表

	for _, userID := range userIDs {
		sessions, err := repo.ListUserSessions(ctx, userID)
		if err != nil {
			continue
		}

		for _, session := range sessions {
			if time.Now().After(session.ExpiresAt) {
				if err := repo.Delete(ctx, session.SessionID); err != nil {
					fmt.Printf("warning: failed to clean session %s: %v\n", session.SessionID, err)
				}
			}
		}
	}
}

// removeOldestSessions 移除最旧的会话 (保留当前会话)
func removeOldestSessions(sessions []*model.Session, max int, currentSessionID string) []*model.Session {
	if len(sessions) <= max {
		return sessions
	}

	// 1. 按创建时间排序
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].CreatedAt < sessions[j].CreatedAt
	})

	// 2. 过滤当前会话
	filtered := make([]*model.Session, 0, len(sessions))
	for _, s := range sessions {
		if s.SessionID != currentSessionID {
			filtered = append(filtered, s)
		}
	}

	// 3. 保留最新(max-1)个会话 (为当前会话留位置)
	if len(filtered) > max-1 {
		return filtered[len(filtered)-(max-1):]
	}

	return filtered
}

// SessionLimiter 会话限制装饰器
func (m *SessionMiddleware) SessionLimiter(maxSessions int) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 仅对认证用户生效
		if currentUser, exists := c.Get("currentUser"); exists {
			user := currentUser.(*model.ContextUser)

			// 获取当前活跃会话数
			sessions, err := m.sessionRepo.ListUserSessions(c.Request.Context(), user.ID)
			if err != nil {
				errorx.AbortWithAppError(c, errorx.InternalServerError("session check failed"))
				return
			}

			// 检查限制
			if len(sessions) >= maxSessions {
				// 自动登出最旧会话
				if len(sessions) > 0 {
					oldest := sessions[0]
					if err := m.sessionRepo.Delete(c.Request.Context(), oldest.SessionID); err != nil {
						errorx.AbortWithAppError(c, errorx.InternalServerError("session cleanup failed"))
						return
					}
				}
			}
		}

		c.Next()
	}
}

// DeviceFingerprint 从请求中提取设备指纹
func DeviceFingerprint(c *gin.Context) string {
	// 1. 优先使用客户端提供的设备标识
	device := c.GetHeader("X-Device-ID")
	if device != "" {
		return sanitizeDeviceID(device)
	}

	// 2. 回退到User-Agent + IP组合
	userAgent := c.GetHeader("User-Agent")
	ip := c.ClientIP()

	// 3. 生成设备指纹 (简化版)
	return fmt.Sprintf("%s|%s",
		strings.Split(userAgent, " ")[0], // 取浏览器/OS标识
		ip,
	)
}

// sanitizeDeviceID 清理设备ID
func sanitizeDeviceID(id string) string {
	// 移除潜在危险字符
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			return r
		}
		return -1
	}, id)
}

// AuditSession 会话审计中间件
func AuditSession(sessionRepo repository.SessionRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		if currentUser, exists := c.Get("currentUser"); exists {
			user := currentUser.(*model.ContextUser)
			sessionID := c.GetString("sessionID")

			// 记录关键操作
			if isSensitiveRoute(c.FullPath()) {
				logSessionActivity(c, user.ID, sessionID, "sensitive_operation")
			}
		}

		c.Next()
	}
}

// isSensitiveRoute 检查是否为敏感路由
func isSensitiveRoute(path string) bool {
	sensitivePaths := []string{
		"/api/v1/change-password",
		"/api/v1/delete-account",
		"/api/v1/payment",
		"/api/v1/admin",
	}

	for _, p := range sensitivePaths {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// logSessionActivity 记录会话活动 (简化版)
func logSessionActivity(c *gin.Context, userID uint, sessionID, action string) {
	// 实际项目应写入审计日志系统
	fmt.Printf("[AUDIT] User:%d Session:%s Action:%s IP:%s Time:%s\n",
		userID,
		sessionID,
		action,
		c.ClientIP(),
		time.Now().UTC().Format(time.RFC3339),
	)
}

// RateLimitSession 基于会话的速率限制
func RateLimitSession(sessionRepo repository.SessionRepository, requests int, window time.Duration) gin.HandlerFunc {
	// 简化实现，实际应使用令牌桶算法
	buckets := make(map[string]*time.Ticker)

	return func(c *gin.Context) {
		sessionID := c.GetString("sessionID")
		if sessionID == "" {
			c.Next()
			return
		}

		// 初始化速率桶
		if _, exists := buckets[sessionID]; !exists {
			ticker := time.NewTicker(window)
			buckets[sessionID] = ticker

			go func(id string) {
				<-ticker.C
				delete(buckets, id)
			}(sessionID)
		}

		// 检查请求计数
		key := fmt.Sprintf("ratelimit:%s", sessionID)
		count, _ := sessionRepo.GetSessionCount(c.Request.Context(), key)

		if count >= requests {
			errorx.AbortWithAppError(c, errorx.TooManyRequests("too many requests").WithCode(42901))
			return
		}

		// 增加计数
		sessionRepo.IncrementSessionCount(c.Request.Context(), key, window)

		c.Next()
	}
}
