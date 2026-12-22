package dashboard

import (
	_ "embed"
	"encoding/json"
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

//go:embed fixtures/dashboard.json
var dashboardJSON []byte

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/me/dashboard",
		RequiresAuth: true,
		Handler:      getDashboard,
	})
}

// getDashboard - статичный мок пользовательского дашборда. Маршрута нет ни в
// реальном API, ни в OpenAPI; он вынесен в раздел "Необходимо реализовать API".
// Данные лежат в fixtures/dashboard.json и не связаны с прогрессом пользователя.
func getDashboard(c *gin.Context, _ *gorm.DB) {
	if _, ok := middleware.GetClaims(c); !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	var payload any
	if err := json.Unmarshal(dashboardJSON, &payload); err != nil {
		mocks.WriteError(c, http.StatusInternalServerError, "MOCK_NOT_READY", "Мок дашборда не готов.")
		return
	}
	c.JSON(http.StatusOK, payload)
}
