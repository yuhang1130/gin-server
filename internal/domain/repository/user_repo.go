package repository

import (
	"context"

	"github.com/yuhang1130/gin-server/internal/domain/model"
)

// UserRepository 定义领域层抽象
type UserRepository interface {
	FindByID(ctx context.Context, id uint) (*model.User, error)
	FindByEmail(ctx context.Context, email string) (*model.User, error)
	Create(ctx context.Context, user *model.User) error
	Update(ctx context.Context, user *model.User) error
	UpdateTokenVersion(ctx context.Context, id uint, newVersion string) error
	// 其他业务方法...
}
