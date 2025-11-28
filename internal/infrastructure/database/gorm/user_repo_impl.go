package gormimpl

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/yuhang1130/gin-server/internal/domain/model"
	"github.com/yuhang1130/gin-server/internal/domain/repository"
	"github.com/yuhang1130/gin-server/pkg/errorx"
	"gorm.io/gorm"
)

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) repository.UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) FindByID(ctx context.Context, id uint) (*model.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var user model.User
	if err := r.db.WithContext(ctx).First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorx.NotFound("user not found")
		}
		return nil, errorx.DatabaseError("query failed", err)
	}
	return &user, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	var user model.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errorx.NotFound("user not found")
		}
		return nil, errorx.DatabaseError("query failed", err)
	}
	return &user, nil
}

func (r *userRepository) Create(ctx context.Context, user *model.User) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 检查用户名唯一性
		var count int64
		if err := tx.Model(&model.User{}).Where("username = ?", user.Username).Count(&count).Error; err != nil {
			return errorx.DatabaseError("unique check failed", err)
		}
		if count > 0 {
			return errorx.Conflict("username already exists")
		}

		// 检查邮箱唯一性
		if err := tx.Model(&model.User{}).Where("email = ?", user.Email).Count(&count).Error; err != nil {
			return errorx.DatabaseError("unique check failed", err)
		}
		if count > 0 {
			return errorx.Conflict("email already exists")
		}

		// 生成Token版本 (UUID)
		user.TokenVersion = uuid.New().String()

		if err := tx.Create(user).Error; err != nil {
			return errorx.DatabaseError("create failed", err)
		}
		return nil
	})
}

func (r *userRepository) UpdateTokenVersion(ctx context.Context, id uint, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	result := r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("token_version", version)

	if result.Error != nil {
		return errorx.DatabaseError("update failed", result.Error)
	}
	if result.RowsAffected == 0 {
		return errorx.NotFound("user not found")
	}
	return nil
}

func (r *userRepository) Update(ctx context.Context, user *model.User) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	// 仅更新允许修改的字段
	return r.db.WithContext(ctx).Model(user).Select(
		"password_hash",
		"token_version",
		"updated_at",
	).Updates(user).Error
}
