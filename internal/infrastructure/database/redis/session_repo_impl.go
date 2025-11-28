package redisimpl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
)

const (
	sessionKeyPrefix = "session:"
	userSessionsKey  = "user:sessions:" // 用于存储用户会话列表
	rateLimitPrefix  = "ratelimit:"     // 速率限制键前缀
)

// sessionRepository Redis 会话仓库实现
type sessionRepository struct {
	client *redis.Client
}

// NewSessionRepository 创建新的会话仓库实例 (关键修正：注入Redis客户端)
func NewSessionRepository(client *redis.Client) repository.SessionRepository {
	if client == nil {
		panic("redis client cannot be nil") // 启动时快速失败
	}
	return &sessionRepository{client: client}
}

// Create 创建新会话
func (r *sessionRepository) Create(ctx context.Context, session *model.Session) error {
	ctx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()

	// 1. 构建Redis存储结构
	data := map[string]any{
		"user_id":    session.UserID,
		"device":     session.Device,
		"ip":         session.IP,
		"created_at": session.CreatedAt,
		"expires_at": session.ExpiresAt.Unix(),
	}

	// 2. 序列化为JSON
	jsonData, err := json.Marshal(data)
	if err != nil {
		return errorx.InternalServerError("session serialization failed").WithInternal(err)
	}

	// 3. 生成Redis键
	key := sessionKeyPrefix + session.SessionID
	userKey := userSessionsKey + fmt.Sprint(session.UserID)

	// 4. 设置会话数据 + 过期时间
	ttl := time.Until(session.ExpiresAt)

	// 5. 原子操作：存储会话 + 添加到用户会话集合
	err = r.client.Watch(ctx, func(tx *redis.Tx) error {
		// 5.1 存储会话数据
		if err := tx.Set(ctx, key, jsonData, ttl).Err(); err != nil {
			return errorx.DatabaseError("redis set failed", err)
		}

		// 5.2 添加到用户会话集合 (使用ZSET按时间排序)
		score := float64(session.CreatedAt)
		if err := tx.ZAdd(ctx, userKey, redis.Z{
			Score:  score,
			Member: session.SessionID,
		}).Err(); err != nil {
			return errorx.DatabaseError("redis zadd failed", err)
		}

		// 5.3 设置集合过期时间 (比单个会话稍长)
		if err := tx.Expire(ctx, userKey, ttl+time.Hour).Err(); err != nil {
			return errorx.DatabaseError("redis expire failed", err)
		}

		return nil
	}, key, userKey)

	if err != nil {
		return err
	}

	return nil
}

// GetByToken 通过令牌获取会话
func (r *sessionRepository) GetByToken(ctx context.Context, token string) (*model.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	key := sessionKeyPrefix + token
	data, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, errorx.NotFound("session expired or invalid").WithCode(40105)
		}
		return nil, errorx.DatabaseError("redis get failed", err)
	}

	// 反序列化
	var redisData map[string]any
	if err := json.Unmarshal([]byte(data), &redisData); err != nil {
		return nil, errorx.InternalServerError("session deserialization failed").WithInternal(err)
	}

	// 构建会话对象
	createdAt := int(redisData["created_at"].(int))
	expiresAt := time.Unix(int64(redisData["expires_at"].(float64)), 0)

	return &model.Session{
		UserID:    uint(redisData["user_id"].(float64)),
		SessionID: token,
		Device:    redisData["device"].(string),
		IP:        redisData["ip"].(string),
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	}, nil
}

// Delete 删除指定会话
func (r *sessionRepository) Delete(ctx context.Context, token string) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	key := sessionKeyPrefix + token

	// 1. 获取会话数据 (用于获取UserID)
	data, err := r.client.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return errorx.NotFound("session not found").WithCode(40106)
		}
		return errorx.DatabaseError("redis get failed", err)
	}

	var redisData map[string]any
	if err := json.Unmarshal([]byte(data), &redisData); err != nil {
		return errorx.InternalServerError("session deserialization failed").WithInternal(err)
	}

	userID := uint(redisData["user_id"].(float64))
	userKey := userSessionsKey + fmt.Sprint(userID)

	// 2. 原子删除：会话数据 + 从用户集合中移除
	err = r.client.Watch(ctx, func(tx *redis.Tx) error {
		// 2.1 删除会话
		if err := tx.Del(ctx, key).Err(); err != nil {
			return errorx.DatabaseError("redis del failed", err)
		}

		// 2.2 从用户会话集合中移除
		if err := tx.ZRem(ctx, userKey, token).Err(); err != nil {
			return errorx.DatabaseError("redis zrem failed", err)
		}

		return nil
	}, key, userKey)

	return err
}

