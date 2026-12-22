package topics

import (
	"time"

	"lingoway/internal/models"
)

// PlacementSessionStatus описывает состояние прохождения Placement Test.
type PlacementSessionStatus string

const (
	PlacementInProgress PlacementSessionStatus = "in_progress"
	PlacementCompleted  PlacementSessionStatus = "completed"
)

// PlacementQuestion — вопрос из встроенного банка Placement Test (уровни A1–C2).
// Content содержит публичные варианты ответа, AnswerKey и Explanation приватны.
type PlacementQuestion struct {
	ID           int64               `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Level        models.CEFRLevel    `gorm:"column:level;type:text;not null" json:"level"`
	Type         models.ExerciseType `gorm:"column:type;type:text;not null" json:"type"`
	Instruction  string              `gorm:"column:instruction;type:text;not null" json:"instruction"`
	QuestionText string              `gorm:"column:question_text;type:text;not null" json:"question_text"`
	Content      models.JSON         `gorm:"column:content;type:jsonb;not null" json:"content"`
	AnswerKey    models.JSON         `gorm:"column:answer_key;type:jsonb;not null" json:"-"`
	Explanation  string              `gorm:"column:explanation;type:text;not null;default:''" json:"-"`
	IsActive     bool                `gorm:"column:is_active;type:boolean;not null;default:true" json:"is_active"`
	CreatedAt    time.Time           `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
}

func (PlacementQuestion) TableName() string { return "placement_questions" }

// PlacementSession — единственная попытка Placement Test для пользователя.
// Уникальность user_id гарантирует однократное прохождение на уровне БД.
type PlacementSession struct {
	ID                      int64                  `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID                  int64                  `gorm:"column:user_id;type:bigint;not null;unique" json:"-"`
	Status                  PlacementSessionStatus `gorm:"column:status;type:text;not null;default:in_progress" json:"status"`
	CurrentLevel            models.CEFRLevel       `gorm:"column:current_level;type:text;not null;default:B1" json:"current_level"`
	AbilityScore            float64                `gorm:"column:ability_score;type:double precision;not null;default:2" json:"-"`
	CurrentQuestionID       *int64                 `gorm:"column:current_question_id;type:bigint" json:"-"`
	CurrentCourseExerciseID *int64                 `gorm:"column:current_course_exercise_id;type:bigint" json:"-"`
	TotalQuestions          int                    `gorm:"column:total_questions;type:integer;not null;default:10" json:"total_questions"`
	AnsweredCount           int                    `gorm:"column:answered_count;type:integer;not null;default:0" json:"answered_count"`
	CorrectCount            int                    `gorm:"column:correct_count;type:integer;not null;default:0" json:"correct_count"`
	FinalLevel              *models.CEFRLevel      `gorm:"column:final_level;type:text" json:"final_level"`
	StartedAt               time.Time              `gorm:"column:started_at;type:timestamptz;not null;default:now()" json:"started_at"`
	CompletedAt             *time.Time             `gorm:"column:completed_at;type:timestamptz" json:"completed_at"`
}

func (PlacementSession) TableName() string { return "placement_sessions" }

// PlacementSessionAnswer фиксирует каждый ответ внутри адаптивной сессии Placement Test.
type PlacementSessionAnswer struct {
	ID                  int64            `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	SessionID           int64            `gorm:"column:session_id;type:bigint;not null" json:"session_id"`
	Step                int              `gorm:"column:step;type:integer;not null" json:"step"`
	PlacementQuestionID *int64           `gorm:"column:placement_question_id;type:bigint" json:"placement_question_id"`
	CourseExerciseID    *int64           `gorm:"column:course_exercise_id;type:bigint" json:"course_exercise_id"`
	Level               models.CEFRLevel `gorm:"column:level;type:text;not null" json:"level"`
	Response            models.JSON      `gorm:"column:response;type:jsonb;not null" json:"response"`
	IsCorrect           bool             `gorm:"column:is_correct;type:boolean;not null" json:"is_correct"`
	AbilityAfter        float64          `gorm:"column:ability_after;type:double precision;not null" json:"-"`
	CreatedAt           time.Time        `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
}

func (PlacementSessionAnswer) TableName() string { return "placement_session_answers" }
