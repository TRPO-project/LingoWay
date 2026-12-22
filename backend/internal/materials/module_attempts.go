package materials

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/llm"
	"lingoway/internal/models/topics"
	"lingoway/internal/progress"

	"gorm.io/gorm"
)

type attemptKey struct{}

// WithAttemptKey привязывает Idempotency-Key к отправке всего урока.
// Если клиент не задал ключ, каждая отправка считается новой попыткой.
func WithAttemptKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, attemptKey{}, strings.ToLower(key))
}

// В answers каждой строке нужен уникальный request_key. Первая строка использует
// ключ попытки, остальные получают UUID по умолчанию из БД. attempt_key связывает
// все ответы урока, в том числе пропуски.
type storedModuleAnswer struct {
	ModuleAnswer
	AttemptKey string `json:"attempt_key"`
	Format     string `json:"format"`
}

func saveModuleAttempt(ctx context.Context, tx *gorm.DB, userID int64, module topics.Module, exercises []topics.Exercise, answers []ModuleAnswer, reviews []ExerciseReview) error {
	key, _ := ctx.Value(attemptKey{}).(string)
	if key == "" {
		var err error
		key, err = generateRandomUUID()
		if err != nil {
			return err
		}
	}
	if !idempotencyKeyPattern.MatchString(key) || len(exercises) == 0 {
		return ErrInvalidModuleAnswers
	}
	submitted := make(map[int64]ModuleAnswer, len(answers))
	for _, answer := range answers {
		submitted[answer.ExerciseID] = answer
	}
	ids := make([]int64, len(exercises))
	for i, exercise := range exercises {
		ids[i] = exercise.ID
		if _, ok := submitted[exercise.ID]; !ok {
			submitted[exercise.ID] = ModuleAnswer{ExerciseID: exercise.ID}
		}
	}

	// Захват до проверки защищает и первую одновременную отправку, когда
	// строки в answers ещё нет. При повторе словарь обновлять нельзя.
	lockKey := fmt.Sprintf("module-attempt:%d:%s", userID, key)
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", lockKey).Error; err != nil {
		return err
	}
	var saved []llm.Answer
	if err := tx.Select("exercise_id", "response").
		Where("user_id = ? AND (request_key = ? OR (exercise_id IN ? AND response->>'attempt_key' = ?))", userID, key, ids, key).
		Find(&saved).Error; err != nil {
		return err
	}
	if len(saved) > 0 {
		return verifyAttemptReplay(saved, submitted, key)
	}

	now := time.Now().UTC()
	rows := make([]llm.Answer, len(exercises))
	for i, exercise := range exercises {
		var content struct {
			Format string `json:"format"`
		}
		if err := json.Unmarshal(exercise.Content, &content); err != nil {
			return err
		}
		raw, err := json.Marshal(storedModuleAnswer{ModuleAnswer: submitted[exercise.ID], AttemptKey: key, Format: content.Format})
		if err != nil {
			return err
		}
		row := llm.Answer{UserID: userID, ExerciseID: exercise.ID, Response: models.JSON(raw)}
		switch reviews[i].Status {
		case "skipped":
			row.Status = models.AnswerSkipped
		case "self_review":
			row.Status = models.AnswerSelfReview
		case "correct", "incorrect":
			score := 0.0
			if reviews[i].Status == "correct" {
				score = 1
			}
			row.Status, row.Score, row.Feedback, row.CheckedAt = models.AnswerChecked, &score, &exercise.Explanation, &now
		default:
			return ErrInvalidModuleAnswers
		}
		rows[i] = row
	}
	rows[0].RequestKey = key
	if err := tx.Create(&rows).Error; err != nil {
		return err
	}
	dictionary := progress.NewService(tx)
	for i, exercise := range exercises {
		if rows[i].Status != models.AnswerChecked {
			continue
		}
		_, err := dictionary.RecordExerciseResult(ctx, userID, progress.ExerciseRecordInput{
			ExerciseType: exercise.Type, Level: module.Difficulty, TopicID: &module.TopicID, SourceExerciseID: &exercise.ID,
			Content: exercise.Content, AnswerKey: exercise.AnswerKey, IsCorrect: reviews[i].Status == "correct",
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Сопоставляем ответы по ID, поскольку порядок JSON-полей в PostgreSQL и порядок
// ответов в повторном POST могут отличаться. Порядок токенов имеет значение.
func verifyAttemptReplay(saved []llm.Answer, submitted map[int64]ModuleAnswer, key string) error {
	if len(saved) != len(submitted) {
		return ErrMaterialIdempotencyConflict
	}
	for _, row := range saved {
		var previous storedModuleAnswer
		if err := json.Unmarshal(row.Response, &previous); err != nil {
			return err
		}
		answer, exists := submitted[row.ExerciseID]
		if !exists || previous.AttemptKey != key || !reflect.DeepEqual(previous.ModuleAnswer, answer) {
			return ErrMaterialIdempotencyConflict
		}
		delete(submitted, row.ExerciseID)
	}
	return nil
}
