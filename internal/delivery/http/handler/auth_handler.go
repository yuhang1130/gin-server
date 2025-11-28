package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/yuhang1130/gin-server/config"
	"github.com/yuhang1130/gin-server/internal/delivery/http/middleware"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	userRepo    repository.UserRepository
	sessionRepo repository.SessionRepository
	cfg         *config.Config
}

func NewAuthHandler(
	userRepo repository.UserRepository,
	sessionRepo repository.SessionRepository,
	cfg *config.Config,
) *AuthHandler {
	return &AuthHandler{
		userRepo:    userRepo,
		sessionRepo: sessionRepo,
		cfg:         cfg,
	}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=8"`
		Device   string `json:"device"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		errorx.AbortWithValidationError(c, err)
		return
	}

	// 1. 查找用户
	user, err := h.userRepo.FindByEmail(c.Request.Context(), req.Email)
	if err != nil {
		// 防止通过错误信息探测用户是否存在
		if errors.Is(err, errorx.ErrNotFound) {
			time.Sleep(200 * time.Millisecond) // 增加延迟防止暴力破解
		}
		errorx.AbortWithAppError(c, errorx.Unauthorized("invalid credentials"))
		return
	}

	// 2. 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		time.Sleep(200 * time.Millisecond)
		errorx.AbortWithAppError(c, errorx.Unauthorized("invalid credentials"))
		return
	}

	// 3. 生成令牌
	accessToken, refreshToken, err := middleware.GenerateTokens(
		&h.cfg.JWT,
		user,
		req.Device,
		c.ClientIP(),
		c.Request.Context(),
		h.sessionRepo,
	)
	if err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"email":    user.Email,
			"role":     user.Role,
		},
	})
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		errorx.AbortWithValidationError(c, err)
		return
	}

	// 1. 验证刷新令牌
	claims := &middleware.JWTClaims{}
	token, err := jwt.ParseWithClaims(req.RefreshToken, claims, func(t *jwt.Token) (interface{}, error) {
		return []byte(h.cfg.JWT.SecretKey), nil
	})

	if err != nil || !token.Valid {
		errorx.AbortWithAppError(c, errorx.Unauthorized("invalid refresh token"))
		return
	}

	// 2. 检查Redis会话
	tokenHash := middleware.HashToken(req.RefreshToken)
	session, err := h.sessionRepo.GetByToken(c.Request.Context(), tokenHash)
	if err != nil {
		errorx.AbortWithAppError(c, errorx.Unauthorized("session not found"))
		return
	}

	// 3. 获取用户
	user, err := h.userRepo.FindByID(c.Request.Context(), claims.UserID)
	if err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	// 4. 使旧会话失效
	if err := h.sessionRepo.Delete(c.Request.Context(), tokenHash); err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("session revocation failed"))
		return
	}

	// 5. 生成新令牌
	accessToken, refreshToken, err := middleware.GenerateTokens(
		&h.cfg.JWT,
		user,
		session.Device,
		session.IP,
		c.Request.Context(),
		h.sessionRepo,
	)
	if err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	sessionID := c.GetString("sessionID")

	// 1. 删除Redis会话
	if err := h.sessionRepo.Delete(c.Request.Context(), sessionID); err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("logout failed"))
		return
	}

	// 2. 更新Token版本使所有令牌失效
	if err := h.userRepo.UpdateTokenVersion(c.Request.Context(), c.MustGet("currentUser").(*model.ContextUser).ID, "logout"); err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("token revocation failed"))
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "logged out successfully"})
}
