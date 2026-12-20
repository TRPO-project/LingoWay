package mocks

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks/fixtures"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type mockAnswerInput struct {
	Response json.RawMessage `json:"response"`
}

func init() {
	registerRoute(routeMock{
		method:       http.MethodPost,
		path:         "/api/exercises/:exercise_id/answers",
		requiresAuth: true,
		handler:      postExerciseAnswer,
	})
}

// postExerciseAnswer - мок отправки ответа. Закрытые задания проверяются сразу,
// открытые создают pending-ответ и отдают 202, как в контракте. Через GET ответа
// мок сразу возвращает checked, без настоящего LLM.
func postExerciseAnswer(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		writeMockError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	exerciseID, err := strconv.ParseInt(c.Param("exercise_id"), 10, 64)
	if err != nil || exerciseID < 1 {
		writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
		return
	}
	exercise, found := fixtures.ExerciseByID(exerciseID)
	if !found {
		writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
		return
	}

	var input mockAnswerInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Response) == 0 {
		writeMockError(c, http.StatusBadRequest, "INVALID_INPUT", "Нужно поле response.")
		return
	}
	var payload answerPayload
	if err := json.Unmarshal(input.Response, &payload); err != nil {
		writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Некорректный формат ответа.")
		return
	}

	pending, score, validation := checkMockAnswer(exercise, payload)
	if validation != "" {
		writeMockError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", validation)
		return
	}
	if pending {
		answer := newMockAnswer(claims.UserID, exercise.ID, input.Response, false, 0, "")
		now := time.Now().UTC()
		c.JSON(http.StatusAccepted, gin.H{
			"answer": mockAnswerJSON(answer),
			"llm_request": gin.H{
				"id":          answer.ID + 1_000_000,
				"operation":   "check_answer",
				"status":      "queued",
				"material_id": nil,
				"module_id":   nil,
				"answer_id":   answer.ID,
				"error":       nil,
				"created_at":  now,
				"finished_at": nil,
			},
		})
		return
	}

	answer := newMockAnswer(claims.UserID, exercise.ID, input.Response, true, score, exercise.Explanation)
	c.JSON(http.StatusCreated, mockAnswerJSON(answer))
}
