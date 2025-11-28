package model

import "time"

type Session struct {
	UserID    uint      `json:"user_id"`
	SessionID string    `json:"session_id"`
	Device    string    `json:"device"`
	IP        string    `json:"ip"`
	CreatedAt int       `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RedisSession 存储在Redis中的会话数据
type RedisSession struct {
	UserID    uint   `json:"user_id"`
	Device    string `json:"device"`
	IP        string `json:"ip"`
	TokenHash string `json:"token_hash"`
}
