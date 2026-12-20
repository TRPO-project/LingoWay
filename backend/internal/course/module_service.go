package course

import (
	"context"
	"errors"
	"fmt"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrModuleNotFound = errors.New("course module not found")

// ExercisesNotFoundError: часть заданий из запроса не существует.
type ExercisesNotFoundError struct{ IDs []int64 }

func (e *ExercisesNotFoundError) Error() string { return "course exercises not found" }

// IncompatibleExercise — задание, не подходящее модулю. Reason: topic, level или topic_and_level.
type IncompatibleExercise struct {
	ID     int64
	Reason string
}

// IncompatibleExercisesError: тема или уровень заданий не подходят модулю.
type IncompatibleExercisesError struct{ Items []IncompatibleExercise }

func (e *IncompatibleExercisesError) Error() string { return "exercises do not fit the module" }

// ModuleService выполняет запросы к модулям курса. HTTP и авторизации не знает.
type ModuleService struct{ db *gorm.DB }

func NewModuleService(db *gorm.DB) *ModuleService { return &ModuleService{db: db} }

// ModuleFilter: пустой список и "" означают «не фильтровать». Level оставляет модули,
// в диапазон которых входит хотя бы один из уровней.
type ModuleFilter struct {
	TopicIDs []int64
	Levels   []string
	Search   string
	Limit    int
	Offset   int
}

// ModuleItem — строка списка.
type ModuleItem struct {
	ID             int64            `gorm:"column:id"`
	Title          string           `gorm:"column:title"`
	LevelFrom      models.CEFRLevel `gorm:"column:level_from"`
	LevelTo        models.CEFRLevel `gorm:"column:level_to"`
	ExercisesCount int              `gorm:"column:exercises_count"`
	CreatedAt      time.Time        `gorm:"column:created_at"`
	UpdatedAt      time.Time        `gorm:"column:updated_at"`
	TopicIDs       []int64          `gorm:"-"`
}

// ModuleExercise — краткие данные задания в составе модуля (без ключа и объяснения).
type ModuleExercise struct {
	ID           int64               `gorm:"column:id"`
	TopicID      int64               `gorm:"column:topic_id"`
	Level        models.CEFRLevel    `gorm:"column:level"`
	Type         models.ExerciseType `gorm:"column:type"`
	QuestionText string              `gorm:"column:question_text"`
}

// ModuleDetail — модуль с темами и заданиями в порядке прохождения.
type ModuleDetail struct {
	Module    topics.CourseModule
	TopicIDs  []int64
	Exercises []ModuleExercise
}

// List возвращает модули, сначала новые, и признак «есть ещё».
func (s *ModuleService) List(ctx context.Context, filter ModuleFilter) ([]ModuleItem, bool, error) {
	db := s.db.WithContext(ctx)
	query := db.Model(&topics.CourseModule{})
	if len(filter.TopicIDs) > 0 {
		query = query.Where("EXISTS (SELECT 1 FROM course_module_topics t "+
			"WHERE t.module_id = course_modules.id AND t.topic_id IN ?)", filter.TopicIDs)
	}
	if len(filter.Levels) > 0 {
		query = query.Where("EXISTS (SELECT 1 FROM unnest("+levelsSQL+") WITH ORDINALITY AS l(name, idx) "+
			"WHERE l.name IN ? AND l.idx BETWEEN array_position("+levelsSQL+", course_modules.level_from) "+
			"AND array_position("+levelsSQL+", course_modules.level_to))", filter.Levels)
	}
	if filter.Search != "" {
		query = query.Where(`course_modules.title ILIKE ? ESCAPE '\'`, "%"+escapeLike(filter.Search)+"%")
	}
	var items []ModuleItem
	err := query.
		Select("course_modules.id, course_modules.title, course_modules.level_from, course_modules.level_to, " +
			"course_modules.created_at, course_modules.updated_at, " +
			"(SELECT count(*) FROM course_module_exercises me WHERE me.module_id = course_modules.id) AS exercises_count").
		Order("course_modules.id DESC").
		Limit(filter.Limit + 1).Offset(filter.Offset).
		Scan(&items).Error
	if err != nil {
		return nil, false, fmt.Errorf("list course modules: %w", err)
	}
	hasMore := len(items) > filter.Limit
	if hasMore {
		items = items[:filter.Limit]
	}
	if len(items) == 0 {
		return items, false, nil
	}

	ids := make([]int64, len(items))
	position := make(map[int64]int, len(items))
	for index := range items {
		ids[index] = items[index].ID
		position[items[index].ID] = index
		items[index].TopicIDs = []int64{}
	}
	var links []topics.CourseModuleTopic
	if err := db.Where("module_id IN ?", ids).Order("module_id, topic_id").Find(&links).Error; err != nil {
		return nil, false, fmt.Errorf("list course module topics: %w", err)
	}
	for _, link := range links {
		index := position[link.ModuleID]
		items[index].TopicIDs = append(items[index].TopicIDs, link.TopicID)
	}
	return items, hasMore, nil
}

// Get возвращает модуль или ErrModuleNotFound.
func (s *ModuleService) Get(ctx context.Context, id int64) (*ModuleDetail, error) {
	return getModule(s.db.WithContext(ctx), id)
}

func getModule(db *gorm.DB, id int64) (*ModuleDetail, error) {
	var module topics.CourseModule
	err := db.Where("id = ?", id).Take(&module).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrModuleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get course module: %w", err)
	}
	topicIDs := []int64{}
	err = db.Model(&topics.CourseModuleTopic{}).Where("module_id = ?", id).Order("topic_id").
		Pluck("topic_id", &topicIDs).Error
	if err != nil {
		return nil, fmt.Errorf("get course module topics: %w", err)
	}
	exercises := []ModuleExercise{}
	err = db.Table("course_module_exercises AS me").
		Select("e.id, e.topic_id, e.level, e.type, e.question_text").
		Joins("JOIN course_exercises AS e ON e.id = me.exercise_id").
		Where("me.module_id = ?", id).
		Order("me.position").
		Scan(&exercises).Error
	if err != nil {
		return nil, fmt.Errorf("get course module exercises: %w", err)
	}
	return &ModuleDetail{Module: module, TopicIDs: topicIDs, Exercises: exercises}, nil
}

