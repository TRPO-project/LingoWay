package placement

import (
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/placement-test/status",
		RequiresAuth: true,
		Handler:      getPlacementStatus,
	})
}

// getPlacementStatus сообщает, пройден ли Placement Test текущим пользователем.
// На реальном бэкенде статус должен храниться в БД, а не в памяти мока.
func getPlacementStatus(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	record, completed := placementForUser(claims.UserID)
	if !completed {
		c.JSON(http.StatusOK, gin.H{
			"completed":    false,
			"level":        nil,
			"completed_at": nil,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"completed":    true,
		"level":        record.Level,
		"completed_at": record.CompletedAt,
	})
}
