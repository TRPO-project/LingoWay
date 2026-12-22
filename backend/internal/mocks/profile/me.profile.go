package profile

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"
	"lingoway/internal/mocks/settings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

//go:embed fixtures/profile.json
var profileJSON []byte

type profileFixture struct {
	LearningGoals []string `json:"learning_goals"`
}

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/me/profile",
		RequiresAuth: true,
		Handler:      getProfile,
	})
}

// getProfile - мок данных профиля. Имя, email и уровень берёт AuthContext из
// /api/me, а цели и сводка предпочтений приходят из этого мока.
// Маршрута нет ни в реальном API, ни в OpenAPI; он вынесен в раздел
// "Необходимо реализовать API".
func getProfile(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	var fixture profileFixture
	if err := json.Unmarshal(profileJSON, &fixture); err != nil {
		mocks.WriteError(c, http.StatusInternalServerError, "MOCK_NOT_READY", "Мок профиля не готов.")
		return
	}
	values := settings.ForUser(claims.UserID)
	goals := append([]string(nil), fixture.LearningGoals...)
	goals = append(goals, fmt.Sprintf("Daily %d min", values.DailyGoalMinutes))
	c.JSON(http.StatusOK, gin.H{
		"learning_goals": goals,
		"preferences": gin.H{
			"notifications":    values.Notifications,
			"difficulty":       values.Difficulty,
			"language_variant": values.LanguageVariant,
		},
	})
}
