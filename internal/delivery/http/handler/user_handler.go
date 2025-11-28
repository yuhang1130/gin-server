package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
	"github.com/yuhang1130/gin-server/pkg/utils"
	"golang.org/x/crypto/bcrypt"
)

type UserHandler struct {
	userRepo repository.UserRepository
}

func NewUserHandler(userRepo repository.UserRepository) *UserHandler {
	return &UserHandler{userRepo: userRepo}
}

func (h *UserHandler) GetProfile(c *gin.Context) {
	currentUser := c.MustGet("currentUser").(*model.ContextUser)

	user, err := h.userRepo.FindByID(c.Request.Context(), currentUser.ID)
	if err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":         user.ID,
		"username":   user.Username,
		"email":      user.Email,
		"role":       user.Role,
		"created_at": user.CreatedAt,
		"updated_at": user.UpdatedAt,
	})
}

func (h *UserHandler) Register(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required,min=3,max=30,alphanum"`
		Email    string `json:"email" binding:"required,email"`
		Password string `json:"password" binding:"required,min=8"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		errorx.AbortWithValidationError(c, err)
		return
	}

	// 1. 密码哈希
	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("password hashing failed"))
		return
	}

	// 2. 创建用户
	user := &model.User{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: hashedPassword,
		Role:         "user",
	}

	if err := h.userRepo.Create(c.Request.Context(), user); err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "user created successfully",
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"email":    user.Email,
		},
	})
}

func (h *UserHandler) ChangePassword(c *gin.Context) {
	currentUser := c.MustGet("currentUser").(*model.ContextUser)

	var req struct {
		OldPassword     string `json:"old_password" binding:"required,min=8"`
		NewPassword     string `json:"new_password" binding:"required,min=12"`
		ConfirmPassword string `json:"confirm_password" binding:"required,eqfield=NewPassword"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		errorx.AbortWithValidationError(c, err)
		return
	}

	ctx := c.Request.Context()

	// 1. 获取完整用户信息
	user, err := h.userRepo.FindByID(ctx, currentUser.ID)
	if err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	// 2. 验证旧密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		// 防暴力破解：固定延迟
		time.Sleep(200 * time.Millisecond)
		errorx.AbortWithAppError(c, errorx.Unauthorized("incorrect old password"))
		return
	}

	// 3. 检查新密码强度
	if valid, issues := utils.CheckPasswordStrength(req.NewPassword); !valid {
		errorx.AbortWithAppError(c,
			errorx.ValidationError("weak password").WithDetails(issues))
		return
	}

	// 4. 检查密码历史 (安全增强：防止重复使用)
	if err := h.checkPasswordHistory(ctx, user, req.NewPassword); err != nil {
		errorx.AbortWithAppError(c, err)
		return
	}

	// 5. 生成新密码哈希
	hashedPassword, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("password hashing failed"))
		return
	}

	// 6. 更新密码
	user.PasswordHash = hashedPassword

	// 7. 更新Token版本 (使所有旧会话失效)
	// pass a reason/actor string as the third parameter and handle the single error return.
	if err := h.userRepo.UpdateTokenVersion(ctx, user.ID, "password_change"); err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("token update failed"))
		return
	}
	// reload user to obtain updated token version from the repository
	updatedUser, err := h.userRepo.FindByID(ctx, user.ID)
	if err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("failed to fetch updated user"))
		return
	}
	user.TokenVersion = updatedUser.TokenVersion

	// 8. 保存用户
	if err := h.userRepo.Update(ctx, user); err != nil {
		errorx.AbortWithAppError(c, errorx.InternalServerError("password update failed"))
		return
	}

	// 9. 记录安全事件 (实际应写入审计日志)
	logSecurityEvent(currentUser.ID, "password_changed", c.ClientIP())

	c.JSON(http.StatusOK, gin.H{
		"message": "password changed successfully",
		"warning": "all other sessions have been logged out",
	})
}

// checkPasswordHistory 检查密码历史 (简化版)
func (h *UserHandler) checkPasswordHistory(ctx context.Context, user *model.User, newPassword string) error {
	// 实际项目应查询密码历史表
	// 这里简化：检查是否与当前密码相同
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(newPassword)) == nil {
		return errorx.Conflict("new password cannot be the same as current password")
	}

	// 企业级实现：检查最近5个密码
	// history, err := h.passwordHistoryRepo.GetLastN(user.ID, 5)
	// for _, oldHash := range history {
	//     if bcrypt.CompareHashAndPassword([]byte(oldHash), []byte(newPassword)) == nil {
	//         return errorx.Conflict("password was used recently")
	//     }
	// }

	return nil
}

// logSecurityEvent 记录安全事件 (简化版)
func logSecurityEvent(userID uint, action, ip string) {
	// 实际项目应写入安全审计系统
	println(
		"[SECURITY] User:", userID,
		"Action:", action,
		"IP:", ip,
		"Time:", time.Now().UTC().Format(time.RFC3339),
	)
}
