package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
	"lingoway/internal/profile"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const profileMaxBodyBytes = 1 << 14

type profileService interface {
	GetAccount(ctx context.Context, userID int64) (*profile.Account, error)
	GetProfile(ctx context.Context, userID int64) (*profile.Profile, error)
	GetSettings(ctx context.Context, userID int64) (profile.Settings, error)
	UpdateSettings(ctx context.Context, userID int64, patch profile.SettingsPatch) (profile.Settings, error)
	GetPreferences(ctx context.Context, userID int64) (profile.Preferences, error)
	UpdatePreferences(ctx context.Context, userID int64, patch profile.PreferencesPatch) (profile.Preferences, error)
}

type profileHTTPHandler struct {
	service profileService
}

// registerProfileRoutes подключает маршруты учётной записи, профиля, настроек
// и предпочтений текущего пользователя. Группа protected уже применяет Auth и ActiveUser.
func registerProfileRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := profileHTTPHandler{service: profile.NewService(database)}

	group := protected.Group("/me", privateNoStore())
	{
		group.GET("", handler.getMe)
		group.GET("/profile", handler.getProfile)
		group.GET("/settings", handler.getSettings)
		group.PATCH("/settings", handler.patchSettings)
		group.GET("/preferences", handler.getPreferences)
		group.PATCH("/preferences", handler.patchPreferences)
	}
}

// --- DTO ответов и запросов ---

type meResponse struct {
	ID        int64             `json:"id"`
	UserID    int64             `json:"user_id"`
	Email     string            `json:"email"`
	Name      string            `json:"name"`
	Role      users.UserRole    `json:"role"`
	IsBlocked bool              `json:"is_blocked"`
	Level     *models.CEFRLevel `json:"level"`
	CreatedAt time.Time         `json:"created_at"`
}

type profileUserResponse struct {
	ID        int64             `json:"id"`
	Email     string            `json:"email"`
	Name      string            `json:"name"`
	Role      users.UserRole    `json:"role"`
	IsBlocked bool              `json:"is_blocked"`
	Level     *models.CEFRLevel `json:"level"`
	CreatedAt time.Time         `json:"created_at"`
}

type profilePreferencesSummaryResponse struct {
	DailyGoalMinutes  int                      `json:"daily_goal_minutes"`
	WeeklyGoalMinutes int                      `json:"weekly_goal_minutes"`
	Notifications     bool                     `json:"notifications"`
	Difficulty        users.LearningDifficulty `json:"difficulty"`
	LanguageVariant   users.LanguageVariant    `json:"language_variant"`
}

type profileResponse struct {
	User          profileUserResponse               `json:"user"`
	Goals         []users.LearningGoal              `json:"goals"`
	LearningGoals []string                          `json:"learning_goals"`
	Preferences   profilePreferencesSummaryResponse `json:"preferences"`
}

type settingsResponse struct {
	DailyGoalMinutes int                      `json:"daily_goal_minutes"`
	Notifications    bool                     `json:"notifications"`
	Difficulty       users.LearningDifficulty `json:"difficulty"`
	LanguageVariant  users.LanguageVariant    `json:"language_variant"`
}

type preferencesResponse struct {
	Goals             []users.LearningGoal `json:"goals"`
	WeeklyGoalMinutes int                  `json:"weekly_goal_minutes"`
}

type settingsPatchRequest struct {
	DailyGoalMinutes *int    `json:"daily_goal_minutes"`
	Notifications    *bool   `json:"notifications"`
	Difficulty       *string `json:"difficulty"`
	LanguageVariant  *string `json:"language_variant"`
}

type preferencesPatchRequest struct {
	Goals             *[]string `json:"goals"`
	WeeklyGoalMinutes *int      `json:"weekly_goal_minutes"`
}

func newMeResponse(account profile.Account) meResponse {
	return meResponse{
		ID:        account.ID,
		UserID:    account.ID,
		Email:     account.Email,
		Name:      account.Name,
		Role:      account.Role,
		IsBlocked: account.IsBlocked,
		Level:     account.Level,
		CreatedAt: account.CreatedAt,
	}
}

func newProfileResponse(data profile.Profile) profileResponse {
	goals := data.Preferences.Goals
	if goals == nil {
		goals = []users.LearningGoal{}
	}
	learningGoals := data.LearningGoals
	if learningGoals == nil {
		learningGoals = []string{}
	}
	return profileResponse{
		User: profileUserResponse{
			ID:        data.Account.ID,
			Email:     data.Account.Email,
			Name:      data.Account.Name,
			Role:      data.Account.Role,
			IsBlocked: data.Account.IsBlocked,
			Level:     data.Account.Level,
			CreatedAt: data.Account.CreatedAt,
		},
		Goals:         goals,
		LearningGoals: learningGoals,
		Preferences: profilePreferencesSummaryResponse{
			DailyGoalMinutes:  data.Settings.DailyGoalMinutes,
			WeeklyGoalMinutes: data.Preferences.WeeklyGoalMinutes,
			Notifications:     data.Settings.Notifications,
			Difficulty:        data.Settings.Difficulty,
			LanguageVariant:   data.Settings.LanguageVariant,
		},
	}
}

func newSettingsResponse(settings profile.Settings) settingsResponse {
	return settingsResponse{
		DailyGoalMinutes: settings.DailyGoalMinutes,
		Notifications:    settings.Notifications,
		Difficulty:       settings.Difficulty,
		LanguageVariant:  settings.LanguageVariant,
	}
}

func newPreferencesResponse(preferences profile.Preferences) preferencesResponse {
	goals := preferences.Goals
	if goals == nil {
		goals = []users.LearningGoal{}
	}
	return preferencesResponse{
		Goals:             goals,
		WeeklyGoalMinutes: preferences.WeeklyGoalMinutes,
	}
}

// --- обработчики ---

func (h profileHTTPHandler) getMe(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	account, err := h.service.GetAccount(c.Request.Context(), userID)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newMeResponse(*account))
}

func (h profileHTTPHandler) getProfile(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	data, err := h.service.GetProfile(c.Request.Context(), userID)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newProfileResponse(*data))
}

func (h profileHTTPHandler) getSettings(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	settings, err := h.service.GetSettings(c.Request.Context(), userID)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newSettingsResponse(settings))
}

func (h profileHTTPHandler) patchSettings(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var request settingsPatchRequest
	if !decodeStrictJSON(c, &request, profileMaxBodyBytes) {
		return
	}
	patch, err := profile.NewSettingsPatch(
		request.DailyGoalMinutes,
		request.Notifications,
		request.Difficulty,
		request.LanguageVariant,
	)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	updated, err := h.service.UpdateSettings(c.Request.Context(), userID, patch)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newSettingsResponse(updated))
}

func (h profileHTTPHandler) getPreferences(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	preferences, err := h.service.GetPreferences(c.Request.Context(), userID)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPreferencesResponse(preferences))
}

func (h profileHTTPHandler) patchPreferences(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var request preferencesPatchRequest
	if !decodeStrictJSON(c, &request, profileMaxBodyBytes) {
		return
	}
	patch, err := profile.NewPreferencesPatch(request.Goals, request.WeeklyGoalMinutes)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	updated, err := h.service.UpdatePreferences(c.Request.Context(), userID, patch)
	if err != nil {
		writeProfileError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPreferencesResponse(updated))
}

func writeProfileError(c *gin.Context, err error) {
	var validation *profile.ValidationError
	switch {
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, profile.ErrUserNotFound):
		writeAPIError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не найден. Войдите заново.")
	default:
		log.Printf("profile: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