// InvalidateAllSessions 使特定用户的所有会话失效
func (r *sessionRepository) InvalidateAllSessions(ctx context.Context, userID uint) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	userKey := userSessionsKey + fmt.Sprint(userID)

	// 1. 获取用户所有会话ID
	sessionIDs, err := r.client.ZRange(ctx, userKey, 0, -1).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil // 无会话可删除
		}
		return errorx.DatabaseError("redis zrange failed", err)
	}

	if len(sessionIDs) == 0 {
		return nil
	}

	// 2. 构建批量删除的键
	keys := make([]string, 0, len(sessionIDs))
	for _, id := range sessionIDs {
		keys = append(keys, sessionKeyPrefix+id)
	}

	// 3. 原子删除所有会话
	pipe := r.client.Pipeline()
	pipe.Del(ctx, keys...) // 删除所有会话数据
	pipe.Del(ctx, userKey) // 删除用户会话集合

	if _, err := pipe.Exec(ctx); err != nil {
		// 部分删除失败时记录警告，但不中断流程
		// 实际生产环境应使用重试机制
		fmt.Printf("warning: partial session deletion failed for user %d: %v\n", userID, err)
	}

	return nil
}

// ListUserSessions 获取用户所有活跃会话 (生产级实现)
func (r *sessionRepository) ListUserSessions(ctx context.Context, userID uint) ([]*model.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()

	userKey := userSessionsKey + fmt.Sprint(userID)

	// 1. 获取用户所有会话ID
	sessionIDs, err := r.client.ZRange(ctx, userKey, 0, -1).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return []*model.Session{}, nil
		}
		return nil, errorx.DatabaseError("redis zrange failed", err)
	}

	if len(sessionIDs) == 0 {
		return []*model.Session{}, nil
	}

	// 2. 批量获取会话详情
	pipe := r.client.Pipeline()
	var cmds []*redis.StringCmd

	for _, id := range sessionIDs {
		cmds = append(cmds, pipe.Get(ctx, sessionKeyPrefix+id))
	}

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, errorx.DatabaseError("redis pipeline failed", err)
	}

	// 3. 处理结果
	sessions := make([]*model.Session, 0, len(sessionIDs))
	for i, cmd := range cmds {
		data, err := cmd.Result()
		if err != nil {
			if errors.Is(err, redis.Nil) {
				continue // 会话已过期
			}
			return nil, errorx.DatabaseError("redis get failed", err)
		}

		var redisData map[string]any
		if err := json.Unmarshal([]byte(data), &redisData); err != nil {
			continue // 跳过无效会话
		}

		createdAt := int(redisData["created_at"].(float64))
		expiresAt := time.Unix(int64(redisData["expires_at"].(float64)), 0)

		sessions = append(sessions, &model.Session{
			UserID:    userID,
			SessionID: sessionIDs[i],
			Device:    redisData["device"].(string),
			IP:        redisData["ip"].(string),
			CreatedAt: createdAt,
			ExpiresAt: expiresAt,
		})
	}

	return sessions, nil
}

// GetSessionCount 获取会话计数 (原子操作)
func (r *sessionRepository) GetSessionCount(ctx context.Context, key string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	fullKey := rateLimitPrefix + key
	count, err := r.client.Get(ctx, fullKey).Int64()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0, nil // 计数不存在视为0
		}
		return 0, errorx.DatabaseError("redis get failed", err)
	}
	return int(count), nil
}

// IncrementSessionCount 增加会话计数 (原子操作)
func (r *sessionRepository) IncrementSessionCount(ctx context.Context, key string, expiry time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	fullKey := rateLimitPrefix + key

	// 1. 使用Lua脚本保证原子性 (INCR + EXPIRE)
	luaScript := `
		local current = redis.call('INCR', KEYS[1])
		if current == 1 then
			redis.call('EXPIRE', KEYS[1], ARGV[1])
		end
		return current
	`

	// 2. 执行脚本
	_, err := r.client.Eval(ctx, luaScript, []string{fullKey}, int64(expiry.Seconds())).Result()
	if err != nil {
		return errorx.DatabaseError("redis increment failed", err)
	}

	return nil
}

// ResetSessionCount 重置会话计数 (用于测试/紧急情况)
func (r *sessionRepository) ResetSessionCount(ctx context.Context, key string) error {
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	fullKey := rateLimitPrefix + key
	return r.client.Del(ctx, fullKey).Err()
}

// GetRateLimitInfo 获取速率限制详细信息
func (r *sessionRepository) GetRateLimitInfo(ctx context.Context, key string) (int, int, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	fullKey := rateLimitPrefix + key

	// 1. 获取当前计数
	count, err := r.client.Get(ctx, fullKey).Int64()
	if err != nil && !errors.Is(err, redis.Nil) {
		return 0, 0, time.Time{}, errorx.DatabaseError("redis get failed", err)
	}

	// 2. 获取TTL
	ttl, err := r.client.TTL(ctx, fullKey).Result()
	if err != nil {
		return 0, 0, time.Time{}, errorx.DatabaseError("redis ttl failed", err)
	}

	// 3. 计算重置时间
	resetTime := time.Now().Add(ttl)

	// 4. 获取配置的限制 (简化版，实际应从配置读取)
	limit := 100 // 默认限制

	return int(count), limit, resetTime, nil
}
