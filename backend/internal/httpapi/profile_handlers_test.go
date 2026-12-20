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
	"lingoway/internal/profile"

	"github.com/gin-gonic/gin"
)

type stubProfileService struct {
	account     *profile.Account
	settings    profile.Settings
	preferences profile.Preferences
	err         error
}

func (s *stubProfileService) GetAccount(_ context.Context, _ int64) (*profile.Account, error) {
	if s.err != nil {
		return nil, s.err
	}
	copyAccount := *s.account
	return &copyAccount, nil
}

func (s *stubProfileService) GetProfile(_ context.Context, _ int64) (*profile.Profile, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &profile.Profile{
		Account:       *s.account,
		Settings:      s.settings,
		Preferences:   s.preferences,
		LearningGoals: profile.BuildLearningGoals(s.preferences.Goals, s.settings.DailyGoalMinutes),
	}, nil
}

func (s *stubProfileService) GetSettings(_ context.Context, _ int64) (profile.Settings, error) {
	if s.err != nil {
		return profile.Settings{}, s.err
	}
	return s.settings, nil
}

func (s *stubProfileService) UpdateSettings(_ context.Context, _ int64, patch profile.SettingsPatch) (profile.Settings, error) {
	if s.err != nil {
		return profile.Settings{}, s.err
	}
	if patch.DailyGoalMinutes != nil {
		s.settings.DailyGoalMinutes = *patch.DailyGoalMinutes
	}
	if patch.Notifications != nil {
		s.settings.Notifications = *patch.Notifications
	}
	if patch.Difficulty != nil {
		s.settings.Difficulty = *patch.Difficulty
	}
	if patch.LanguageVariant != nil {
		s.settings.LanguageVariant = *patch.LanguageVariant
	}
	return s.settings, nil
}

func (s *stubProfileService) GetPreferences(_ context.Context, _ int64) (profile.Preferences, error) {
	if s.err != nil {
		return profile.Preferences{}, s.err
	}
	return s.preferences, nil
}

func (s *stubProfileService) UpdatePreferences(_ context.Context, _ int64, patch profile.PreferencesPatch) (profile.Preferences, error) {
	if s.err != nil {
		return profile.Preferences{}, s.err
	}
	if patch.Goals != nil {
		s.preferences.Goals = append([]users.LearningGoal(nil), (*patch.Goals)...)
	}
	if patch.WeeklyGoalMinutes != nil {
		s.preferences.WeeklyGoalMinutes = *patch.WeeklyGoalMinutes
	}
	return s.preferences, nil
}

func newProfileTestRouter(svc profileService, userID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	handler := profileHTTPHandler{service: svc}
	group := router.Group("/api/me", func(c *gin.Context) {
		if userID > 0 {
			c.Set("user_claims", &auth.Claims{UserID: userID, Role: users.RoleStudent})
		}
		c.Next()
	}, privateNoStore())
	group.GET("", handler.getMe)
	group.GET("/profile", handler.getProfile)
	group.GET("/settings", handler.getSettings)
	group.PATCH("/settings", handler.patchSettings)
	group.GET("/preferences", handler.getPreferences)
	group.PATCH("/preferences", handler.patchPreferences)
	return router
}

func newDefaultStubService() *stubProfileService {
	level := models.LevelB1
	return &stubProfileService{
		account: &profile.Account{
			ID:        42,
			Email:     "student@example.com",
			Name:      "Иван",
			Role:      users.RoleStudent,
			IsBlocked: false,
			Level:     &level,
			CreatedAt: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
		},
		settings:    profile.DefaultSettings(),
		preferences: profile.DefaultPreferences(),
	}
}

func TestProfileHandlers_GetMe(t *testing.T) {
	svc := newDefaultStubService()
	router := newProfileTestRouter(svc, 42)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload["id"] != float64(42) || payload["user_id"] != float64(42) {
		t.Fatalf("unexpected id/user_id: %v", payload)
	}
	if payload["email"] != "student@example.com" || payload["name"] != "Иван" || payload["level"] != "B1" {
		t.Fatalf("unexpected payload: %v", payload)
	}
}

