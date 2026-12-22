package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lingoway/internal/auth"
	"lingoway/internal/daily"
	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"

	"github.com/gin-gonic/gin"
)

type stubDailyTaskService struct {
	today      daily.TaskView
	outcome    daily.AnswerOutcome
	history    []daily.TaskSummary
	hasMore    bool
	err        error
	lastItemID int64
}

func (s *stubDailyTaskService) GetOrCreateToday(_ context.Context, _ int64) (daily.TaskView, error) {
	return s.today, s.err
}

func (s *stubDailyTaskService) SubmitItemAnswer(_ context.Context, _, itemID int64, _ json.RawMessage) (daily.AnswerOutcome, error) {
	s.lastItemID = itemID
	return s.outcome, s.err
}

func (s *stubDailyTaskService) ListHistory(_ context.Context, _ int64, _, _ int) ([]daily.TaskSummary, bool, error) {
	return s.history, s.hasMore, s.err
}

func newDailyTaskTestRouter(svc dailyTaskService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := dailyTaskHTTPHandler{service: svc}
	group := router.Group("/api/me/daily-task", func(c *gin.Context) {
		c.Set("user_claims", &auth.Claims{UserID: 9, Role: users.RoleStudent})
		c.Next()
	}, privateNoStore())
	group.GET("", handler.getToday)
	group.POST("/items/:id/answer", handler.submitItemAnswer)
	group.GET("/history", handler.listHistory)
	return router
}

func TestNewRouterRegistersDailyTaskRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(nil)
	want := map[string]bool{
		"GET /api/me/daily-task":                  false,
		"POST /api/me/daily-task/items/:id/answer": false,
		"GET /api/me/daily-task/history":          false,
	}
	for _, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Fatalf("route %s not registered", key)
		}
	}
}

func TestDailyTaskHandlers_TodayAnswerAndHistory(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	wordID := int64(33)
	isCorrect := true
	explanation := "algorithm — алгоритм."
	svc := &stubDailyTaskService{
		today: daily.TaskView{
			TaskSummary: daily.TaskSummary{
				ID:                   1,
				Date:                 "2026-12-20",
				Status:               topics.DailyTaskPending,
				TotalItems:           5,
				CompletedItems:       0,
				CorrectItems:         0,
				DictionaryWordsCount: 2,
				CreatedAt:            now,
			},
			Items: []daily.ItemView{
				{
					ID:               10,
					Position:         1,
					Source:           topics.DailySourceDictionaryReview,
					DictionaryWordID: &wordID,
					Level:            models.LevelB1,
					Type:             string(models.ExerciseVocabularyGap),
					Instruction:      "Выберите правильный перевод слова из вашего словаря.",
					QuestionText:     "algorithm",
					Content:          models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"алгоритм"}]}`),
					Answered:         false,
				},
			},
		},
		outcome: daily.AnswerOutcome{
			Item: daily.ItemView{
				ID:               10,
				Position:         1,
				Source:           topics.DailySourceDictionaryReview,
				DictionaryWordID: &wordID,
				Level:            models.LevelB1,
				Type:             string(models.ExerciseVocabularyGap),
				Instruction:      "Выберите правильный перевод слова из вашего словаря.",
				QuestionText:     "algorithm",
				Content:          models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"алгоритм"}]}`),
				Answered:         true,
				IsCorrect:        &isCorrect,
				Explanation:      &explanation,
				AnsweredAt:       &now,
			},
			DailyTask: daily.TaskSummary{
				ID:                   1,
				Date:                 "2026-12-20",
				Status:               topics.DailyTaskInProgress,
				TotalItems:           5,
				CompletedItems:       1,
				CorrectItems:         1,
				DictionaryWordsCount: 2,
				CreatedAt:            now,
			},
			DictionaryReviewSynced: true,
		},
		history: []daily.TaskSummary{
			{ID: 1, Date: "2026-12-20", Status: topics.DailyTaskInProgress, TotalItems: 5, CompletedItems: 1, CorrectItems: 1, DictionaryWordsCount: 2, CreatedAt: now},
		},
	}
	router := newDailyTaskTestRouter(svc)

	// GET /api/me/daily-task
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/daily-task", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET today status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var todayResp dailyTaskResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &todayResp); err != nil {
		t.Fatalf("unmarshal today: %v", err)
	}
	if todayResp.DictionaryWordsCount != 2 || len(todayResp.Items) != 1 || todayResp.Items[0].Explanation != nil {
		t.Fatalf("unexpected today response: %+v", todayResp)
	}

	// POST /api/me/daily-task/items/10/answer
	ansReq := httptest.NewRequest(http.MethodPost, "/api/me/daily-task/items/10/answer", strings.NewReader(`{"response":{"format":"single_choice","choice_id":"c1"}}`))
	ansReq.Header.Set("Content-Type", "application/json")
	ansRec := httptest.NewRecorder()
	router.ServeHTTP(ansRec, ansReq)
	if ansRec.Code != http.StatusOK || svc.lastItemID != 10 {
		t.Fatalf("answer status = %d, itemID = %d, body = %s", ansRec.Code, svc.lastItemID, ansRec.Body.String())
	}
	var ansResp dailyTaskAnswerResponse
	if err := json.Unmarshal(ansRec.Body.Bytes(), &ansResp); err != nil {
		t.Fatalf("unmarshal answer: %v", err)
	}
	if !ansResp.DictionaryReviewSynced || !ansResp.Item.Answered || ansResp.Item.Explanation == nil {
		t.Fatalf("unexpected answer response: %+v", ansResp)
	}

	// GET /api/me/daily-task/history
	histRec := httptest.NewRecorder()
	router.ServeHTTP(histRec, httptest.NewRequest(http.MethodGet, "/api/me/daily-task/history?limit=10&offset=0", nil))
	if histRec.Code != http.StatusOK {
		t.Fatalf("history status = %d, body = %s", histRec.Code, histRec.Body.String())
	}
}

func TestDailyTaskHandlers_Errors(t *testing.T) {
	svc := &stubDailyTaskService{}
	router := newDailyTaskTestRouter(svc)

	// Missing response field -> 422 INVALID_INPUT
	req := httptest.NewRequest(http.MethodPost, "/api/me/daily-task/items/10/answer", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty body status = %d, want 422", rec.Code)
	}

	// Already answered -> 409 ITEM_ALREADY_ANSWERED
	svc.err = daily.ErrItemAlreadyAnswered
	req2 := httptest.NewRequest(http.MethodPost, "/api/me/daily-task/items/10/answer", strings.NewReader(`{"response":{"format":"word_recall","remembered":true}}`))
	req2.Header.Set("Content-Type", "application/json")
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409", rec2.Code)
	}
}
