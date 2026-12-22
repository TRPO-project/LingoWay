package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"lingoway/internal/auth"
	"lingoway/internal/dashboard"
	"lingoway/internal/models/users"

	"github.com/gin-gonic/gin"
)

type stubDashboardService struct {
	overview dashboard.Overview
	err      error
}

func (s *stubDashboardService) GetOverview(_ context.Context, _ int64) (dashboard.Overview, error) {
	return s.overview, s.err
}

func newDashboardTestRouter(svc dashboardService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := dashboardHTTPHandler{service: svc}
	router.GET("/api/me/dashboard", func(c *gin.Context) {
		c.Set("user_claims", &auth.Claims{UserID: 5, Role: users.RoleStudent})
		c.Next()
	}, privateNoStore(), handler.getDashboard)
	return router
}

func TestNewRouterRegistersDashboardRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(nil)
	for _, route := range router.Routes() {
		if route.Method == http.MethodGet && route.Path == "/api/me/dashboard" {
			return
		}
	}
	t.Fatalf("route GET /api/me/dashboard not registered")
}

func TestDashboardHandler_FullResponse(t *testing.T) {
	svc := &stubDashboardService{
		overview: dashboard.Overview{
			Streak:         dashboard.Streak{Days: 4, Today: 1},
			WeeklyProgress: dashboard.WeeklyProgress{Percent: 67, Status: "on_track"},
			WordsLearned:   dashboard.WordsLearned{Total: 25, ThisWeek: 6},
			Minutes:        dashboard.Minutes{Total: 90, ThisWeek: 20},
			ContinueLearning: &dashboard.ContinueLearning{
				LessonID:     14,
				Unit:         "Юнит 2",
				UnitTitle:    "IT",
				LessonNumber: 2,
				LessonCount:  5,
				Title:        "Algorithms",
				Skills:       []string{"Лексика", "Грамматика"},
			},
			TodayActions: []dashboard.TodayAction{
				{ID: "lesson-14", Kind: "lesson", Title: "Продолжить: Algorithms", Href: "/lessons/14"},
				{ID: "review-3", Kind: "review", Title: "Повторить 3 слова", Href: "/progress"},
			},
		},
	}
	router := newDashboardTestRouter(svc)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/dashboard", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var payload dashboardResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.Streak.Days != 4 || payload.WeeklyProgress.Status != "on_track" || payload.WordsLearned.Total != 25 {
		t.Fatalf("unexpected dashboard payload: %+v", payload)
	}
	if payload.ContinueLearning == nil || payload.ContinueLearning.LessonID != 14 || len(payload.TodayActions) != 2 {
		t.Fatalf("unexpected continue_learning / actions: %+v", payload)
	}
}

func TestDashboardHandler_EmptyStateAndError(t *testing.T) {
	// Empty state returns null continue_learning and [] today_actions (matches dashboardApi.js)
	svc := &stubDashboardService{
		overview: dashboard.Overview{
			WeeklyProgress: dashboard.WeeklyProgress{Percent: 0, Status: "on_track"},
		},
	}
	router := newDashboardTestRouter(svc)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/dashboard", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if raw["continue_learning"] != nil {
		t.Fatalf("expected continue_learning=null, got %v", raw["continue_learning"])
	}
	actions, ok := raw["today_actions"].([]any)
	if !ok || len(actions) != 0 {
		t.Fatalf("expected empty JSON array for today_actions, got %#v", raw["today_actions"])
	}

	// Internal error -> 500 INTERNAL_ERROR
	svc.err = errors.New("db failed")
	errRec := httptest.NewRecorder()
	router.ServeHTTP(errRec, httptest.NewRequest(http.MethodGet, "/api/me/dashboard", nil))
	if errRec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", errRec.Code)
	}
}
