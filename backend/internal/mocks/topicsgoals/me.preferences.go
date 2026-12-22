package topicsgoals

import (
	"net/http"
	"sync"

	"lingoway/internal/middleware"
	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// preferences хранит цели и недельную нагрузку, пока для них нет реального API.
// Значения живут в памяти процесса и сбрасываются при перезапуске бэкенда.
type preferences struct {
	Goals             []string `json:"goals"`
	WeeklyGoalMinutes int      `json:"weekly_goal_minutes"`
}

var (
	preferencesMu      sync.Mutex
	preferencesByUser  = map[int64]preferences{}
	defaultPreferences = preferences{
		Goals:             []string{"travel", "work"},
		WeeklyGoalMinutes: 30,
	}
	allowedGoals = map[string]bool{
		"travel":   true,
		"work":     true,
		"study":    true,
		"everyday": true,
		"exams":    true,
		"culture":  true,
	}
	allowedWeeklyGoals = map[int]bool{
		15: true,
		30: true,
		60: true,
		90: true,
	}
)

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/me/preferences",
		RequiresAuth: true,
		Handler:      getPreferences,
	})
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodPatch,
		Path:         "/api/me/preferences",
		RequiresAuth: true,
		Handler:      patchPreferences,
	})
}

func preferencesFor(userID int64) preferences {
	preferencesMu.Lock()
	defer preferencesMu.Unlock()

	current, ok := preferencesByUser[userID]
	if !ok {
		current = preferences{
			Goals:             append([]string(nil), defaultPreferences.Goals...),
			WeeklyGoalMinutes: defaultPreferences.WeeklyGoalMinutes,
		}
		preferencesByUser[userID] = current
	}
	return preferences{
		Goals:             append([]string(nil), current.Goals...),
		WeeklyGoalMinutes: current.WeeklyGoalMinutes,
	}
}

func normalizeGoals(goals []string) ([]string, bool) {
	if len(goals) == 0 {
		return nil, false
	}
	seen := make(map[string]bool, len(goals))
	normalized := make([]string, 0, len(goals))
	for _, goal := range goals {
		if !allowedGoals[goal] {
			return nil, false
		}
		if seen[goal] {
			continue
		}
		seen[goal] = true
		normalized = append(normalized, goal)
	}
	return normalized, true
}

func preferencesError(c *gin.Context, code, message string) {
	c.JSON(http.StatusBadRequest, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

func getPreferences(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User is not authorized"})
		return
	}
	c.JSON(http.StatusOK, preferencesFor(claims.UserID))
}

func patchPreferences(c *gin.Context, _ *gorm.DB) {
	claims, ok := middleware.GetClaims(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User is not authorized"})
		return
	}

	var request struct {
		Goals             *[]string `json:"goals"`
		WeeklyGoalMinutes *int      `json:"weekly_goal_minutes"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		preferencesError(c, "VALIDATION_ERROR", "Проверьте выбранные значения.")
		return
	}
	if request.Goals == nil && request.WeeklyGoalMinutes == nil {
		preferencesError(c, "VALIDATION_ERROR", "Не переданы поля для обновления.")
		return
	}

	current := preferencesFor(claims.UserID)
	if request.Goals != nil {
		goals, valid := normalizeGoals(*request.Goals)
		if !valid {
			preferencesError(c, "VALIDATION_ERROR", "Выберите хотя бы одну цель из списка.")
			return
		}
		current.Goals = goals
	}
	if request.WeeklyGoalMinutes != nil {
		if !allowedWeeklyGoals[*request.WeeklyGoalMinutes] {
			preferencesError(c, "VALIDATION_ERROR", "Недопустимая цель на неделю.")
			return
		}
		current.WeeklyGoalMinutes = *request.WeeklyGoalMinutes
	}

	preferencesMu.Lock()
	preferencesByUser[claims.UserID] = current
	preferencesMu.Unlock()

	c.JSON(http.StatusOK, current)
}
