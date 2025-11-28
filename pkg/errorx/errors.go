package errorx

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

// AppError 应用级错误结构
type AppError struct {
	Code        int         `json:"code"`              // 业务错误码
	HTTPStatus  int         `json:"http_status"`       // HTTP状态码
	Message     string      `json:"message"`           // 用户友好消息
	InternalMsg string      `json:"-"`                 // 内部详细信息（不暴露给前端）
	Details     interface{} `json:"details,omitempty"` // 验证错误详情
	Stack       string      `json:"stack,omitempty"`   // 错误堆栈（仅开发环境）
}

// 错误码范围定义
const (
	SystemBase     = 10000 // 10000-19999: 系统错误
	ValidationBase = 20000 // 20000-29999: 验证错误
	AuthBase       = 30000 // 30000-39999: 认证授权错误
	DatabaseBase   = 40000 // 40000-49999: 数据库错误
	ExternalBase   = 50000 // 50000-59999: 外部服务错误
	SecurityBase   = 60000 // 60000-69999: 安全相关错误
	ThirdPartyBase = 70000 // 70000-79999: 第三方服务错误
)

// 预定义标准错误
var (
	// 系统错误
	ErrNotFound        = New(10004, http.StatusNotFound, "Resource not found")
	ErrUnauthorized    = New(10001, http.StatusUnauthorized, "Unauthorized")
	ErrForbidden       = New(10003, http.StatusForbidden, "Forbidden")
	ErrConflict        = New(10009, http.StatusConflict, "Conflict")
	ErrInternalServer  = New(10000, http.StatusInternalServerError, "Internal server error")
	ErrTooManyRequests = New(10010, http.StatusTooManyRequests, "Too many requests") // RFC 6585

	// 验证错误
	ErrValidation = New(20000, http.StatusBadRequest, "Validation failed")

	// 认证错误
	ErrTokenExpired = New(30001, http.StatusUnauthorized, "Token expired")
	ErrInvalidToken = New(30002, http.StatusUnauthorized, "Invalid token")
	ErrTokenRevoked = New(30003, http.StatusUnauthorized, "Token revoked")

	// 数据库错误
	ErrDatabase = New(40000, http.StatusInternalServerError, "Database error")
)

// New 创建新的AppError
func New(code int, httpStatus int, message string) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: httpStatus,
		Message:    message,
	}
}

// Error 实现error接口
func (e *AppError) Error() string {
	if e.InternalMsg != "" {
		return fmt.Sprintf("[code=%d] %s: %s", e.Code, e.Message, e.InternalMsg)
	}
	return fmt.Sprintf("[code=%d] %s", e.Code, e.Message)
}

// WithInternal 设置内部错误详情
func (e *AppError) WithInternal(err error) *AppError {
	if err != nil {
		e.InternalMsg = err.Error()
	}
	return e
}

// WithCode 覆盖默认错误码
func (e *AppError) WithCode(code int) *AppError {
	e.Code = code
	return e
}

// WithDetails 附加详细错误信息
func (e *AppError) WithDetails(details interface{}) *AppError {
	e.Details = details
	return e
}

// WithStack 添加堆栈信息
func (e *AppError) WithStack(stack string) *AppError {
	e.Stack = stack
	return e
}

// WithRetryAfter 添加重试建议 (秒数)
func (e *AppError) WithRetryAfter(seconds int) *AppError {
	if seconds > 0 {
		if details, ok := e.Details.(map[string]int); ok {
			details["retry_after"] = seconds
		} else {
			e.Details = map[string]int{"retry_after": seconds}
		}
	}
	return e
}

