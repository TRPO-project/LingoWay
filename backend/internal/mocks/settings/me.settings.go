package settings

import (
	"net/http"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type settingsInput struct {
	DailyGoalMinutes *int    `json:"daily_goal_minutes"`
	Notifications    *bool   `json:"notifications"`
	Difficulty       *string `json:"difficulty"`
	LanguageVariant  *string `json:"language_variant"`
}

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/me/settings",
		RequiresAuth: true,
		Handler:      getSettings,
	})
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodPatch,
		Path:         "/api/me/settings",
		RequiresAuth: true,
		Handler:      patchSettings,
	})
}

// getSettings отдаёт настройки обучения текущего пользователя из памяти мока.
func getSettings(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	c.JSON(http.StatusOK, ForUser(claims.UserID))
}

// patchSettings меняет переданные поля настроек. На реальном бэкенде значения
// должны храниться в БД.
func patchSettings(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		mocks.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}
	var input settingsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		mocks.WriteError(c, http.StatusBadRequest, "INVALID_INPUT", "Проверьте значения настроек.")
		return
	}
	if input.DailyGoalMinutes == nil && input.Notifications == nil && input.Difficulty == nil && input.LanguageVariant == nil {
		mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Не переданы поля для обновления.")
		return
	}

	values, message := updateForUser(claims.UserID, func(values *Values) string {
		if input.DailyGoalMinutes != nil {
			if !allowedDailyGoals[*input.DailyGoalMinutes] {
				return "Недопустимая дневная цель."
			}
			values.DailyGoalMinutes = *input.DailyGoalMinutes
		}
		if input.Notifications != nil {
			values.Notifications = *input.Notifications
		}
		if input.Difficulty != nil {
			if !allowedDifficulty[*input.Difficulty] {
				return "Недопустимая сложность."
			}
			values.Difficulty = *input.Difficulty
		}
		if input.LanguageVariant != nil {
			if !allowedVariants[*input.LanguageVariant] {
				return "Недопустимый вариант английского."
			}
			values.LanguageVariant = *input.LanguageVariant
		}
		return ""
	})
	if message != "" {
		mocks.WriteError(c, http.StatusUnprocessableEntity, "VALIDATION_ERROR", message)
		return
	}
	c.JSON(http.StatusOK, values)
}
