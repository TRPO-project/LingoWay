package placement

import (
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"
	"lingoway/internal/mocks/lesson"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type placementFinishInput struct {
	AnswerIDs []int64 `json:"answer_ids"`
}

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodPost,
		Path:         "/api/placement-test/finish",
		RequiresAuth: true,
		Handler:      finishPlacement,
	})
}

// finishPlacement - мок завершения Placement Test. Он принимает ID уже
// проверенных ответов текущего пользователя, считает результат и запоминает
// уровень. На реальном бэкенде здесь будет адаптивная логика и запись в БД.
func finishPlacement(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	if _, completed := placementForUser(claims.UserID); completed {
		mocks.WriteError(c, http.StatusConflict, "PLACEMENT_ALREADY_COMPLETED", "Placement-тест уже пройден.")
		return
	}

	var input placementFinishInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.AnswerIDs) == 0 {
		mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Передайте ID ответов на все вопросы.")
		return
	}
	required := placementExerciseIDs()
	if len(required) == 0 {
		mocks.WriteError(c, http.StatusInternalServerError, "MOCK_NOT_READY", "Мок Placement Test ещё не готов.")
		return
	}

	seenAnswers := make(map[int64]bool, len(input.AnswerIDs))
	seenExercises := make(map[int64]bool, len(input.AnswerIDs))
	correct := 0
	for _, answerID := range input.AnswerIDs {
		if answerID < 1 || seenAnswers[answerID] {
			mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответы должны быть уникальными.")
			return
		}
		seenAnswers[answerID] = true
		answer, found := lesson.GetMockAnswer(answerID)
		if !found || answer.UserID != claims.UserID {
			mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
			return
		}
		if answer.Status != models.AnswerChecked {
			mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответ ещё не проверен.")
			return
		}
		if !required[answer.ExerciseID] {
			mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответ не относится к Placement Test.")
			return
		}
		if seenExercises[answer.ExerciseID] {
			mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "На один вопрос отправлено несколько ответов.")
			return
		}
		seenExercises[answer.ExerciseID] = true
		if answer.IsCorrect != nil && *answer.IsCorrect {
			correct += 1
		}
	}
	if len(seenExercises) != len(required) {
		mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Нужно ответить на все вопросы Placement Test.")
		return
	}

	record := completePlacement(claims.UserID, correct, len(required))
	c.JSON(http.StatusOK, gin.H{
		"completed":    true,
		"level":        record.Level,
		"correct":      record.Correct,
		"total":        record.Total,
		"completed_at": record.CompletedAt,
	})
}
