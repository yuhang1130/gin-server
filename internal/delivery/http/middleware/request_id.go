package middleware

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	requestIDHeader = "X-Request-ID"
)

// RequestID 为每个请求生成唯一ID
// 实现W3C Trace Context标准
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 尝试从传入请求获取RequestID
		requestID := getRequestIDFromHeaders(c)

		// 2. 生成新ID (如果不存在)
		if requestID == "" {
			requestID = generateRequestID()
		}

		// 3. 注入到上下文
		// ctx := context.WithValue(c.Request.Context(), "requestID", requestID)
		// ctx := context.WithValue(c.Request.Context(), trace.RequestIDKey, requestID)
		// ctx = trace.InjectTraceContext(ctx, c.Request.Header) // 传播分布式追踪

		// 4. 更新请求上下文
		// c.Request = c.Request.WithContext(ctx)

		// 5. 设置响应头
		c.Header(requestIDHeader, requestID)

		// 6. 用于日志追踪
		c.Set("requestID", requestID)

		// 7. 记录请求开始时间 (用于延迟监控)
		start := time.Now()
		c.Set("startTime", start)

		c.Next()

		// 8. 记录延迟指标 (生产环境应使用Prometheus)
		duration := time.Since(start)
		if duration > 1*time.Second {
			// 记录慢请求 (实际应通过指标系统)
			fmt.Printf("[SLOW REQUEST] ID:%s Method:%s Path:%s Duration:%v\n",
				requestID, c.Request.Method, c.Request.URL.Path, duration)
		}
	}
}

// getRequestIDFromHeaders 从请求头获取RequestID
func getRequestIDFromHeaders(c *gin.Context) string {
	// 1. 优先使用标准Header
	if id := c.GetHeader(requestIDHeader); id != "" {
		return sanitizeID(id)
	}

	// 2. 尝试OpenTelemetry TraceParent
	if traceParent := c.GetHeader("Traceparent"); traceParent != "" {
		// 提取TraceID (W3C格式: 00-<trace-id>-<parent-id>-<flags>)
		parts := strings.Split(traceParent, "-")
		if len(parts) >= 2 {
			return "trace-" + parts[1]
		}
	}

	// 3. 尝试兼容性Header
	compatHeaders := []string{
		"X-Correlation-ID",
		"X-Trace-ID",
		"X-Amzn-Trace-Id",
	}
	for _, header := range compatHeaders {
		if id := c.GetHeader(header); id != "" {
			return sanitizeID(id)
		}
	}

	return ""
}

// generateRequestID 生成符合RFC 4122的UUIDv4
func generateRequestID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		// 降级方案 (实际应记录错误)
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}

	// 设置UUIDv4版本位
	b[6] = (b[6] & 0x0f) | 0x40
	// 设置变体位
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// sanitizeID 清理ID中的危险字符
func sanitizeID(id string) string {
	// 移除非UUID字符 (允许: 0-9, a-f, A-F, -)
	return strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') || r == '-' {
			return r
		}
		return -1
	}, id)
}
