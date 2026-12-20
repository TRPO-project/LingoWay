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
	"lingoway/internal/models/users"
	"lingoway/internal/progress"

	"github.com/gin-gonic/gin"
)

type stubProgressService struct {
	report         progress.ProgressReport
	summary        progress.DictionarySummary
	reviewQueue    progress.ReviewQueueResult
	words          []progress.WordView
	hasMore        bool
	singleWord     progress.WordView
	savedWord      progress.WordView
	savedCreated   bool
	updatedWord    progress.WordView
	recordedWords  []progress.WordView
	reviewedWord   progress.WordView
	err            error
	lastFilter     progress.DictionaryFilter
	lastQueue      progress.ReviewQueueFilter
	lastPatch      progress.WordPatch
	lastExerciseID int64
	lastCourseExID int64
	lastReviewID   int64
	lastReviewOK   bool
	lastDeleteID   int64
}

func (s *stubProgressService) GetProgress(_ context.Context, _ int64) (progress.ProgressReport, error) {
	return s.report, s.err
}

func (s *stubProgressService) ListDictionary(_ context.Context, _ int64, filter progress.DictionaryFilter) ([]progress.WordView, bool, error) {
	s.lastFilter = filter
	return s.words, s.hasMore, s.err
}

func (s *stubProgressService) GetWord(_ context.Context, _, _ int64) (progress.WordView, error) {
	return s.singleWord, s.err
}

func (s *stubProgressService) SaveWord(_ context.Context, _ int64, _ progress.WordInput) (progress.WordView, bool, error) {
	return s.savedWord, s.savedCreated, s.err
}

func (s *stubProgressService) UpdateWord(_ context.Context, _, _ int64, patch progress.WordPatch) (progress.WordView, error) {
	s.lastPatch = patch
	return s.updatedWord, s.err
}

func (s *stubProgressService) GetDictionarySummary(_ context.Context, _ int64) (progress.DictionarySummary, error) {
	return s.summary, s.err
}

func (s *stubProgressService) GetReviewQueue(_ context.Context, _ int64, filter progress.ReviewQueueFilter) (progress.ReviewQueueResult, error) {
	s.lastQueue = filter
	return s.reviewQueue, s.err
}

func (s *stubProgressService) RecordFromModuleExercise(_ context.Context, _, exerciseID int64, _ bool) ([]progress.WordView, error) {
	s.lastExerciseID = exerciseID
	return s.recordedWords, s.err
}

func (s *stubProgressService) RecordFromCourseExercise(_ context.Context, _, courseExerciseID int64, _ bool) ([]progress.WordView, error) {
	s.lastCourseExID = courseExerciseID
	return s.recordedWords, s.err
}

func (s *stubProgressService) ReviewWord(_ context.Context, _, wordID int64, isCorrect bool) (progress.WordView, error) {
	s.lastReviewID = wordID
	s.lastReviewOK = isCorrect
	return s.reviewedWord, s.err
}

func (s *stubProgressService) DeleteWord(_ context.Context, _, wordID int64) error {
	s.lastDeleteID = wordID
	return s.err
}

func newProgressTestRouter(svc progressService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := progressHTTPHandler{service: svc}
	protected := router.Group("/api", func(c *gin.Context) {
		c.Set("user_claims", &auth.Claims{UserID: 7, Role: users.RoleStudent})
		c.Next()
	})
	protected.GET("/me/progress", privateNoStore(), handler.getProgress)
	dict := protected.Group("/me/dictionary", privateNoStore())
	dict.GET("/summary", handler.getSummary)
	dict.GET("/review-queue", handler.getReviewQueue)
	dict.GET("/words", handler.listWords)
	dict.POST("/words", handler.saveWord)
	dict.GET("/words/:id", handler.getWord)
	dict.PATCH("/words/:id", handler.updateWord)
	dict.POST("/words/:id/review", handler.reviewWord)
	dict.DELETE("/words/:id", handler.deleteWord)
	dict.POST("/from-exercise", handler.recordFromExercise)
	return router
}

