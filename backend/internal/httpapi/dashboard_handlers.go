package httpapi

import (
	"context"
	"log"
	"net/http"

	"lingoway/internal/dashboard"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type dashboardService interface {
	GetOverview(ctx context.Context, userID int64) (dashboard.Overview, error)
}

type dashboardHTTPHandler struct {
	service dashboardService
}

// registerDashboardRoutes подключает пользовательский дашборд.
// Группа protected уже применяет middleware.Auth и middleware.ActiveUser.
func registerDashboardRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := dashboardHTTPHandler{service: dashboard.NewService(database)}
	protected.GET("/me/dashboard", privateNoStore(), handler.getDashboard)
}

type dashboardStreakResponse struct {
	Days  int `json:"days"`
	Today int `json:"today"`
}

type dashboardWeeklyProgressResponse struct {
	Percent int    `json:"percent"`
	Status  string `json:"status"`
}

type dashboardWordsLearnedResponse struct {
	Total    int `json:"total"`
	ThisWeek int `json:"this_week"`
}

type dashboardMinutesResponse struct {
	Total    int `json:"total"`
	ThisWeek int `json:"this_week"`
}

type dashboardContinueLearningResponse struct {
	LessonID     int64    `json:"lesson_id"`
	Unit         string   `json:"unit"`
	UnitTitle    string   `json:"unit_title"`
	LessonNumber int      `json:"lesson_number"`
	LessonCount  int      `json:"lesson_count"`
	Title        string   `json:"title"`
	Skills       []string `json:"skills"`
}

type dashboardTodayActionResponse struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Href  string `json:"href"`
}

type dashboardResponse struct {
	Streak           dashboardStreakResponse            `json:"streak"`
	WeeklyProgress   dashboardWeeklyProgressResponse    `json:"weekly_progress"`
	WordsLearned     dashboardWordsLearnedResponse      `json:"words_learned"`
	Minutes          dashboardMinutesResponse           `json:"minutes"`
	ContinueLearning *dashboardContinueLearningResponse `json:"continue_learning"`
	TodayActions     []dashboardTodayActionResponse     `json:"today_actions"`
}

func newDashboardResponse(overview dashboard.Overview) dashboardResponse {
	var continueLearning *dashboardContinueLearningResponse
	if overview.ContinueLearning != nil {
		skills := overview.ContinueLearning.Skills
		if skills == nil {
			skills = []string{}
		}
		continueLearning = &dashboardContinueLearningResponse{
			LessonID:     overview.ContinueLearning.LessonID,
			Unit:         overview.ContinueLearning.Unit,
			UnitTitle:    overview.ContinueLearning.UnitTitle,
			LessonNumber: overview.ContinueLearning.LessonNumber,
			LessonCount:  overview.ContinueLearning.LessonCount,
			Title:        overview.ContinueLearning.Title,
			Skills:       skills,
		}
	}

	actions := make([]dashboardTodayActionResponse, 0, len(overview.TodayActions))
	for _, action := range overview.TodayActions {
		actions = append(actions, dashboardTodayActionResponse{
			ID:    action.ID,
			Kind:  action.Kind,
			Title: action.Title,
			Href:  action.Href,
		})
	}

	return dashboardResponse{
		Streak: dashboardStreakResponse{
			Days:  overview.Streak.Days,
			Today: overview.Streak.Today,
		},
		WeeklyProgress: dashboardWeeklyProgressResponse{
			Percent: overview.WeeklyProgress.Percent,
			Status:  overview.WeeklyProgress.Status,
		},
		WordsLearned: dashboardWordsLearnedResponse{
			Total:    overview.WordsLearned.Total,
			ThisWeek: overview.WordsLearned.ThisWeek,
		},
		Minutes: dashboardMinutesResponse{
			Total:    overview.Minutes.Total,
			ThisWeek: overview.Minutes.ThisWeek,
		},
		ContinueLearning: continueLearning,
		TodayActions:     actions,
	}
}

func (h dashboardHTTPHandler) getDashboard(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	overview, err := h.service.GetOverview(c.Request.Context(), userID)
	if err != nil {
		log.Printf("dashboard: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
		return
	}
	c.JSON(http.StatusOK, newDashboardResponse(overview))
}
