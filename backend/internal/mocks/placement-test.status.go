package mocks

import (
	"net/http"

	"lingoway/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() {
	registerRoute(routeMock{
		method:       http.MethodGet,
		path:         "/api/placement-test/status",
		requiresAuth: true,
		handler:      getPlacementStatus,
	})
}

// getPlacementStatus сообщает, пройден ли Placement Test текущим пользователем.
// На реальном бэкенде статус должен храниться в БД, а не в памяти мока.
func getPlacementStatus(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		writeMockError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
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