func TestNewRouterRegistersProgressRoutesWithoutConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(nil)
	want := map[string]bool{
		"GET /api/me/progress":                     false,
		"GET /api/me/dictionary/summary":           false,
		"GET /api/me/dictionary/review-queue":      false,
		"GET /api/me/dictionary/words":             false,
		"POST /api/me/dictionary/words":            false,
		"GET /api/me/dictionary/words/:id":         false,
		"PATCH /api/me/dictionary/words/:id":       false,
		"POST /api/me/dictionary/words/:id/review": false,
		"DELETE /api/me/dictionary/words/:id":      false,
		"POST /api/me/dictionary/from-exercise":    false,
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

func TestProgressHandlers_GetProgress(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	report := progress.CalculateLevelProgress([]users.UserDictionaryWord{
		{Level: models.LevelA1, Repetitions: 1, StabilityDays: 3, LastReviewedAt: now},
	}, now)
	svc := &stubProgressService{report: report}
	router := newProgressTestRouter(svc)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/progress", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var payload progressResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(payload.Levels) != 5 || payload.Levels[0].FromLevel != models.LevelA1 || payload.Levels[0].ToLevel != models.LevelA2 || payload.Levels[0].TargetWords != 500 {
		t.Fatalf("unexpected levels: %+v", payload.Levels)
	}
	if payload.Summary.TotalWords != 1 || payload.Summary.EffectiveWords != 1 {
		t.Fatalf("unexpected summary: %+v", payload.Summary)
	}
}

func TestProgressHandlers_DictionaryExtendedEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	example := "An algorithm solves a problem step by step."
	word := progress.WordView{
		ID:                    101,
		Word:                  "algorithm",
		ExampleSentence:       &example,
		Level:                 models.LevelB1,
		Status:                progress.WordStatusLearning,
		Repetitions:           1,
		CorrectCount:          1,
		StabilityDays:         3,
		Retention:             1,
		ForgettingCoefficient: 0,
		LastReviewedAt:        now,
		NextReviewAt:          now.Add(50 * time.Hour),
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	svc := &stubProgressService{
		words:         []progress.WordView{word},
		singleWord:    word,
		savedWord:     word,
		savedCreated:  true,
		updatedWord:   word,
		recordedWords: []progress.WordView{word},
		reviewedWord:  word,
		summary: progress.DictionarySummary{
			TotalWords:   4,
			ByStatus:     map[progress.WordStatus]int{progress.WordStatusLearning: 4},
			ByLevel:      map[models.CEFRLevel]int{models.LevelB1: 4},
			DueForReview: 1,
		},
		reviewQueue: progress.ReviewQueueResult{
			Items:    []progress.WordView{word},
			TotalDue: 3,
		},
	}
	router := newProgressTestRouter(svc)

	// GET /api/me/dictionary/summary
	sumRec := httptest.NewRecorder()
	router.ServeHTTP(sumRec, httptest.NewRequest(http.MethodGet, "/api/me/dictionary/summary", nil))
	if sumRec.Code != http.StatusOK {
		t.Fatalf("summary status = %d, body = %s", sumRec.Code, sumRec.Body.String())
	}

	// GET /api/me/dictionary/review-queue
	qRec := httptest.NewRecorder()
	router.ServeHTTP(qRec, httptest.NewRequest(http.MethodGet, "/api/me/dictionary/review-queue?level=B1&topic_id=1,2&limit=5", nil))
	if qRec.Code != http.StatusOK || svc.lastQueue.Limit != 5 || len(svc.lastQueue.TopicIDs) != 2 {
		t.Fatalf("review-queue status = %d, filter = %+v", qRec.Code, svc.lastQueue)
	}

	// GET /api/me/dictionary/words with status & topic_id filters
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/api/me/dictionary/words?level=b1,B2&status=learning,needs_review&topic_id=1&needs_review=true&q=alg&limit=10&offset=0", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listRec.Code, listRec.Body.String())
	}
	if len(svc.lastFilter.Levels) != 2 || len(svc.lastFilter.Statuses) != 2 || len(svc.lastFilter.TopicIDs) != 1 {
		t.Fatalf("unexpected filter parsed: %+v", svc.lastFilter)
	}

	// GET /api/me/dictionary/words/101
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/me/dictionary/words/101", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get word status = %d, body = %s", getRec.Code, getRec.Body.String())
	}

	// PATCH /api/me/dictionary/words/101 (tri-state: set example_sentence, clear note with null)
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/me/dictionary/words/101", strings.NewReader(`{"example_sentence":"New example","note":null,"level":"B2"}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch word status = %d, body = %s", patchRec.Code, patchRec.Body.String())
	}
	if !svc.lastPatch.ExampleSentenceSet || !svc.lastPatch.NoteSet || svc.lastPatch.Note != nil || !svc.lastPatch.LevelSet || svc.lastPatch.Level != models.LevelB2 {
		t.Fatalf("unexpected patch parsed: %+v", svc.lastPatch)
	}

	// POST /api/me/dictionary/words (201 Created)
	saveReq := httptest.NewRequest(http.MethodPost, "/api/me/dictionary/words", strings.NewReader(`{"word":"algorithm","level":"B1","example_sentence":"Use an algorithm."}`))
	saveReq.Header.Set("Content-Type", "application/json")
	saveRec := httptest.NewRecorder()
	router.ServeHTTP(saveRec, saveReq)
	if saveRec.Code != http.StatusCreated {
		t.Fatalf("save status = %d, want 201, body = %s", saveRec.Code, saveRec.Body.String())
	}

	// POST /api/me/dictionary/from-exercise
	fromExReq := httptest.NewRequest(http.MethodPost, "/api/me/dictionary/from-exercise", strings.NewReader(`{"exercise_id":55,"is_correct":true}`))
	fromExReq.Header.Set("Content-Type", "application/json")
	fromExRec := httptest.NewRecorder()
	router.ServeHTTP(fromExRec, fromExReq)
	if fromExRec.Code != http.StatusOK || svc.lastExerciseID != 55 {
		t.Fatalf("from-exercise status = %d, exID = %d, body = %s", fromExRec.Code, svc.lastExerciseID, fromExRec.Body.String())
	}

	// POST /api/me/dictionary/words/101/review
	revReq := httptest.NewRequest(http.MethodPost, "/api/me/dictionary/words/101/review", strings.NewReader(`{"is_correct":false}`))
	revReq.Header.Set("Content-Type", "application/json")
	revRec := httptest.NewRecorder()
	router.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK || svc.lastReviewID != 101 || svc.lastReviewOK {
		t.Fatalf("review status = %d, id = %d, ok = %v", revRec.Code, svc.lastReviewID, svc.lastReviewOK)
	}

	// DELETE /api/me/dictionary/words/101
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/api/me/dictionary/words/101", nil))
	if delRec.Code != http.StatusNoContent || svc.lastDeleteID != 101 {
		t.Fatalf("delete status = %d, id = %d", delRec.Code, svc.lastDeleteID)
	}
}

