package progress

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrWordNotFound     = errors.New("dictionary word not found")
	ErrExerciseNotFound = errors.New("exercise not found")
	ErrTopicNotFound    = errors.New("topic not found")

	validLevels = map[models.CEFRLevel]bool{
		models.LevelA1: true,
		models.LevelA2: true,
		models.LevelB1: true,
		models.LevelB2: true,
		models.LevelC1: true,
		models.LevelC2: true,
	}
)

// ValidationError описывает ошибку проверки входных данных; Message безопасно показать клиенту.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(message string) error { return &ValidationError{Message: message} }

// WordView — слово личного словаря вместе с вычисленными показателями забывания.
type WordView struct {
	ID                     int64
	Word                   string
	Translation            *string
	Definition             *string
	Level                  models.CEFRLevel
	TopicID                *int64
	SourceExerciseID       *int64
	SourceCourseExerciseID *int64
	Repetitions            int
	CorrectCount           int
	WrongCount             int
	StabilityDays          float64
	Retention              float64
	ForgettingCoefficient  float64
	NeedsReview            bool
	LastReviewedAt         time.Time
	NextReviewAt           time.Time
	CreatedAt              time.Time
}

// WordInput — входные данные для сохранения слова в личный словарь вручную или из кастомного источника.
type WordInput struct {
	Word           string
	NormalizedWord string
	Translation    *string
	Definition     *string
	Level          models.CEFRLevel
	TopicID        *int64
	IsCorrect      bool
}

// Normalize проверяет и очищает поля WordInput.
func (i *WordInput) Normalize() error {
	word, normalized, err := NormalizeWord(i.Word)
	if err != nil {
		return err
	}
	i.Word = word
	i.NormalizedWord = normalized

	translation, err := normalizeOptionalText("translation", i.Translation, maxTranslationLength)
	if err != nil {
		return err
	}
	i.Translation = translation

	definition, err := normalizeOptionalText("definition", i.Definition, maxDefinitionLength)
	if err != nil {
		return err
	}
	i.Definition = definition

	if !validLevels[i.Level] {
		return invalid("level: допустимы A1, A2, B1, B2, C1, C2.")
	}
	if i.TopicID != nil && *i.TopicID < 1 {
		return invalid("topic_id: должно быть положительным числом.")
	}
	return nil
}

// DictionaryFilter задаёт параметры выборки личного словаря.
type DictionaryFilter struct {
	Levels      []models.CEFRLevel
	NeedsReview *bool
	Search      string
	Limit       int
	Offset      int
}

// ExerciseRecordInput передаёт данные проверенного задания в сервисный хук сохранения слов.
type ExerciseRecordInput struct {
	ExerciseType           models.ExerciseType
	Level                  models.CEFRLevel
	TopicID                *int64
	SourceExerciseID       *int64
	SourceCourseExerciseID *int64
	Content                models.JSON
	AnswerKey              models.JSON
	IsCorrect              bool
}

