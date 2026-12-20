package program

import (
	_ "embed"
	"encoding/json"
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

//go:embed fixtures/program.json
var programJSON []byte

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/me/program",
		RequiresAuth: true,
		Handler:      getProgram,
	})
}

// getProgram - статичный мок программы обучения. Маршрута нет ни в реальном API,
// ни в OpenAPI; он вынесен в раздел "Необходимо реализовать API".
// Уроки идут из мок-фикстур, а прогресс и статусы юнитов фиктивные.
func getProgram(c *gin.Context, _ *gorm.DB) {
	if _, ok := middleware.GetClaims(c); !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	var payload any
	if err := json.Unmarshal(programJSON, &payload); err != nil {
		mocks.WriteError(c, http.StatusInternalServerError, "MOCK_NOT_READY", "Мок программы обучения не готов.")
		return
	}
	c.JSON(http.StatusOK, payload)
}