// Create создаёт модуль вместе с темами и заданиями в одной транзакции.
func (s *ModuleService) Create(ctx context.Context, input ModuleInput) (*ModuleDetail, error) {
	if err := input.Normalize(); err != nil {
		return nil, err
	}
	var result *ModuleDetail
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		module := topics.CourseModule{Title: input.Title, LevelFrom: input.LevelFrom, LevelTo: input.LevelTo}
		if err := tx.Create(&module).Error; err != nil {
			return fmt.Errorf("create course module: %w", err)
		}
		if err := saveModuleLinks(tx, module.ID, input); err != nil {
			return err
		}
		var err error
		result, err = getModule(tx, module.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Replace полностью заменяет модуль: поля, темы и состав. При любой ошибке ничего не меняется.
// Строка модуля блокируется, чтобы два одновременных сохранения не перемешали связи.
func (s *ModuleService) Replace(ctx context.Context, id int64, input ModuleInput) (*ModuleDetail, error) {
	if err := input.Normalize(); err != nil {
		return nil, err
	}
	var result *ModuleDetail
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current topics.CourseModule
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Take(&current).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrModuleNotFound
		}
		if err != nil {
			return fmt.Errorf("lock course module: %w", err)
		}
		err = tx.Model(&topics.CourseModule{}).Where("id = ?", id).Updates(map[string]any{
			"title": input.Title, "level_from": string(input.LevelFrom), "level_to": string(input.LevelTo),
			"updated_at": time.Now(),
		}).Error
		if err != nil {
			return fmt.Errorf("update course module: %w", err)
		}
		if err := saveModuleLinks(tx, id, input); err != nil {
			return err
		}
		result, err = getModule(tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// saveModuleLinks проверяет темы и задания и заменяет связи модуля. Вызывается внутри
// транзакции. Задания блокируются FOR SHARE (по возрастанию ID, чтобы не было взаимных
// блокировок): пока модуль сохраняется, их тему и уровень нельзя изменить
// (ExerciseService.Replace берёт FOR UPDATE), а удалить задание нельзя совсем.
func saveModuleLinks(tx *gorm.DB, moduleID int64, input ModuleInput) error {
	var topicCount int64
	if err := tx.Model(&topics.Topic{}).Where("id IN ?", input.TopicIDs).Count(&topicCount).Error; err != nil {
		return fmt.Errorf("check module topics: %w", err)
	}
	if int(topicCount) != len(input.TopicIDs) {
		return ErrTopicNotFound
	}

	var found []topics.CourseExercise
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
		Select("id", "topic_id", "level").
		Where("id IN ?", input.ExerciseIDs).Order("id").
		Find(&found).Error
	if err != nil {
		return fmt.Errorf("lock module exercises: %w", err)
	}
	byID := make(map[int64]topics.CourseExercise, len(found))
	for _, exercise := range found {
		byID[exercise.ID] = exercise
	}
	var missing []int64
	for _, id := range input.ExerciseIDs {
		if _, ok := byID[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return &ExercisesNotFoundError{IDs: missing}
	}

	// Задание подходит модулю, если его тема входит в темы модуля, а уровень в его диапазон.
	topicSet := make(map[int64]bool, len(input.TopicIDs))
	for _, id := range input.TopicIDs {
		topicSet[id] = true
	}
	from, to := levelIndex(input.LevelFrom), levelIndex(input.LevelTo)
	var incompatible []IncompatibleExercise
	for _, id := range input.ExerciseIDs {
		exercise := byID[id]
		wrongTopic := !topicSet[exercise.TopicID]
		level := levelIndex(exercise.Level)
		wrongLevel := level < from || level > to
		switch {
		case wrongTopic && wrongLevel:
			incompatible = append(incompatible, IncompatibleExercise{ID: id, Reason: "topic_and_level"})
		case wrongTopic:
			incompatible = append(incompatible, IncompatibleExercise{ID: id, Reason: "topic"})
		case wrongLevel:
			incompatible = append(incompatible, IncompatibleExercise{ID: id, Reason: "level"})
		}
	}
	if len(incompatible) > 0 {
		return &IncompatibleExercisesError{Items: incompatible}
	}

	if err := tx.Where("module_id = ?", moduleID).Delete(&topics.CourseModuleTopic{}).Error; err != nil {
		return fmt.Errorf("clear module topics: %w", err)
	}
	if err := tx.Where("module_id = ?", moduleID).Delete(&topics.CourseModuleExercise{}).Error; err != nil {
		return fmt.Errorf("clear module exercises: %w", err)
	}
	topicLinks := make([]topics.CourseModuleTopic, len(input.TopicIDs))
	for index, id := range input.TopicIDs {
		topicLinks[index] = topics.CourseModuleTopic{ModuleID: moduleID, TopicID: id}
	}
	if err := tx.Create(&topicLinks).Error; err != nil {
		if isForeignKeyViolation(err) {
			return ErrTopicNotFound // тему удалили между проверкой и записью
		}
		return fmt.Errorf("save module topics: %w", err)
	}
	exerciseLinks := make([]topics.CourseModuleExercise, len(input.ExerciseIDs))
	for index, id := range input.ExerciseIDs {
		exerciseLinks[index] = topics.CourseModuleExercise{ModuleID: moduleID, ExerciseID: id, Position: index + 1}
	}
	if err := tx.Create(&exerciseLinks).Error; err != nil {
		return fmt.Errorf("save module exercises: %w", err)
	}
	return nil
}

// Delete удаляет модуль. Связи удаляются каскадом, задания и темы остаются.
func (s *ModuleService) Delete(ctx context.Context, id int64) error {
	result := s.db.WithContext(ctx).Delete(&topics.CourseModule{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete course module: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrModuleNotFound
	}
	return nil
}
