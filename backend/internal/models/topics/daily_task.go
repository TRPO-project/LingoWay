package topics

import (
	"time"

	"lingoway/internal/models"
)

// DailyTaskStatus описывает состояние задания дня.
type DailyTaskStatus string

const (
	DailyTaskPending    DailyTaskStatus = "pending"
	DailyTaskInProgress DailyTaskStatus = "in_progress"
	DailyTaskCompleted  DailyTaskStatus = "completed"
)

// DailyTaskItemSource указывает, откуда сформирован пункт задания дня.
type DailyTaskItemSource string

const (
	DailySourceDictionaryReview DailyTaskItemSource = "dictionary_review"
	DailySourceCourseExercise   DailyTaskItemSource = "course_exercise"
	DailySourcePlacementBank    DailyTaskItemSource = "placement_bank"
)

// DailyTask — задание дня пользователя (1 запись на пользователя в календарный UTC-день).
// Генерируется при первом запросе за сегодня и сохраняется в истории.
type DailyTask struct {
	ID             int64           `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID         int64           `gorm:"column:user_id;type:bigint;not null" json:"-"`
	TaskDate       time.Time       `gorm:"column:task_date;type:date;not null" json:"task_date"`
	Status         DailyTaskStatus `gorm:"column:status;type:text;not null;default:pending" json:"status"`
	TotalItems     int             `gorm:"column:total_items;type:integer;not null" json:"total_items"`
	CompletedItems int             `gorm:"column:completed_items;type:integer;not null;default:0" json:"completed_items"`
	CorrectItems   int             `gorm:"column:correct_items;type:integer;not null;default:0" json:"correct_items"`
	CreatedAt      time.Time       `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
	CompletedAt    *time.Time      `gorm:"column:completed_at;type:timestamptz" json:"completed_at"`
}

func (DailyTask) TableName() string { return "daily_tasks" }

// DailyTaskItem — отдельный пункт задания дня (карточка забывающегося слова из словаря
// или упражнение из курса/банка). Content, AnswerKey и Explanation фиксируются снимком
// при создании, чтобы задание дня оставалось стабильным.
type DailyTaskItem struct {
	ID                  int64               `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	DailyTaskID         int64               `gorm:"column:daily_task_id;type:bigint;not null" json:"daily_task_id"`
	Position            int                 `gorm:"column:position;type:integer;not null" json:"position"`
	Source              DailyTaskItemSource `gorm:"column:source;type:text;not null" json:"source"`
	DictionaryWordID    *int64              `gorm:"column:dictionary_word_id;type:bigint" json:"dictionary_word_id"`
	CourseExerciseID    *int64              `gorm:"column:course_exercise_id;type:bigint" json:"course_exercise_id"`
	PlacementQuestionID *int64              `gorm:"column:placement_question_id;type:bigint" json:"placement_question_id"`
	Level               models.CEFRLevel    `gorm:"column:level;type:text;not null" json:"level"`
	Type                string              `gorm:"column:type;type:text;not null" json:"type"`
	Instruction         string              `gorm:"column:instruction;type:text;not null" json:"instruction"`
	QuestionText        string              `gorm:"column:question_text;type:text;not null" json:"question_text"`
	Content             models.JSON         `gorm:"column:content;type:jsonb;not null" json:"content"`
	AnswerKey           models.JSON         `gorm:"column:answer_key;type:jsonb;not null" json:"-"`
	Explanation         string              `gorm:"column:explanation;type:text;not null;default:''" json:"-"`
	Response            models.JSON         `gorm:"column:response;type:jsonb" json:"response"`
	IsCorrect           *bool               `gorm:"column:is_correct;type:boolean" json:"is_correct"`
	AnsweredAt          *time.Time          `gorm:"column:answered_at;type:timestamptz" json:"answered_at"`
}

func (DailyTaskItem) TableName() string { return "daily_task_items" }
