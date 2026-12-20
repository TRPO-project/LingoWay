package lesson

import (
	"encoding/json"
	"sync"
	"time"

	"lingoway/internal/mocks"
	"lingoway/internal/models"
)

// Answer хранит ответ, созданный моком. Его использует и Lesson, и Placement Test.
type Answer struct {
	ID         int64
	UserID     int64
	ExerciseID int64
	Response   json.RawMessage
	Status     models.AnswerStatus
	Score      *float64
	IsCorrect  *bool
	Feedback   *string
	CreatedAt  time.Time
	CheckedAt  *time.Time
}

var mockAnswerState = struct {
	sync.Mutex
	nextID int64
	items  map[int64]Answer
}{
	nextID: 930001,
	items:  map[int64]Answer{},
}

func floatPointer(value float64) *float64 { return &value }
func boolPointer(value bool) *bool        { return &value }
func stringPointer(value string) *string  { return &value }

func newMockAnswer(userID, exerciseID int64, response json.RawMessage, checked bool, score float64, feedback string) Answer {
	now := time.Now().UTC()
	answer := Answer{
		UserID:     userID,
		ExerciseID: exerciseID,
		Response:   response,
		Status:     models.AnswerPending,
		CreatedAt:  now,
	}
	if checked {
		answer.Status = models.AnswerChecked
		answer.Score = floatPointer(score)
		answer.IsCorrect = boolPointer(score == 1)
		answer.Feedback = stringPointer(feedback)
		answer.CheckedAt = &now
	}

	mockAnswerState.Lock()
	answer.ID = mockAnswerState.nextID
	mockAnswerState.nextID++
	mockAnswerState.items[answer.ID] = answer
	mockAnswerState.Unlock()
	return answer
}

func settleMockAnswer(answerID int64) (Answer, bool) {
	mockAnswerState.Lock()
	defer mockAnswerState.Unlock()

	answer, ok := mockAnswerState.items[answerID]
	if !ok {
		return Answer{}, false
	}
	if answer.Status == models.AnswerPending {
		now := time.Now().UTC()
		feedback := "Ответ принят."
		if exercise, found := mocks.FixtureExerciseByID(answer.ExerciseID); found && exercise.Explanation != "" {
			feedback = "Ответ принят. " + exercise.Explanation
		}
		answer.Status = models.AnswerChecked
		answer.Score = floatPointer(1)
		answer.IsCorrect = boolPointer(true)
		answer.Feedback = stringPointer(feedback)
		answer.CheckedAt = &now
		mockAnswerState.items[answerID] = answer
	}
	return answer, true
}

// GetMockAnswer возвращает ответ из мок-хранилища. Его использует Placement Test
// при завершении теста.
func GetMockAnswer(answerID int64) (Answer, bool) {
	mockAnswerState.Lock()
	defer mockAnswerState.Unlock()
	answer, ok := mockAnswerState.items[answerID]
	return answer, ok
}

// mockAnswerJSON повторяет публичные поля Answer из OpenAPI.
func mockAnswerJSON(answer Answer) map[string]any {
	return map[string]any{
		"id":          answer.ID,
		"exercise_id": answer.ExerciseID,
		"response":    answer.Response,
		"status":      answer.Status,
		"score":       answer.Score,
		"is_correct":  answer.IsCorrect,
		"feedback":    answer.Feedback,
		"error":       nil,
		"created_at":  answer.CreatedAt,
		"checked_at":  answer.CheckedAt,
	}
}
