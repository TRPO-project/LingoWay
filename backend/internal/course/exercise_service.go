package course

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrExerciseNotFound = errors.New("course exercise not found")
	ErrTopicNotFound    = errors.New("topic not found")
)

// ModuleRef — краткая ссылка на модуль для сообщений о конфликтах.
type ModuleRef struct {
	ID    int64  `gorm:"column:id"`
	Title string `gorm:"column:title"`
}

// ExerciseInUseError: задание входит в модули, удалить его нельзя.
type ExerciseInUseError struct{ Modules []ModuleRef }

func (e *ExerciseInUseError) Error() string { return "course exercise is used in modules" }

// ExerciseConflictError: новые тема или уровень не подходят модулям задания.
type ExerciseConflictError struct{ Modules []ModuleRef }

func (e *ExerciseConflictError) Error() string { return "exercise does not fit its modules" }

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// escapeLike экранирует символы LIKE, чтобы поиск по «50%» не стал маской.
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

const levelsSQL = "ARRAY['A1','A2','B1','B2','C1','C2']::text[]"

const usedSQL = "EXISTS (SELECT 1 FROM course_module_exercises me WHERE me.exercise_id = course_exercises.id)"

// ExerciseService выполняет запросы к заданиям курса. HTTP и авторизации не знает.
type ExerciseService struct{ db *gorm.DB }

func NewExerciseService(db *gorm.DB) *ExerciseService { return &ExerciseService{db: db} }

// ExerciseFilter: пустой список и nil означают «не фильтровать». Значения внутри
// одного условия объединяются через «или», разные условия через «и».
type ExerciseFilter struct {
	TopicIDs []int64
	Levels   []string
	Types    []string
	Search   string
	Unused   *bool // true: только задания вне модулей; false: только входящие в модули
	Limit    int
	Offset   int
}

// ExerciseItem — строка списка (без содержимого, ключа и объяснения).
type ExerciseItem struct {
	ID           int64               `gorm:"column:id"`
	TopicID      int64               `gorm:"column:topic_id"`
	Level        models.CEFRLevel    `gorm:"column:level"`
	Type         models.ExerciseType `gorm:"column:type"`
	QuestionText string              `gorm:"column:question_text"`
	ModulesCount int                 `gorm:"column:modules_count"`
	CreatedAt    time.Time           `gorm:"column:created_at"`
	UpdatedAt    time.Time           `gorm:"column:updated_at"`
}

// ExerciseDetail — полное задание и модули, в которые оно входит.
type ExerciseDetail struct {
	Exercise topics.CourseExercise
	Modules  []ModuleRef
}

// List возвращает задания, сначала новые, и признак «есть ещё».
func (s *ExerciseService) List(ctx context.Context, filter ExerciseFilter) ([]ExerciseItem, bool, error) {
	query := s.db.WithContext(ctx).Model(&topics.CourseExercise{})
	if len(filter.TopicIDs) > 0 {
		query = query.Where("course_exercises.topic_id IN ?", filter.TopicIDs)
	}
	if len(filter.Levels) > 0 {
		query = query.Where("course_exercises.level IN ?", filter.Levels)
	}
	if len(filter.Types) > 0 {
		query = query.Where("course_exercises.type IN ?", filter.Types)
	}
	if filter.Search != "" {
		query = query.Where(`course_exercises.question_text ILIKE ? ESCAPE '\'`, "%"+escapeLike(filter.Search)+"%")
	}
	if filter.Unused != nil {
		if *filter.Unused {
			query = query.Where("NOT " + usedSQL)
		} else {
			query = query.Where(usedSQL)
		}
	}
	var items []ExerciseItem
	err := query.
		Select("course_exercises.id, course_exercises.topic_id, course_exercises.level, course_exercises.type, " +
			"course_exercises.question_text, course_exercises.created_at, course_exercises.updated_at, " +
			"(SELECT count(*) FROM course_module_exercises me WHERE me.exercise_id = course_exercises.id) AS modules_count").
		Order("course_exercises.id DESC").
		Limit(filter.Limit + 1).Offset(filter.Offset).
		Scan(&items).Error
	if err != nil {
		return nil, false, fmt.Errorf("list course exercises: %w", err)
	}
	hasMore := len(items) > filter.Limit
	if hasMore {
		items = items[:filter.Limit]
	}
	return items, hasMore, nil
}

// Get возвращает задание или ErrExerciseNotFound.
func (s *ExerciseService) Get(ctx context.Context, id int64) (*ExerciseDetail, error) {
	return getExercise(s.db.WithContext(ctx), id)
}

func getExercise(db *gorm.DB, id int64) (*ExerciseDetail, error) {
	var exercise topics.CourseExercise
	err := db.Where("id = ?", id).Take(&exercise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get course exercise: %w", err)
	}
	modules, err := modulesOfExercise(db, id)
	if err != nil {
		return nil, err
	}
	return &ExerciseDetail{Exercise: exercise, Modules: modules}, nil
}

