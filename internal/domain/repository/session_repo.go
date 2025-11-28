package repository

import (
	"context"
	"time"

	"github.com/yuhang1130/gin-server/internal/domain/model"
)

// SessionRepository 定义会话管理的领域层抽象
// 职责：管理用户会话生命周期，与具体存储实现解耦
type SessionRepository interface {
	// Create 创建新会话
	// ctx: 上下文对象，用于超时控制和追踪
	// session: 会话对象，包含用户ID、设备信息等
	// 返回错误：存储失败/参数无效
	Create(ctx context.Context, session *model.Session) error

	// GetByToken 通过令牌获取会话
	// token: 会话标识符（实际使用时应为令牌哈希值）
	// 返回：会话对象或错误（未找到/存储错误）
	GetByToken(ctx context.Context, token string) (*model.Session, error)

	// Delete 删除指定会话
	// token: 要删除的会话标识符
	// 返回错误：删除失败/会话不存在
	Delete(ctx context.Context, token string) error

	// InvalidateAllSessions 使特定用户的所有会话失效
	// userID: 目标用户ID
	// 返回错误：批量操作失败
	InvalidateAllSessions(ctx context.Context, userID uint) error

	// ListUserSessions 获取用户所有活跃会话
	// userID: 用户ID
	// 返回：会话列表或错误
	ListUserSessions(ctx context.Context, userID uint) ([]*model.Session, error)

	// GetSessionCount 获取会话计数 (速率限制专用)
	GetSessionCount(ctx context.Context, key string) (int, error)

	// IncrementSessionCount 增加会话计数 (速率限制专用)
	IncrementSessionCount(ctx context.Context, key string, expiry time.Duration) error

	// ResetSessionCount 重置会话计数 (测试/紧急使用)
	ResetSessionCount(ctx context.Context, key string) error

	// GetRateLimitInfo 获取速率限制详细信息
	GetRateLimitInfo(ctx context.Context, key string) (current, limit int, reset time.Time, err error)
}
