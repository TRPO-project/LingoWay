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
		path:         "/api/me/dashboard",
		requiresAuth: true,
		handler:      getDashboard,
	})
}

// getDashboard - статичный мок пользовательского дашборда. Маршрута нет ни в
// реальном API, ни в контракте. Значения взяты из дизайна и не связаны с
// прогрессом: учёта активности, слов, минут и рекомендаций на бэкенде пока нет.
func getDashboard(c *gin.Context, _ *gorm.DB) {
	if _, ok := middleware.GetClaims(c); !ok {
		writeMockError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется вход в систему.")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"streak": gin.H{
			"days":  4,
			"today": 1,
		},
		"weekly_progress": gin.H{
			"percent": 68,
			"status":  "on_track",
		},
		"words_learned": gin.H{
			"total":     1248,
			"this_week": 32,
		},
		"minutes": gin.H{
			"total":     94,
			"this_week": 18,
		},
		"continue_learning": gin.H{
			"lesson_id":     920102,
			"unit":          "Unit 3",
			"unit_title":    "Workplace communication",
			"lesson_number": 4,
			"lesson_count":  6,
			"title":         "Work grammar",
			"skills":        []string{"Грамматика", "Лексика"},
		},
		"today_actions": []gin.H{
			{
				"id":    "vocabulary-10",
				"kind":  "vocabulary",
				"title": "10 минут лексики",
				"href":  "/lessons/920101",
			},
			{
				"id":    "listening-1",
				"kind":  "listening",
				"title": "1 задание на аудирование",
				"href":  "/practice",
			},
			{
				"id":    "review-12",
				"kind":  "review",
				"title": "Повторить 12 слов",
				"href":  "/lessons/920101",
			},
		},
	})
}
