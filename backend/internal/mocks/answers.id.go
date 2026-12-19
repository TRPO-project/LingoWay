package mocks

import (
	"net/http"
	"strconv"

	"lingoway/internal/middleware"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() {
	registerRoute(routeMock{
		method:       http.MethodGet,
		path:         "/api/answers/:answer_id",
		requiresAuth: true,
		handler:      getMockAnswerByID,
	})
}

func getMockAnswerByID(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		writeMockError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	answerID, err := strconv.ParseInt(c.Param("answer_id"), 10, 64)
	if err != nil || answerID < 1 {
		writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
		return
	}
	answer, found := getMockAnswer(answerID)
	if !found || answer.UserID != claims.UserID {
		writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
		return
	}
	if answer.Status == models.AnswerPending {
		settled, settledOK := settleMockAnswer(answerID)
		if !settledOK {
			writeMockError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
			return
		}
		answer = settled
	}
	c.JSON(http.StatusOK, mockAnswerJSON(answer))
}