func TestProfileHandlers_GetMeNullLevel(t *testing.T) {
	svc := newDefaultStubService()
	svc.account.Level = nil
	router := newProfileTestRouter(svc, 42)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	val, exists := payload["level"]
	if !exists || val != nil {
		t.Fatalf("level = %v (exists=%v), want explicit null", val, exists)
	}
}

func TestProfileHandlers_GetProfile(t *testing.T) {
	svc := newDefaultStubService()
	router := newProfileTestRouter(svc, 42)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/profile", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}
	var payload profileResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.User.ID != 42 || payload.User.Email != "student@example.com" {
		t.Fatalf("unexpected user: %+v", payload.User)
	}
	if len(payload.LearningGoals) != 3 || payload.LearningGoals[0] != "Путешествия" || payload.LearningGoals[2] != "Ежедневно 30 мин" {
		t.Fatalf("unexpected learning_goals: %v", payload.LearningGoals)
	}
	if payload.Preferences.Difficulty != users.DifficultyAdaptive || payload.Preferences.LanguageVariant != users.LanguageVariantUS || !payload.Preferences.Notifications {
		t.Fatalf("unexpected preferences: %+v", payload.Preferences)
	}
}

func TestProfileHandlers_SettingsRoundTrip(t *testing.T) {
	svc := newDefaultStubService()
	router := newProfileTestRouter(svc, 42)

	// GET settings
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/api/me/settings", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", getRec.Code)
	}

	// Ensure GET returns exact 4 fields (Settings.jsx sends the whole object back on PATCH).
	var raw map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(raw) != 4 {
		t.Fatalf("GET /api/me/settings returned %d fields (%v), want exactly 4", len(raw), raw)
	}

	// PATCH settings
	patchBody := `{"daily_goal_minutes":60,"notifications":false,"difficulty":"hard","language_variant":"UK"}`
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/me/settings", strings.NewReader(patchBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)

	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200, body = %s", patchRec.Code, patchRec.Body.String())
	}
	var updated settingsResponse
	if err := json.Unmarshal(patchRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if updated.DailyGoalMinutes != 60 || updated.Notifications || updated.Difficulty != users.DifficultyHard || updated.LanguageVariant != users.LanguageVariantUK {
		t.Fatalf("unexpected updated settings: %+v", updated)
	}
}

func TestProfileHandlers_PreferencesRoundTrip(t *testing.T) {
	svc := newDefaultStubService()
	router := newProfileTestRouter(svc, 42)

	patchBody := `{"goals":["study","exams","study"],"weekly_goal_minutes":90}`
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/me/preferences", strings.NewReader(patchBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)

	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200, body = %s", patchRec.Code, patchRec.Body.String())
	}
	var updated preferencesResponse
	if err := json.Unmarshal(patchRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if updated.WeeklyGoalMinutes != 90 || len(updated.Goals) != 2 || updated.Goals[0] != users.GoalStudy || updated.Goals[1] != users.GoalExams {
		t.Fatalf("unexpected updated preferences: %+v", updated)
	}
}

func TestProfileHandlers_Errors(t *testing.T) {
	svc := newDefaultStubService()
	router := newProfileTestRouter(svc, 42)

	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"unknown field in settings", http.MethodPatch, "/api/me/settings", `{"extra":1}`, http.StatusBadRequest, "INVALID_JSON"},
		{"empty settings patch", http.MethodPatch, "/api/me/settings", `{}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"invalid daily goal", http.MethodPatch, "/api/me/settings", `{"daily_goal_minutes":25}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"unknown field in preferences", http.MethodPatch, "/api/me/preferences", `{"foo":"bar"}`, http.StatusBadRequest, "INVALID_JSON"},
		{"empty goals list", http.MethodPatch, "/api/me/preferences", `{"goals":[]}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
		{"invalid weekly goal", http.MethodPatch, "/api/me/preferences", `{"weekly_goal_minutes":10}`, http.StatusUnprocessableEntity, "INVALID_INPUT"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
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
				t.Fatalf("unmarshal error: %v", err)
			}
			if payload.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %q, want %q", payload.Error.Code, tc.wantCode)
			}
		})
	}
}

func TestProfileHandlers_DeletedUserReturns401(t *testing.T) {
	svc := newDefaultStubService()
	svc.err = profile.ErrUserNotFound
	router := newProfileTestRouter(svc, 42)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me/profile", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
