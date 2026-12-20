package mocks

import (
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks/fixtures"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type placementFinishInput struct {
	AnswerIDs []int64 `json:"answer_ids"`
}

func init() {
	registerRoute(routeMock{
		method:       http.MethodPost,
		path:         "/api/placement-test/finish",
		requiresAuth: true,
		handler:      finishPlacement,
	})
}

// finishPlacement - мок завершения Placement Test. Он принимает ID уже
// проверенных ответов текущего пользователя, считает результат и запоминает
// уровень. На реальном бэкенде здесь будет адаптивная логика и запись в БД.
func finishPlacement(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		writeMockError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	if _, completed := placementForUser(claims.UserID); completed {
		writeMockError(c, http.StatusConflict, "PLACEMENT_ALREADY_COMPLETED", "Placement-тест уже пройден.")
		return
	}

	var input placementFinishInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.AnswerIDs) == 0 {
		writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Передайте ID ответов на все вопросы.")
		return
	}
	placementExercises := fixtures.ModuleExercises(placementModuleID)
	if len(placementExercises) == 0 {
		writeMockError(c, http.StatusInternalServerError, "MOCK_NOT_READY", "Мок Placement Test ещё не готов.")
		return
	}
	required := make(map[int64]bool, len(placementExercises))
	for _, exercise := range placementExercises {
		required[exercise.ID] = true
	}

	seenAnswers := make(map[int64]bool, len(input.AnswerIDs))
	seenExercises := make(map[int64]bool, len(input.AnswerIDs))
	correct := 0
	for _, answerID := range input.AnswerIDs {
		if answerID < 1 || seenAnswers[answerID] {
			writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответы должны быть уникальными.")
			return
		}
		seenAnswers[answerID] = true
		answer, found := getMockAnswer(answerID)
		if !found || answer.UserID != claims.UserID {
			writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
			return
		}
		if answer.Status != models.AnswerChecked {
			writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответ ещё не проверен.")
			return
		}
		exercise, found := fixtures.ExerciseByID(answer.ExerciseID)
		if !found || exercise.ModuleID != placementModuleID {
			writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Ответ не относится к Placement Test.")
			return
		}
		if seenExercises[exercise.ID] {
			writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "На один вопрос отправлено несколько ответов.")
			return
		}
		seenExercises[exercise.ID] = true
		if answer.IsCorrect != nil && *answer.IsCorrect {
			correct += 1
		}
	}
	if len(seenExercises) != len(required) {
		writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Нужно ответить на все вопросы Placement Test.")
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
