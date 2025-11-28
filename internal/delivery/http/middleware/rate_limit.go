package middleware

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
)

// RateLimitConfig 速率限制配置
type RateLimitConfig struct {
	Requests  int           // 窗口内允许的请求数
	Window    time.Duration // 时间窗口
	KeyPrefix string        // 键前缀 (用于分类限流)
}

// RateLimiter 速率限制中间件
type RateLimiter struct {
	sessionRepo repository.SessionRepository
	config      RateLimitConfig
}

func NewRateLimiter(sessionRepo repository.SessionRepository, cfg RateLimitConfig) *RateLimiter {
	return &RateLimiter{
		sessionRepo: sessionRepo,
		config:      cfg,
	}
}

// PerSession 基于会话的速率限制
func (rl *RateLimiter) PerSession(maxRequests int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 获取会话ID
		sessionID := c.GetString("sessionID")
		if sessionID == "" {
			// 未认证请求回退到IP限制
			rl.perIP(c, maxRequests, window)
			return
		}

		// 2. 生成限流键
		key := fmt.Sprintf("session:%s:%s", sessionID, c.FullPath())

		// 3. 检查速率限制
		rl.checkLimit(c, key, maxRequests, window)
	}
}

// perIP 基于IP的速率限制 (未认证请求)
func (rl *RateLimiter) perIP(c *gin.Context, maxRequests int, window time.Duration) {
	ip := c.ClientIP()
	key := fmt.Sprintf("ip:%s:%s", ip, c.FullPath())
	rl.checkLimit(c, key, maxRequests, window)
}

// checkLimit 执行速率限制检查
func (rl *RateLimiter) checkLimit(c *gin.Context, key string, maxRequests int, window time.Duration) {
	ctx := c.Request.Context()

	// 1. 获取当前计数
	count, err := rl.sessionRepo.GetSessionCount(ctx, key)
	if err != nil {
		// 降级：记录错误但允许请求通过
		fmt.Printf("rate limit check failed: %v\n", err)
		c.Next()
		return
	}

	// 2. 检查是否超过限制
	if count >= maxRequests {
		// 3. 获取重置时间
		_, _, resetTime, err := rl.sessionRepo.GetRateLimitInfo(ctx, key)
		if err != nil {
			resetTime = time.Now().Add(window)
		}

		// 4. 返回速率限制错误
		errorx.AbortWithAppError(c,
			errorx.RateLimitError(maxRequests, 0, resetTime),
		)
		return
	}

	// 5. 增加计数
	if err := rl.sessionRepo.IncrementSessionCount(ctx, key, window); err != nil {
		fmt.Printf("rate limit increment failed: %v\n", err)
	}

	// 6. 设置响应头 (标准X-RateLimit头)
	c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
	c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", maxRequests-count-1))
	c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(window).Unix()))

	c.Next()
}

// GlobalRateLimit 全局限流 (应用级)
func GlobalRateLimit(sessionRepo repository.SessionRepository, maxRequests int, window time.Duration) gin.HandlerFunc {
	limiter := NewRateLimiter(sessionRepo, RateLimitConfig{
		Requests: maxRequests,
		Window:   window,
	})

	return func(c *gin.Context) {
		key := fmt.Sprintf("global:%s", c.FullPath())
		limiter.checkLimit(c, key, maxRequests, window)
	}
}

// RateLimitPerIP 基于IP的速率限制
// 支持IPv4/IPv6和代理链
func RateLimitPerIP(
	sessionRepo repository.SessionRepository,
	maxRequests int,
	window time.Duration,
) gin.HandlerFunc {
	// 预计算重置时间戳
	resetTime := time.Now().Add(window).Unix()

	return func(c *gin.Context) {
		// 1. 获取真实客户端IP (考虑代理)
		ip := getRealIP(c)

		// 2. 生成速率限制键 (包含路由路径)
		key := fmt.Sprintf("ip:%s:%s", ip, c.FullPath())

		// 3. 检查速率限制
		if err := checkRateLimit(c, sessionRepo, key, maxRequests, window); err != nil {
			// 4. 记录拒绝请求 (用于安全分析)
			logRateLimitViolation(ip, c.FullPath(), maxRequests)

			// 5. 返回标准化错误
			errorx.AbortWithAppError(c,
				errorx.RateLimitError(maxRequests, 0, time.Unix(resetTime, 0)),
			)
			return
		}

		// 6. 设置响应头
		c.Header("X-RateLimit-Limit", fmt.Sprintf("%d", maxRequests))
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", resetTime))

		c.Next()
	}
}

// getRealIP 获取真实客户端IP
func getRealIP(c *gin.Context) string {
	// 1. 优先使用CF-Connecting-IP (Cloudflare)
	if cfIP := c.GetHeader("CF-Connecting-IP"); cfIP != "" {
		return cfIP
	}

	// 2. 尝试X-Forwarded-For (代理链)
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		// 取第一个IP (最接近客户端)
		ips := strings.Split(xff, ",")
		if len(ips) > 0 {
			clientIP := strings.TrimSpace(ips[0])
			// 验证IP格式
			if net.ParseIP(clientIP) != nil {
				return clientIP
			}
		}
	}

	// 3. 直接连接
	return c.ClientIP()
}

// checkRateLimit 执行速率限制检查
func checkRateLimit(
	c *gin.Context,
	sessionRepo repository.SessionRepository,
	key string,
	maxRequests int,
	window time.Duration,
) error {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 300*time.Millisecond)
	defer cancel()

	// 1. 获取当前计数
	count, err := sessionRepo.GetSessionCount(ctx, key)
	if err != nil {
		// 降级: 记录错误但允许请求通过
		fmt.Printf("rate limit check failed: %v\n", err)
		return nil
	}

	// 2. 检查限制
	if count >= maxRequests {
		return errorx.TooManyRequests("rate limit exceeded")
	}

	// 3. 增加计数 (原子操作)
	if err := sessionRepo.IncrementSessionCount(ctx, key, window); err != nil {
		fmt.Printf("rate limit increment failed: %v\n", err)
		// 降级: 仅记录错误
	}

	// 4. 更新剩余计数头
	c.Header("X-RateLimit-Remaining", fmt.Sprintf("%d", maxRequests-count-1))

	return nil
}

// logRateLimitViolation 记录违规 (简化版)
func logRateLimitViolation(ip, path string, limit int) {
	// 实际应发送到安全事件总线
	eventID := uuid.New().String()
	fmt.Printf(
		"[SECURITY] RateLimitViolation | EventID:%s | IP:%s | Path:%s | Limit:%d | Time:%s\n",
		eventID,
		ip,
		path,
		limit,
		time.Now().UTC().Format(time.RFC3339),
	)

	// 企业级实现: 发送到SIEM系统
	// securityEventBus.Publish(&RateLimitEvent{
	//     EventID:  eventID,
	//     IP:       ip,
	//     Path:     path,
	//     Limit:    limit,
	//     Occurred: time.Now(),
	// })
}
