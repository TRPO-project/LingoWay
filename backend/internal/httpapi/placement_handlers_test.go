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
	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/placement"

	"github.com/gin-gonic/gin"
)

type stubPlacementService struct {
	status           placement.Status
	startView        placement.SessionStepView
	startCreated     bool
	answerView       placement.SessionStepView
	finishResult     placement.FinishResult
	err              error
	lastQuestionID   int64
	lastAnswerIDs    []int64
	adaptiveFinished bool
}

func (s *stubPlacementService) GetStatus(_ context.Context, _ int64) (placement.Status, error) {
	return s.status, s.err
}

func (s *stubPlacementService) StartOrResume(_ context.Context, _ int64) (placement.SessionStepView, bool, error) {
	return s.startView, s.startCreated, s.err
}

func (s *stubPlacementService) SubmitAnswer(_ context.Context, _, questionID int64, _ placement.SingleChoiceResponse) (placement.SessionStepView, error) {
	s.lastQuestionID = questionID
	return s.answerView, s.err
}

func (s *stubPlacementService) FinishAdaptiveSession(_ context.Context, _ int64) (placement.FinishResult, error) {
	s.adaptiveFinished = true
	return s.finishResult, s.err
}

func (s *stubPlacementService) FinishWithAnswerIDs(_ context.Context, _ int64, answerIDs []int64) (placement.FinishResult, error) {
	s.lastAnswerIDs = answerIDs
	return s.finishResult, s.err
}

func newPlacementTestRouter(svc placementService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := placementHTTPHandler{service: svc}
	group := router.Group("/api/placement-test", func(c *gin.Context) {
		c.Set("user_claims", &auth.Claims{UserID: 15, Role: users.RoleStudent})
		c.Next()
	}, privateNoStore())
	group.GET("/status", handler.getStatus)
	group.POST("/start", handler.start)
	group.POST("/answer", handler.submitAnswer)
	group.POST("/finish", handler.finish)
	return router
}

func TestNewRouterRegistersPlacementRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(nil)
	want := map[string]bool{
		"GET /api/placement-test/status":  false,
		"POST /api/placement-test/start":  false,
		"POST /api/placement-test/answer": false,
		"POST /api/placement-test/finish": false,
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

func TestPlacementHandlers_StatusOpenAPIShape(t *testing.T) {
	svc := &stubPlacementService{status: placement.Status{Completed: false}}
	router := newPlacementTestRouter(svc)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/placement-test/status", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(payload) != 3 || payload["completed"] != false || payload["level"] != nil || payload["completed_at"] != nil {
		t.Fatalf("unexpected status payload: %v", payload)
	}
}

func TestPlacementHandlers_AdaptiveStartAndAnswer(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	b2 := models.LevelB2
	correct, total := 7, 10
	svc := &stubPlacementService{
		startCreated: true,
		startView: placement.SessionStepView{
			SessionID:      1,
			Status:         topics.PlacementInProgress,
			Step:           1,
			TotalQuestions: 10,
			AnsweredCount:  0,
			Question: &placement.QuestionView{
				ID:           7,
				Source:       placement.QuestionSourceBank,
				Level:        models.LevelB1,
				Type:         models.ExerciseGrammarTense,
				Instruction:  "Выберите правильный вариант.",
				QuestionText: "I ___ here since 2021.",
				Content:      models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"work"}]}`),
			},
		},
		answerView: placement.SessionStepView{
			SessionID:      1,
			Status:         topics.PlacementCompleted,
			Step:           10,
			TotalQuestions: 10,
			AnsweredCount:  10,
			Completed:      true,
			Level:          &b2,
			Correct:        &correct,
			Total:          &total,
			CompletedAt:    &now,
		},
	}
	router := newPlacementTestRouter(svc)

	// POST /api/placement-test/start -> 201
	startRec := httptest.NewRecorder()
	router.ServeHTTP(startRec, httptest.NewRequest(http.MethodPost, "/api/placement-test/start", nil))
	if startRec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, want 201, body = %s", startRec.Code, startRec.Body.String())
	}

	// POST /api/placement-test/answer -> 200 completed
	ansReq := httptest.NewRequest(http.MethodPost, "/api/placement-test/answer", strings.NewReader(`{"question_id":7,"response":{"format":"single_choice","choice_id":"c1"}}`))
	ansReq.Header.Set("Content-Type", "application/json")
	ansRec := httptest.NewRecorder()
	router.ServeHTTP(ansRec, ansReq)
	if ansRec.Code != http.StatusOK || svc.lastQuestionID != 7 {
		t.Fatalf("answer status = %d, qID = %d, body = %s", ansRec.Code, svc.lastQuestionID, ansRec.Body.String())
	}
	var payload placementSessionStepResponse
	if err := json.Unmarshal(ansRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !payload.Completed || payload.Level == nil || *payload.Level != models.LevelB2 {
		t.Fatalf("unexpected completed payload: %+v", payload)
	}
}

func TestPlacementHandlers_FinishModesAndConflicts(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	svc := &stubPlacementService{
		finishResult: placement.FinishResult{
			Completed:   true,
			Level:       models.LevelA2,
			Correct:     2,
			Total:       3,
			CompletedAt: now,
		},
	}
	router := newPlacementTestRouter(svc)

	// Mode A: OpenAPI finish with answer_ids
	reqA := httptest.NewRequest(http.MethodPost, "/api/placement-test/finish", strings.NewReader(`{"answer_ids":[11,12,13]}`))
	reqA.Header.Set("Content-Type", "application/json")
	recA := httptest.NewRecorder()
	router.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK || len(svc.lastAnswerIDs) != 3 {
		t.Fatalf("finish answer_ids status = %d, ids = %v, body = %s", recA.Code, svc.lastAnswerIDs, recA.Body.String())
	}

	// Mode B: Adaptive finish with empty body
	recB := httptest.NewRecorder()
	router.ServeHTTP(recB, httptest.NewRequest(http.MethodPost, "/api/placement-test/finish", nil))
	if recB.Code != http.StatusOK || !svc.adaptiveFinished {
		t.Fatalf("finish adaptive status = %d, adaptiveFinished = %v", recB.Code, svc.adaptiveFinished)
	}

	// Already completed -> 409 PLACEMENT_ALREADY_COMPLETED
	svc.err = placement.ErrAlreadyCompleted
	recConflict := httptest.NewRecorder()
	router.ServeHTTP(recConflict, httptest.NewRequest(http.MethodPost, "/api/placement-test/start", nil))
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409", recConflict.Code)
	}
	var errResp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recConflict.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}
	if errResp.Error.Code != "PLACEMENT_ALREADY_COMPLETED" {
		t.Fatalf("error.code = %q, want PLACEMENT_ALREADY_COMPLETED", errResp.Error.Code)
	}
}