// Service управляет личным словарём пользователя и расчётом прогресса по уровням.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service {
	return &Service{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// GetProgress возвращает прогресс по переходам A1-A2 .. C1-C2 с учётом коэффициента забывчивости.
func (s *Service) GetProgress(ctx context.Context, userID int64) (ProgressReport, error) {
	var words []users.UserDictionaryWord
	err := s.db.WithContext(ctx).
		Select("id", "level", "repetitions", "stability_days", "last_reviewed_at").
		Where("user_id = ?", userID).
		Find(&words).Error
	if err != nil {
		return ProgressReport{}, fmt.Errorf("load dictionary for progress: %w", err)
	}
	return CalculateLevelProgress(words, s.now()), nil
}

// ListDictionary возвращает постраничный список слов личного словаря с показателями забывания.
func (s *Service) ListDictionary(ctx context.Context, userID int64, filter DictionaryFilter) ([]WordView, bool, error) {
	now := s.now()
	query := s.db.WithContext(ctx).Model(&users.UserDictionaryWord{}).Where("user_id = ?", userID)

	if len(filter.Levels) > 0 {
		query = query.Where("level IN ?", filter.Levels)
	}
	if filter.NeedsReview != nil {
		if *filter.NeedsReview {
			query = query.Where(
				"(repetitions = 0 OR EXTRACT(EPOCH FROM (?::timestamptz - last_reviewed_at)) / 86400.0 > stability_days * ?)",
				now, math.Ln2,
			)
		} else {
			query = query.Where(
				"(repetitions > 0 AND EXTRACT(EPOCH FROM (?::timestamptz - last_reviewed_at)) / 86400.0 <= stability_days * ?)",
				now, math.Ln2,
			)
		}
	}
	if filter.Search != "" {
		pattern := "%" + escapeLike(filter.Search) + "%"
		query = query.Where(
			`(word ILIKE ? ESCAPE '\' OR COALESCE(translation, '') ILIKE ? ESCAPE '\' OR COALESCE(definition, '') ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern,
		)
	}

	if filter.NeedsReview != nil && *filter.NeedsReview {
		query = query.Order("repetitions ASC, last_reviewed_at ASC, id ASC")
	} else {
		query = query.Order("last_reviewed_at DESC, id DESC")
	}

	var rows []users.UserDictionaryWord
	err := query.Limit(filter.Limit + 1).Offset(filter.Offset).Find(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list dictionary: %w", err)
	}
	hasMore := len(rows) > filter.Limit
	if hasMore {
		rows = rows[:filter.Limit]
	}

	items := make([]WordView, 0, len(rows))
	for _, row := range rows {
		items = append(items, wordViewFromModel(row, now))
	}
	return items, hasMore, nil
}

// SaveWord добавляет слово в личный словарь или обновляет существующее как новое повторение.
// Второй возвращаемый параметр сообщает, была ли создана новая запись.
func (s *Service) SaveWord(ctx context.Context, userID int64, input WordInput) (WordView, bool, error) {
	if err := input.Normalize(); err != nil {
		return WordView{}, false, err
	}
	now := s.now()
	var saved users.UserDictionaryWord
	var created bool

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}
		if input.TopicID != nil {
			var count int64
			if err := tx.Model(&topics.Topic{}).Where("id = ?", *input.TopicID).Count(&count).Error; err != nil {
				return fmt.Errorf("check topic: %w", err)
			}
			if count == 0 {
				return ErrTopicNotFound
			}
		}
		entry := ExtractedWord{
			Word:           input.Word,
			NormalizedWord: input.NormalizedWord,
			Translation:    input.Translation,
			Definition:     input.Definition,
		}
		rows, createdCount, err := upsertWordsTx(tx, userID, upsertParams{
			Words:     []ExtractedWord{entry},
			Level:     input.Level,
			TopicID:   input.TopicID,
			IsCorrect: input.IsCorrect,
			Now:       now,
		})
		if err != nil {
			return err
		}
		saved = rows[0]
		created = createdCount > 0
		return nil
	})
	if err != nil {
		return WordView{}, false, err
	}
	return wordViewFromModel(saved, now), created, nil
}

// RecordExerciseResult — сервисный хук для сохранения слов из задания в личный словарь.
// Предназначен для вызова из HTTP-ручки и будущего обработчика проверки ответов.
func (s *Service) RecordExerciseResult(ctx context.Context, userID int64, input ExerciseRecordInput) ([]WordView, error) {
	if !validLevels[input.Level] {
		return nil, invalid("level: допустимы A1, A2, B1, B2, C1, C2.")
	}
	extracted, err := ExtractWordsFromExercise(input.ExerciseType, input.Content, input.AnswerKey)
	if err != nil {
		return nil, err
	}
	if len(extracted) == 0 {
		return []WordView{}, nil
	}

	now := s.now()
	var saved []users.UserDictionaryWord
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}
		rows, _, err := upsertWordsTx(tx, userID, upsertParams{
			Words:                  extracted,
			Level:                  input.Level,
			TopicID:                input.TopicID,
			SourceExerciseID:       input.SourceExerciseID,
			SourceCourseExerciseID: input.SourceCourseExerciseID,
			IsCorrect:              input.IsCorrect,
			Now:                    now,
		})
		if err != nil {
			return err
		}
		saved = rows
		return nil
	})
	if err != nil {
		return nil, err
	}

	result := make([]WordView, 0, len(saved))
	for _, row := range saved {
		result = append(result, wordViewFromModel(row, now))
	}
	return result, nil
}

// RecordFromModuleExercise извлекает слова из опубликованного задания модуля (exercises)
// с проверкой доступа и сохраняет их в личный словарь пользователя.
func (s *Service) RecordFromModuleExercise(ctx context.Context, userID, exerciseID int64, isCorrect bool) ([]WordView, error) {
	type exerciseRow struct {
		ID        int64               `gorm:"column:id"`
		Type      models.ExerciseType `gorm:"column:type"`
		Content   models.JSON         `gorm:"column:content"`
		AnswerKey models.JSON         `gorm:"column:answer_key"`
		Level     models.CEFRLevel    `gorm:"column:level"`
		TopicID   int64               `gorm:"column:topic_id"`
	}
	var row exerciseRow
	err := s.db.WithContext(ctx).
		Table("exercises AS e").
		Select("e.id, e.type, e.content, e.answer_key, m.difficulty AS level, m.topic_id").
		Joins("JOIN modules AS m ON m.id = e.module_id").
		Where("e.id = ? AND m.status = ? AND (m.visibility = ? OR m.created_by_user_id = ?)",
			exerciseID, string(models.ModuleReady), string(models.VisibilityPublic), userID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load module exercise: %w", err)
	}

	topicID := row.TopicID
	exID := row.ID
	return s.RecordExerciseResult(ctx, userID, ExerciseRecordInput{
		ExerciseType:     row.Type,
		Level:            row.Level,
		TopicID:          &topicID,
		SourceExerciseID: &exID,
		Content:          row.Content,
		AnswerKey:        row.AnswerKey,
		IsCorrect:        isCorrect,
	})
}

// RecordFromCourseExercise извлекает слова из задания курса (course_exercises)
// и сохраняет их в личный словарь пользователя.
func (s *Service) RecordFromCourseExercise(ctx context.Context, userID, courseExerciseID int64, isCorrect bool) ([]WordView, error) {
	var exercise topics.CourseExercise
	err := s.db.WithContext(ctx).Where("id = ?", courseExerciseID).Take(&exercise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load course exercise: %w", err)
	}

	topicID := exercise.TopicID
	ceID := exercise.ID
	return s.RecordExerciseResult(ctx, userID, ExerciseRecordInput{
		ExerciseType:           exercise.Type,
		Level:                  exercise.Level,
		TopicID:                &topicID,
		SourceCourseExerciseID: &ceID,
		Content:                exercise.Content,
		AnswerKey:              exercise.AnswerKey,
		IsCorrect:              isCorrect,
	})
}

// ReviewWord обновляет коэффициент забывчивости слова после повторения (is_correct: true/false).
func (s *Service) ReviewWord(ctx context.Context, userID, wordID int64, isCorrect bool) (WordView, error) {
	now := s.now()
	var updated users.UserDictionaryWord

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row users.UserDictionaryWord
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", wordID, userID).
			Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrWordNotFound
		}
		if err != nil {
			return fmt.Errorf("lock dictionary word: %w", err)
		}

		next := ApplyReview(ReviewState{
			Repetitions:    row.Repetitions,
			CorrectCount:   row.CorrectCount,
			WrongCount:     row.WrongCount,
			StabilityDays:  row.StabilityDays,
			LastReviewedAt: row.LastReviewedAt,
		}, isCorrect, now)

		row.Repetitions = next.Repetitions
		row.CorrectCount = next.CorrectCount
		row.WrongCount = next.WrongCount
		row.StabilityDays = next.StabilityDays
		row.LastReviewedAt = next.LastReviewedAt
		row.UpdatedAt = now

		if err := tx.Model(&users.UserDictionaryWord{}).
			Where("id = ? AND user_id = ?", wordID, userID).
			Updates(map[string]any{
				"repetitions":      row.Repetitions,
				"correct_count":    row.CorrectCount,
				"wrong_count":      row.WrongCount,
				"stability_days":   row.StabilityDays,
				"last_reviewed_at": row.LastReviewedAt,
				"updated_at":       row.UpdatedAt,
			}).Error; err != nil {
			return fmt.Errorf("update dictionary word review: %w", err)
		}
		updated = row
		return nil
	})
	if err != nil {
		return WordView{}, err
	}
	return wordViewFromModel(updated, now), nil
}

// DeleteWord удаляет слово из личного словаря текущего пользователя.
func (s *Service) DeleteWord(ctx context.Context, userID, wordID int64) error {
	result := s.db.WithContext(ctx).
		Where("id = ? AND user_id = ?", wordID, userID).
		Delete(&users.UserDictionaryWord{})
	if result.Error != nil {
		return fmt.Errorf("delete dictionary word: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrWordNotFound
	}
	return nil
}

type upsertParams struct {
	Words                  []ExtractedWord
	Level                  models.CEFRLevel
	TopicID                *int64
	SourceExerciseID       *int64
	SourceCourseExerciseID *int64
	IsCorrect              bool
	Now                    time.Time
}

func lockUserTx(tx *gorm.DB, userID int64) error {
	var locked []int64
	if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).
		Table("users").Where("id = ?", userID).Pluck("id", &locked).Error; err != nil {
		return fmt.Errorf("lock user: %w", err)
	}
	if len(locked) == 0 {
		return ErrUserNotFound
	}
	return nil
}

func upsertWordsTx(tx *gorm.DB, userID int64, params upsertParams) ([]users.UserDictionaryWord, int, error) {
	norms := make([]string, len(params.Words))
	for i, w := range params.Words {
		norms[i] = w.NormalizedWord
	}

	var existingRows []users.UserDictionaryWord
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND normalized_word IN ?", userID, norms).
		Find(&existingRows).Error; err != nil {
		return nil, 0, fmt.Errorf("load existing dictionary words: %w", err)
	}
	existingByNorm := make(map[string]*users.UserDictionaryWord, len(existingRows))
	for i := range existingRows {
		existingByNorm[existingRows[i].NormalizedWord] = &existingRows[i]
	}

	result := make([]users.UserDictionaryWord, 0, len(params.Words))
	createdCount := 0

	for _, entry := range params.Words {
		existing, found := existingByNorm[entry.NormalizedWord]
		if !found {
			state := NewReviewState(params.IsCorrect, params.Now)
			row := users.UserDictionaryWord{
				UserID:                 userID,
				Word:                   entry.Word,
				NormalizedWord:         entry.NormalizedWord,
				Translation:            entry.Translation,
				Definition:             entry.Definition,
				Level:                  params.Level,
				TopicID:                params.TopicID,
				SourceExerciseID:       params.SourceExerciseID,
				SourceCourseExerciseID: params.SourceCourseExerciseID,
				Repetitions:            state.Repetitions,
				CorrectCount:           state.CorrectCount,
				WrongCount:             state.WrongCount,
				StabilityDays:          state.StabilityDays,
				LastReviewedAt:         state.LastReviewedAt,
				CreatedAt:              params.Now,
				UpdatedAt:              params.Now,
			}
			if err := tx.Create(&row).Error; err != nil {
				return nil, 0, fmt.Errorf("create dictionary word: %w", err)
			}
			result = append(result, row)
			createdCount++
			continue
		}

		next := ApplyReview(ReviewState{
			Repetitions:    existing.Repetitions,
			CorrectCount:   existing.CorrectCount,
			WrongCount:     existing.WrongCount,
			StabilityDays:  existing.StabilityDays,
			LastReviewedAt: existing.LastReviewedAt,
		}, params.IsCorrect, params.Now)

		updates := map[string]any{
			"repetitions":      next.Repetitions,
			"correct_count":    next.CorrectCount,
			"wrong_count":      next.WrongCount,
			"stability_days":   next.StabilityDays,
			"last_reviewed_at": next.LastReviewedAt,
			"updated_at":       params.Now,
		}
		existing.Repetitions = next.Repetitions
		existing.CorrectCount = next.CorrectCount
		existing.WrongCount = next.WrongCount
		existing.StabilityDays = next.StabilityDays
		existing.LastReviewedAt = next.LastReviewedAt
		existing.UpdatedAt = params.Now

		if entry.Translation != nil {
			existing.Translation = entry.Translation
			updates["translation"] = entry.Translation
		}
		if entry.Definition != nil {
			existing.Definition = entry.Definition
			updates["definition"] = entry.Definition
		}
		if existing.TopicID == nil && params.TopicID != nil {
			existing.TopicID = params.TopicID
			updates["topic_id"] = params.TopicID
		}
		if existing.SourceExerciseID == nil && params.SourceExerciseID != nil {
			existing.SourceExerciseID = params.SourceExerciseID
			updates["source_exercise_id"] = params.SourceExerciseID
		}
		if existing.SourceCourseExerciseID == nil && params.SourceCourseExerciseID != nil {
			existing.SourceCourseExerciseID = params.SourceCourseExerciseID
			updates["source_course_exercise_id"] = params.SourceCourseExerciseID
		}

		if err := tx.Model(&users.UserDictionaryWord{}).
			Where("id = ? AND user_id = ?", existing.ID, userID).
			Updates(updates).Error; err != nil {
			return nil, 0, fmt.Errorf("update dictionary word: %w", err)
		}
		result = append(result, *existing)
	}

	return result, createdCount, nil
}

func wordViewFromModel(row users.UserDictionaryWord, now time.Time) WordView {
	mem := ComputeMemoryState(row.Repetitions, row.StabilityDays, row.LastReviewedAt, now)
	return WordView{
		ID:                     row.ID,
		Word:                   row.Word,
		Translation:            row.Translation,
		Definition:             row.Definition,
		Level:                  row.Level,
		TopicID:                row.TopicID,
		SourceExerciseID:       row.SourceExerciseID,
		SourceCourseExerciseID: row.SourceCourseExerciseID,
		Repetitions:            row.Repetitions,
		CorrectCount:           row.CorrectCount,
		WrongCount:             row.WrongCount,
		StabilityDays:          round2(row.StabilityDays),
		Retention:              round4(mem.Retention),
		ForgettingCoefficient:  round4(mem.ForgettingCoefficient),
		NeedsReview:            mem.NeedsReview,
		LastReviewedAt:         row.LastReviewedAt,
		NextReviewAt:           mem.NextReviewAt,
		CreatedAt:              row.CreatedAt,
	}
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