func modulesOfExercise(db *gorm.DB, exerciseID int64) ([]ModuleRef, error) {
	modules := []ModuleRef{}
	err := db.Table("course_module_exercises AS me").
		Select("m.id AS id, m.title AS title").
		Joins("JOIN course_modules AS m ON m.id = me.module_id").
		Where("me.exercise_id = ?", exerciseID).
		Order("m.id").
		Scan(&modules).Error
	if err != nil {
		return nil, fmt.Errorf("list modules of exercise: %w", err)
	}
	return modules, nil
}

func ensureTopic(db *gorm.DB, topicID int64) error {
	var count int64
	if err := db.Model(&topics.Topic{}).Where("id = ?", topicID).Count(&count).Error; err != nil {
		return fmt.Errorf("check topic: %w", err)
	}
	if count == 0 {
		return ErrTopicNotFound
	}
	return nil
}

// Create создаёт задание. Данные проходят Normalize внутри метода.
func (s *ExerciseService) Create(ctx context.Context, input ExerciseInput) (*ExerciseDetail, error) {
	if err := input.Normalize(); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	if err := ensureTopic(db, input.TopicID); err != nil {
		return nil, err
	}
	exercise := topics.CourseExercise{
		TopicID: input.TopicID, Level: input.Level, Type: input.Type,
		Instruction: input.Instruction, QuestionText: input.QuestionText,
		Content: input.Content, AnswerKey: input.AnswerKey, Explanation: input.Explanation,
	}
	if err := db.Create(&exercise).Error; err != nil {
		if isForeignKeyViolation(err) {
			return nil, ErrTopicNotFound // тему удалили между проверкой и записью
		}
		return nil, fmt.Errorf("create course exercise: %w", err)
	}
	return getExercise(db, exercise.ID)
}

// Replace полностью заменяет задание. Если меняются тема или уровень, они должны подходить
// всем модулям задания, иначе *ExerciseConflictError и ничего не меняется. Строка задания
// блокируется на время проверки: добавление задания в модуль (PR с модулями) берёт
// ту же блокировку.
func (s *ExerciseService) Replace(ctx context.Context, id int64, input ExerciseInput) (*ExerciseDetail, error) {
	if err := input.Normalize(); err != nil {
		return nil, err
	}
	var result *ExerciseDetail
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current topics.CourseExercise
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrExerciseNotFound
		}
		if err != nil {
			return fmt.Errorf("lock course exercise: %w", err)
		}
		if err := ensureTopic(tx, input.TopicID); err != nil {
			return err
		}
		if current.TopicID != input.TopicID || current.Level != input.Level {
			conflicts, err := incompatibleModules(tx, id, input.TopicID, input.Level)
			if err != nil {
				return err
			}
			if len(conflicts) > 0 {
				return &ExerciseConflictError{Modules: conflicts}
			}
		}
		err = tx.Model(&topics.CourseExercise{}).Where("id = ?", id).Updates(map[string]any{
			"topic_id": input.TopicID, "level": string(input.Level), "type": string(input.Type),
			"instruction": input.Instruction, "question_text": input.QuestionText,
			"content": input.Content, "answer_key": input.AnswerKey,
			"explanation": input.Explanation, "updated_at": time.Now(),
		}).Error
		if err != nil {
			if isForeignKeyViolation(err) {
				return ErrTopicNotFound
			}
			return fmt.Errorf("update course exercise: %w", err)
		}
		result, err = getExercise(tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// incompatibleModules возвращает модули с этим заданием, которым новые тема и уровень
// не подходят: темы модуля не содержат новую тему или уровень вне диапазона модуля.
func incompatibleModules(db *gorm.DB, exerciseID, topicID int64, level models.CEFRLevel) ([]ModuleRef, error) {
	modules := []ModuleRef{}
	err := db.Table("course_module_exercises AS me").
		Select("m.id AS id, m.title AS title").
		Joins("JOIN course_modules AS m ON m.id = me.module_id").
		Where("me.exercise_id = ?", exerciseID).
		Where(`NOT (
			EXISTS (SELECT 1 FROM course_module_topics t WHERE t.module_id = m.id AND t.topic_id = ?)
			AND array_position(`+levelsSQL+`, ?::text) BETWEEN array_position(`+levelsSQL+`, m.level_from)
				AND array_position(`+levelsSQL+`, m.level_to))`, topicID, string(level)).
		Order("m.id").
		Scan(&modules).Error
	if err != nil {
		return nil, fmt.Errorf("check exercise modules: %w", err)
	}
	return modules, nil
}

// Delete удаляет задание. Если оно входит в модули, внешний ключ БД запрещает удаление
// (без предварительной проверки, поэтому гонки нет) и возвращается *ExerciseInUseError.
func (s *ExerciseService) Delete(ctx context.Context, id int64) error {
	db := s.db.WithContext(ctx)
	result := db.Delete(&topics.CourseExercise{}, id)
	if result.Error != nil {
		if isForeignKeyViolation(result.Error) {
			modules, err := modulesOfExercise(db, id)
			if err != nil {
				return err
			}
			return &ExerciseInUseError{Modules: modules}
		}
		return fmt.Errorf("delete course exercise: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrExerciseNotFound
	}
	return nil
}
