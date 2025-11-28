package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
)

type JWTClaims struct {
	UserID uint   `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

func JWTAuth(cfg *config.JWTConfig, userRepo repository.UserRepository, sessionRepo repository.SessionRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			errorx.AbortWithAppError(c, errorx.Unauthorized("missing authorization header"))
			return
		}

		tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
		if len(tokenStr) == len(authHeader) {
			errorx.AbortWithAppError(c, errorx.Unauthorized("invalid token format"))
			return
		}

		// 1. 检查Redis会话是否存在
		tokenHash := HashToken(tokenStr)
		_, err := sessionRepo.GetByToken(c.Request.Context(), tokenHash)
		if err != nil {
			errorx.AbortWithAppError(c, err)
			return
		}

		// 2. 验证JWT
		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errorx.Unauthorized("invalid signing method")
			}
			return []byte(cfg.SecretKey), nil
		})

		if err != nil || !token.Valid {
			if errors.Is(err, jwt.ErrTokenExpired) {
				errorx.AbortWithAppError(c, errorx.Unauthorized("token expired").WithCode(40101))
			} else {
				errorx.AbortWithAppError(c, errorx.Unauthorized("invalid token").WithCode(40102))
			}
			return
		}

		// 3. 验证用户状态
		user, err := userRepo.FindByID(c.Request.Context(), claims.UserID)
		if err != nil {
			errorx.AbortWithAppError(c, err)
			return
		}

		// 4. 验证Token版本
		if user.TokenVersion != claims.RegisteredClaims.ID {
			errorx.AbortWithAppError(c, errorx.Unauthorized("token revoked").WithCode(40104))
			return
		}

		// 5. 设置上下文
		c.Set("currentUser", &model.ContextUser{
			ID:       claims.UserID,
			Username: user.Username,
			Role:     claims.Role,
		})
		c.Set("sessionID", tokenHash)

		c.Next()
	}
}
func GenerateTokens(cfg *config.JWTConfig, user *model.User, device, ip string, ctx context.Context, sessionRepo repository.SessionRepository) (string, string, error) {
	now := time.Now().Unix()

	// 生成Access Token
	accessTokenExpire := now + int64(cfg.AccessTokenExpire.Seconds())
	accessTokenClaims := JWTClaims{
		UserID: user.ID,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        user.TokenVersion,
			ExpiresAt: jwt.NewNumericDate(time.Unix(accessTokenExpire, 0)),
			IssuedAt:  jwt.NewNumericDate(time.Unix(now, 0)),
			NotBefore: jwt.NewNumericDate(time.Unix(now, 0)),
			Issuer:    "auth-system",
		},
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessTokenClaims)
	accessTokenStr, err := accessToken.SignedString([]byte(cfg.SecretKey))
	if err != nil {
		return "", "", errorx.InternalServerError("failed to generate access token")
	}

	// 生成Refresh Token (存储在Redis)
	refreshTokenExpire := now + int64(cfg.RefreshTokenExpire.Seconds())
	refreshTokenClaims := JWTClaims{
		UserID: user.ID,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(), // 独立刷新令牌ID
			ExpiresAt: jwt.NewNumericDate(time.Unix(refreshTokenExpire, 0)),
			IssuedAt:  jwt.NewNumericDate(time.Unix(now, 0)),
			NotBefore: jwt.NewNumericDate(time.Unix(now, 0)),
			Issuer:    "auth-system",
		},
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshTokenClaims)
	refreshTokenStr, err := refreshToken.SignedString([]byte(cfg.SecretKey))
	if err != nil {
		return "", "", errorx.InternalServerError("failed to generate refresh token")
	}

	// 6. 存储会话到Redis
	session := &model.Session{
		UserID:    user.ID,
		SessionID: HashToken(refreshTokenStr), // 使用刷新令牌哈希作为会话ID
		Device:    device,
		IP:        ip,
		CreatedAt: int(now),
		ExpiresAt: time.Unix(refreshTokenExpire, 0),
	}

	if err := sessionRepo.Create(ctx, session); err != nil {
		return "", "", err
	}

	return accessTokenStr, refreshTokenStr, nil
}

// HashToken 生成令牌的SHA-256哈希 (导出为公有函数)
func HashToken(token string) string {
	hasher := sha256.New()
	hasher.Write([]byte(token))
	return hex.EncodeToString(hasher.Sum(nil))
}
