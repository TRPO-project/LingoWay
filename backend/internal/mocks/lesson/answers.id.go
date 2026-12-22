package lesson

import (
	"net/http"
	"strconv"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/answers/:answer_id",
		RequiresAuth: true,
		Handler:      getMockAnswerByID,
	})
}

func getMockAnswerByID(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	answerID, err := strconv.ParseInt(c.Param("answer_id"), 10, 64)
	if err != nil || answerID < 1 {
		mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
		return
	}
	answer, found := GetMockAnswer(answerID)
	if !found || answer.UserID != claims.UserID {
		mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
		return
	}
	if answer.Status == models.AnswerPending {
		settled, settledOK := settleMockAnswer(answerID)
		if !settledOK {
			mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
			return
		}
		answer = settled
	}
	c.JSON(http.StatusOK, mockAnswerJSON(answer))
}