func TestProgressHandlers_ValidationErrors(t *testing.T) {
	svc := &stubProgressService{}
	router := newProgressTestRouter(svc)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"invalid level query", http.MethodGet, "/api/me/dictionary/words?level=Z9", "", http.StatusBadRequest, "INVALID_QUERY"},
		{"invalid status query", http.MethodGet, "/api/me/dictionary/words?status=unknown", "", http.StatusBadRequest, "INVALID_QUERY"},
		{"invalid topic_id query", http.MethodGet, "/api/me/dictionary/words?topic_id=abc", "", http.StatusBadRequest, "INVALID_QUERY"},
		{"invalid review-queue limit", http.MethodGet, "/api/me/dictionary/review-queue?limit=99", "", http.StatusBadRequest, "INVALID_QUERY"},
		{"invalid needs_review query", http.MethodGet, "/api/me/dictionary/words?needs_review=maybe", "", http.StatusBadRequest, "INVALID_QUERY"},
		{"unknown field in save word", http.MethodPost, "/api/me/dictionary/words", `{"word":"hi","level":"A1","bad":1}`, http.StatusBadRequest, "INVALID_JSON"},
		{"null level in patch word", http.MethodPatch, "/api/me/dictionary/words/10", `{"level":null}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"unknown field in patch word", http.MethodPatch, "/api/me/dictionary/words/10", `{"extra":true}`, http.StatusBadRequest, "INVALID_JSON"},
		{"both exercise ids in from-exercise", http.MethodPost, "/api/me/dictionary/from-exercise", `{"exercise_id":1,"course_exercise_id":2,"is_correct":true}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"missing is_correct in from-exercise", http.MethodPost, "/api/me/dictionary/from-exercise", `{"exercise_id":1}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"missing is_correct in review", http.MethodPost, "/api/me/dictionary/words/10/review", `{}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"bad id on review", http.MethodPost, "/api/me/dictionary/words/abc/review", `{"is_correct":true}`, http.StatusBadRequest, "INVALID_ID"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var payload struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if payload.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %q, want %q", payload.Error.Code, tc.wantCode)
			}
		})
	}
}
