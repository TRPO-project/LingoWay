package topics

import (
	"time"

	"lingoway/internal/models"
)

// UserProgram — программа обучения пользователя: снимок, который живёт до перегенерации.
// Level — уровень пользователя на момент генерации. Строка без модулей означает,
// что подходящих модулей не нашлось. Удаляется каскадом вместе с пользователем.
type UserProgram struct {
	UserID      int64            `gorm:"column:user_id;type:bigint;primaryKey;autoIncrement:false" json:"-"`
	Level       models.CEFRLevel `gorm:"column:level;type:text;not null" json:"level"`
	GeneratedAt time.Time        `gorm:"column:generated_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"generated_at"`
}

func (UserProgram) TableName() string { return "user_programs" }

// UserProgramModule — модуль в программе. Position (с 1) задаёт порядок прохождения.
// Строка удаляется каскадом вместе с модулем или пользователем.
type UserProgramModule struct {
	UserID   int64 `gorm:"column:user_id;type:bigint;primaryKey;autoIncrement:false" json:"-"`
	ModuleID int64 `gorm:"column:module_id;type:bigint;primaryKey;autoIncrement:false" json:"module_id"`
	Position int   `gorm:"column:position;type:integer;not null" json:"position"`
}

func (UserProgramModule) TableName() string { return "user_program_modules" }

// CourseExerciseAttempt — попытка ответить на задание курса в рамках модуля.
// Попыток может быть несколько; модуль пройден, когда на каждое его задание есть хотя бы одна.
type CourseExerciseAttempt struct {
	ID         int64       `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID     int64       `gorm:"column:user_id;type:bigint;not null" json:"-"`
	ModuleID   int64       `gorm:"column:module_id;type:bigint;not null" json:"module_id"`
	ExerciseID int64       `gorm:"column:exercise_id;type:bigint;not null" json:"exercise_id"`
	Response   models.JSON `gorm:"column:response;type:jsonb;not null" json:"response"`
	IsCorrect  bool        `gorm:"column:is_correct;type:boolean;not null" json:"is_correct"`
	CreatedAt  time.Time   `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
}

func (CourseExerciseAttempt) TableName() string { return "course_exercise_attempts" }
