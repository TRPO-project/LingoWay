package topics

import (
	"time"

	"lingoway/internal/models"
)

// CourseExercise — самостоятельное задание курса со своими темой и уровнем.
// Content и AnswerKey в том же формате, что у Exercise (exercise-templates.json).
// Ограничения и внешние ключи заданы в database/invariants.sql.
type CourseExercise struct {
	ID           int64               `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	TopicID      int64               `gorm:"column:topic_id;type:bigint;not null" json:"topic_id"`
	Level        models.CEFRLevel    `gorm:"column:level;type:text;not null" json:"level"`
	Type         models.ExerciseType `gorm:"column:type;type:text;not null" json:"type"`
	Instruction  string              `gorm:"column:instruction;type:text;not null" json:"instruction"`
	QuestionText string              `gorm:"column:question_text;type:text;not null" json:"question_text"`
	Content      models.JSON         `gorm:"column:content;type:jsonb;not null" json:"content"`
	AnswerKey    models.JSON         `gorm:"column:answer_key;type:jsonb;not null" json:"-"`
	Explanation  string              `gorm:"column:explanation;type:text;not null" json:"-"`
	CreatedAt    time.Time           `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
	UpdatedAt    time.Time           `gorm:"column:updated_at;type:timestamptz;not null;default:now();autoUpdateTime" json:"updated_at"`
}

func (CourseExercise) TableName() string { return "course_exercises" }

// CourseModule — модуль курса: название и диапазон уровней (один уровень или два соседних).
type CourseModule struct {
	ID        int64            `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Title     string           `gorm:"column:title;type:text;not null" json:"title"`
	LevelFrom models.CEFRLevel `gorm:"column:level_from;type:text;not null" json:"level_from"`
	LevelTo   models.CEFRLevel `gorm:"column:level_to;type:text;not null" json:"level_to"`
	CreatedAt time.Time        `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
	UpdatedAt time.Time        `gorm:"column:updated_at;type:timestamptz;not null;default:now();autoUpdateTime" json:"updated_at"`
}

func (CourseModule) TableName() string { return "course_modules" }

// CourseModuleTopic — тема модуля. Тему с такими связями удалить нельзя (TOPIC_IN_USE).
type CourseModuleTopic struct {
	ModuleID int64 `gorm:"column:module_id;type:bigint;primaryKey;autoIncrement:false" json:"module_id"`
	TopicID  int64 `gorm:"column:topic_id;type:bigint;primaryKey;autoIncrement:false" json:"topic_id"`
}

func (CourseModuleTopic) TableName() string { return "course_module_topics" }

// CourseModuleExercise — задание в модуле. Position (с 1) задаёт порядок и уникален внутри
// модуля. Задание, которое входит в модуль, удалить нельзя (EXERCISE_IN_USE).
type CourseModuleExercise struct {
	ModuleID   int64 `gorm:"column:module_id;type:bigint;primaryKey;autoIncrement:false" json:"module_id"`
	ExerciseID int64 `gorm:"column:exercise_id;type:bigint;primaryKey;autoIncrement:false" json:"exercise_id"`
	Position   int   `gorm:"column:position;type:integer;not null" json:"position"`
}

func (CourseModuleExercise) TableName() string { return "course_module_exercises" }
