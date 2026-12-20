package users

import (
	"time"

	"lingoway/internal/models"
)

// UserProfile хранит учебные настройки и цели пользователя (связь 1-к-1 с users).
// Если записи ещё нет, сервис возвращает значения по умолчанию; при первом сохранении
// строка создаётся автоматически. Удаляется каскадом вместе с пользователем.
type UserProfile struct {
	UserID            int64              `gorm:"column:user_id;type:bigint;primaryKey;autoIncrement:false" json:"-"`
	DailyGoalMinutes  int                `gorm:"column:daily_goal_minutes;type:integer;not null;default:30" json:"daily_goal_minutes"`
	WeeklyGoalMinutes int                `gorm:"column:weekly_goal_minutes;type:integer;not null;default:30" json:"weekly_goal_minutes"`
	Notifications     bool               `gorm:"column:notifications;type:boolean;not null;default:true" json:"notifications"`
	Difficulty        LearningDifficulty `gorm:"column:difficulty;type:text;not null;default:adaptive" json:"difficulty"`
	LanguageVariant   LanguageVariant    `gorm:"column:language_variant;type:text;not null;default:US" json:"language_variant"`
	Goals             models.JSON        `gorm:"column:goals;type:jsonb;not null" json:"goals"`
	UpdatedAt         time.Time          `gorm:"column:updated_at;type:timestamptz;not null;default:now();autoUpdateTime:false" json:"updated_at"`
}

func (UserProfile) TableName() string { return "user_profiles" }
