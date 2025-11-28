package model

import (
	"gorm.io/gorm"
)

type User struct {
	ID           uint   `gorm:"primarykey" json:"id" comment:"主键ID"`
	Username     string `gorm:"uniqueIndex;not null" json:"username" comment:"用户名"`
	Email        string `gorm:"uniqueIndex;not null" json:"email" comment:"邮箱"`
	PasswordHash string `json:"-" comment:"密码Hash"`
	Role         string `gorm:"default:'user'" json:"role" comment:"用户角色"`
	TokenVersion string `gorm:"not null;default:(uuid())" json:"-" comment:"Token版本"`
	CreatedAt    int    `json:"created_at" comment:"创建时间"`
	UpdatedAt    int    `json:"updated_at" comment:"更新时间"`
	DeletedAt    gorm.DeletedAt
}

type ContextUser struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}
