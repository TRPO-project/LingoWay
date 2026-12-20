package users

import (
	"time"

	"lingoway/internal/models"
)

// UserDictionaryWord — слово в личном словаре пользователя, сохранённое из задания
// или добавленное вручную. Поля repetitions и stability_days используются для расчёта
// коэффициента забывчивости по кривой Эббингауза R(t) = exp(-t / stability_days)
// и прогресса по уровням CEFR.
type UserDictionaryWord struct {
	ID                     int64            `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	UserID                 int64            `gorm:"column:user_id;type:bigint;not null" json:"-"`
	Word                   string           `gorm:"column:word;type:text;not null" json:"word"`
	NormalizedWord         string           `gorm:"column:normalized_word;type:text;not null" json:"-"`
	Translation            *string          `gorm:"column:translation;type:text" json:"translation"`
	Definition             *string          `gorm:"column:definition;type:text" json:"definition"`
	ExampleSentence        *string          `gorm:"column:example_sentence;type:text" json:"example_sentence"`
	Note                   *string          `gorm:"column:note;type:text" json:"note"`
	Level                  models.CEFRLevel `gorm:"column:level;type:text;not null" json:"level"`
	TopicID                *int64           `gorm:"column:topic_id;type:bigint" json:"topic_id"`
	SourceExerciseID       *int64           `gorm:"column:source_exercise_id;type:bigint" json:"source_exercise_id"`
	SourceCourseExerciseID *int64           `gorm:"column:source_course_exercise_id;type:bigint" json:"source_course_exercise_id"`
	Repetitions            int              `gorm:"column:repetitions;type:integer;not null;default:0" json:"repetitions"`
	CorrectCount           int              `gorm:"column:correct_count;type:integer;not null;default:0" json:"correct_count"`
	WrongCount             int              `gorm:"column:wrong_count;type:integer;not null;default:0" json:"wrong_count"`
	StabilityDays          float64          `gorm:"column:stability_days;type:double precision;not null;default:3" json:"stability_days"`
	LastReviewedAt         time.Time        `gorm:"column:last_reviewed_at;type:timestamptz;not null;default:now()" json:"last_reviewed_at"`
	CreatedAt              time.Time        `gorm:"column:created_at;type:timestamptz;not null;default:now();autoCreateTime:false" json:"created_at"`
	UpdatedAt              time.Time        `gorm:"column:updated_at;type:timestamptz;not null;default:now();autoUpdateTime:false" json:"updated_at"`
}

func (UserDictionaryWord) TableName() string { return "user_dictionary_words" }