// Is 检查错误类型
func (e *AppError) Is(target error) bool {
	t, ok := target.(*AppError)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

// Gin集成方法
func AbortWithAppError(c *gin.Context, err error) {
	var appErr *AppError

	// 1. 错误类型转换
	switch e := err.(type) {
	case *AppError:
		appErr = e
	case validator.ValidationErrors:
		appErr = ErrValidation.WithDetails(parseValidationError(e))
	case error:
		if errors.As(e, &appErr) {
			// 已是AppError
		} else if strings.Contains(e.Error(), "record not found") || errors.Is(e, gorm.ErrRecordNotFound) {
			appErr = ErrNotFound.WithInternal(e)
		} else if strings.Contains(e.Error(), "validation failed") {
			appErr = ErrValidation.WithInternal(e)
		} else if strings.Contains(e.Error(), "duplicate key") {
			appErr = ErrConflict.WithInternal(e)
		} else if strings.Contains(e.Error(), "rate limit exceeded") || strings.Contains(e.Error(), "too many requests") {
			appErr = ErrTooManyRequests.WithInternal(e)
		} else {
			appErr = InternalServerError("unexpected error").WithInternal(e)
		}
	default:
		appErr = InternalServerError("unknown error type")
	}

	// 2. 特殊处理速率限制
	if appErr.HTTPStatus == http.StatusTooManyRequests {
		// 设置标准Retry-After头
		if details, ok := appErr.Details.(map[string]interface{}); ok {
			if retryAfter, exists := details["retry_after"]; exists {
				if seconds, ok := retryAfter.(int); ok {
					c.Header("Retry-After", fmt.Sprintf("%d", seconds))
				}
			}
		}

		// 添加X-RateLimit头 (兼容GitHub API标准)
		c.Header("X-RateLimit-Limit", "100")
		c.Header("X-RateLimit-Remaining", "0")
		c.Header("X-RateLimit-Reset", fmt.Sprintf("%d", time.Now().Add(1*time.Minute).Unix()))
	}

	// 3. 开发环境添加堆栈
	if gin.Mode() != gin.ReleaseMode {
		appErr.Stack = getStackTrace(3)
	}

	// 4. 记录错误日志
	if appErr.HTTPStatus >= 500 || strings.Contains(appErr.InternalMsg, "panic") {
		logError(appErr, c)
	}

	// 5. 返回响应
	c.AbortWithStatusJSON(appErr.HTTPStatus, gin.H{
		"error": appErr,
	})
}

// AbortWithValidationError 专门处理验证错误
func AbortWithValidationError(c *gin.Context, err error) {
	if ve, ok := err.(validator.ValidationErrors); ok {
		details := parseValidationError(ve)
		AbortWithAppError(c, ErrValidation.WithDetails(details))
		return
	}
	AbortWithAppError(c, ErrValidation.WithInternal(err))
}

// 错误工厂函数
func NotFound(message string) *AppError {
	return New(10004, http.StatusNotFound, message)
}

func Unauthorized(message string) *AppError {
	return New(10001, http.StatusUnauthorized, message)
}

func Forbidden(message string) *AppError {
	return New(10003, http.StatusForbidden, message)
}

func Conflict(message string) *AppError {
	return New(10009, http.StatusConflict, message)
}

func DatabaseError(message string, err error) *AppError {
	return New(DatabaseBase, http.StatusInternalServerError, message).WithInternal(err)
}

func ValidationError(message string) *AppError {
	return New(ValidationBase, http.StatusBadRequest, message)
}

func InternalServerError(message string) *AppError {
	return New(10000, http.StatusInternalServerError, message)
}

func TokenExpired(message string) *AppError {
	return New(AuthBase+1, http.StatusUnauthorized, message)
}

func InvalidToken(message string) *AppError {
	return New(AuthBase+2, http.StatusUnauthorized, message)
}

func TokenRevoked(message string) *AppError {
	return New(AuthBase+3, http.StatusUnauthorized, message)
}

// 新增: TooManyRequests 方法
func TooManyRequests(message string) *AppError {
	return New(10010, http.StatusTooManyRequests, message)
}

// RateLimitError 专用速率限制构造器
func RateLimitError(limit, remaining int, reset time.Time) *AppError {
	return TooManyRequests("rate limit exceeded").
		WithDetails(gin.H{
			"limit":     limit,
			"remaining": remaining,
			"reset":     reset.Unix(),
		}).
		WithRetryAfter(int(reset.Sub(time.Now()).Seconds()))
}

// SecurityError 安全相关错误
func SecurityError(message string) *AppError {
	return New(SecurityBase, http.StatusForbidden, message).
		WithDetails("Security policy violation").
		WithCode(60001)
}

// 辅助函数
func parseValidationError(errs validator.ValidationErrors) map[string]string {
	details := make(map[string]string)
	for _, e := range errs {
		field := e.Field()
		tag := e.Tag()

		switch tag {
		case "required":
			details[field] = fmt.Sprintf("%s is required", field)
		case "email":
			details[field] = "invalid email format"
		case "min":
			details[field] = fmt.Sprintf("%s must be at least %s characters", field, e.Param())
		case "max":
			details[field] = fmt.Sprintf("%s must be at most %s characters", field, e.Param())
		case "alphanum":
			details[field] = fmt.Sprintf("%s must be alphanumeric", field)
		case "eqfield":
			details[field] = fmt.Sprintf("%s must match %s", field, e.Param())
		default:
			details[field] = fmt.Sprintf("invalid %s", field)
		}
	}
	return details
}

func getStackTrace(skip int) string {
	buf := make([]byte, 4096)
	n := runtime.Stack(buf, false)
	return string(buf[:n])
}

func logError(err *AppError, c *gin.Context) {
	// 实际项目应使用结构化日志
	fmt.Printf(
		"[ERROR] [%s] %s %s | Code: %d | Internal: %s | Client: %s\n",
		time.Now().Format("2006-01-02 15:04:05"),
		c.Request.Method,
		c.Request.URL.Path,
		err.Code,
		err.InternalMsg,
		c.ClientIP(),
	)
}

// IsNotFoundError 检查错误是否为"未找到"错误
// 支持三种判断方式：
// 1. 标准 errors.Is 机制
// 2. 错误码精确匹配 (10004)
// 3. HTTP状态码匹配 (404)
func IsNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	// 1. 标准 errors.Is 检查
	if errors.Is(err, ErrNotFound) {
		return true
	}

	// 2. 检查 AppError 类型
	var appErr *AppError
	if errors.As(err, &appErr) {
		// 2.1 精确错误码匹配 (10004)
		if appErr.Code == 10004 {
			return true
		}
		// 2.2 HTTP 404 状态码匹配
		if appErr.HTTPStatus == http.StatusNotFound {
			return true
		}
		// 2.3 业务错误码范围匹配 (10000-19999 且包含 "not found")
		if appErr.Code >= SystemBase && appErr.Code < SystemBase+1000 {
			if strings.Contains(strings.ToLower(appErr.Message), "not found") ||
				strings.Contains(strings.ToLower(appErr.InternalMsg), "not found") {
				return true
			}
		}
	}

	// 3. 检查 GORM 特定错误
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true
	}

	// 4. 检查字符串包含 (最后手段)
	errStr := err.Error()
	return strings.Contains(strings.ToLower(errStr), "not found") ||
		strings.Contains(strings.ToLower(errStr), "does not exist") ||
		strings.Contains(strings.ToLower(errStr), "no record")
}
