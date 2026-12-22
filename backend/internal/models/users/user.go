package users

import (
	"time"

	"lingoway/internal/models"
)

// User — базовая учётная запись без прогресса и личного словаря.
// Уникальность email без учёта регистра и краевых пробелов обеспечивается SQL-индексом.
// Level остаётся nil, пока пользователь не пройдёт Placement Test.
type User struct {
	ID           int64             `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Email        string            `gorm:"column:email;type:text;not null" json:"email"`
	PasswordHash string            `gorm:"column:password_hash;type:text;not null" json:"-"`
	Name         string            `gorm:"column:name;type:text;not null" json:"name"`
	Role         UserRole          `gorm:"column:role;type:text;not null;default:student" json:"role"`
	IsBlocked    bool              `gorm:"column:is_blocked;type:boolean;not null;default:false" json:"is_blocked"`
	Level        *models.CEFRLevel `gorm:"column:level;type:text" json:"level"`
	CreatedAt    time.Time         `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
}

func (User) TableName() string { return "users" }
