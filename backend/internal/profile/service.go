// Package profile реализует чтение учётной записи, профиля, настроек обучения
// и предпочтений текущего пользователя. Формат HTTP задаёт пакет httpapi.
package profile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	DefaultDailyGoalMinutes  = 30
	DefaultWeeklyGoalMinutes = 30
	DefaultNotifications     = true
	DefaultDifficulty        = users.DifficultyAdaptive
	DefaultLanguageVariant   = users.LanguageVariantUS

	// maxGoalsInRequest защищает от чрезмерно длинных списков до проверки элементов.
	maxGoalsInRequest = 50
)

var (
	// ErrUserNotFound означает, что учётная запись не найдена (например, удалена во время запроса).
	ErrUserNotFound = errors.New("user not found")

	defaultGoals = []users.LearningGoal{users.GoalTravel, users.GoalWork}

	allowedGoalMinutes = map[int]bool{
		15: true,
		30: true,
		60: true,
		90: true,
	}

	allowedDifficulties = map[users.LearningDifficulty]bool{
		users.DifficultyAdaptive: true,
		users.DifficultyEasy:     true,
		users.DifficultyHard:     true,
	}

	allowedLanguageVariants = map[users.LanguageVariant]bool{
		users.LanguageVariantUS: true,
		users.LanguageVariantUK: true,
	}

	goalLabels = map[users.LearningGoal]string{
		users.GoalTravel:   "Путешествия",
		users.GoalWork:     "Работа",
		users.GoalStudy:    "Учёба",
		users.GoalEveryday: "Повседневное общение",
		users.GoalExams:    "Экзамены",
		users.GoalCulture:  "Культура",
	}
)

// ValidationError описывает ошибку проверки входных данных; Message безопасно показать клиенту.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(message string) error { return &ValidationError{Message: message} }

// Account содержит публичные данные учётной записи пользователя без password_hash.
type Account struct {
	ID        int64
	Email     string
	Name      string
	Role      users.UserRole
	IsBlocked bool
	Level     *models.CEFRLevel
	CreatedAt time.Time
}

// Settings хранит настройки обучения со страницы /settings.
type Settings struct {
	DailyGoalMinutes int
	Notifications    bool
	Difficulty       users.LearningDifficulty
	LanguageVariant  users.LanguageVariant
}

// Preferences хранит цели обучения и недельную нагрузку со страницы /topics.
type Preferences struct {
	Goals             []users.LearningGoal
	WeeklyGoalMinutes int
}

// Profile объединяет данные учётной записи, настройки, цели и их сводку для /profile.
type Profile struct {
	Account       Account
	Settings      Settings
	Preferences   Preferences
	LearningGoals []string
}

// SettingsPatch задаёт частичное обновление настроек; nil означает «не менять».
type SettingsPatch struct {
	DailyGoalMinutes *int
	Notifications    *bool
	Difficulty       *users.LearningDifficulty
	LanguageVariant  *users.LanguageVariant
}

// PreferencesPatch задаёт частичное обновление предпочтений; nil означает «не менять».
type PreferencesPatch struct {
	Goals             *[]users.LearningGoal
	WeeklyGoalMinutes *int
}

// DefaultSettings возвращает настройки обучения по умолчанию для пользователя без записи в user_profiles.
func DefaultSettings() Settings {
	return Settings{
		DailyGoalMinutes: DefaultDailyGoalMinutes,
		Notifications:    DefaultNotifications,
		Difficulty:       DefaultDifficulty,
		LanguageVariant:  DefaultLanguageVariant,
	}
}

// DefaultPreferences возвращает предпочтения обучения по умолчанию.
func DefaultPreferences() Preferences {
	return Preferences{
		Goals:             append([]users.LearningGoal(nil), defaultGoals...),
		WeeklyGoalMinutes: DefaultWeeklyGoalMinutes,
	}
}

// NewSettingsPatch проверяет поля PATCH /api/me/settings.
func NewSettingsPatch(dailyGoalMinutes *int, notifications *bool, difficulty *string, languageVariant *string) (SettingsPatch, error) {
	var patch SettingsPatch
	if dailyGoalMinutes == nil && notifications == nil && difficulty == nil && languageVariant == nil {
		return patch, invalid("Не переданы поля для обновления.")
	}
	if dailyGoalMinutes != nil {
		if !allowedGoalMinutes[*dailyGoalMinutes] {
			return patch, invalid("daily_goal_minutes: допустимы значения 15, 30, 60 или 90.")
		}
		value := *dailyGoalMinutes
		patch.DailyGoalMinutes = &value
	}
	if notifications != nil {
		value := *notifications
		patch.Notifications = &value
	}
	if difficulty != nil {
		value := users.LearningDifficulty(*difficulty)
		if !allowedDifficulties[value] {
			return patch, invalid("difficulty: допустимы adaptive, easy или hard.")
		}
		patch.Difficulty = &value
	}
	if languageVariant != nil {
		value := users.LanguageVariant(*languageVariant)
		if !allowedLanguageVariants[value] {
			return patch, invalid("language_variant: допустимы US или UK.")
		}
		patch.LanguageVariant = &value
	}
	return patch, nil
}

// NewPreferencesPatch проверяет поля PATCH /api/me/preferences.
// Повторяющиеся цели убираются с сохранением порядка первого вхождения.
func NewPreferencesPatch(goals *[]string, weeklyGoalMinutes *int) (PreferencesPatch, error) {
	var patch PreferencesPatch
	if goals == nil && weeklyGoalMinutes == nil {
		return patch, invalid("Не переданы поля для обновления.")
	}
	if goals != nil {
		normalized, err := normalizeGoals(*goals)
		if err != nil {
			return patch, err
		}
		patch.Goals = &normalized
	}
	if weeklyGoalMinutes != nil {
		if !allowedGoalMinutes[*weeklyGoalMinutes] {
			return patch, invalid("weekly_goal_minutes: допустимы значения 15, 30, 60 или 90.")
		}
		value := *weeklyGoalMinutes
		patch.WeeklyGoalMinutes = &value
	}
	return patch, nil
}

func normalizeGoals(raw []string) ([]users.LearningGoal, error) {
	if len(raw) == 0 {
		return nil, invalid("goals: выберите хотя бы одну цель из списка.")
	}
	if len(raw) > maxGoalsInRequest {
		return nil, invalid("goals: слишком много значений.")
	}
	seen := make(map[users.LearningGoal]bool, len(raw))
	ordered := make([]users.LearningGoal, 0, len(raw))
	for _, item := range raw {
		goal := users.LearningGoal(item)
		if _, ok := goalLabels[goal]; !ok {
			return nil, invalid("goals: недопустимая цель обучения.")
		}
		if seen[goal] {
			continue
		}
		seen[goal] = true
		ordered = append(ordered, goal)
	}
	return ordered, nil
}

// BuildLearningGoals формирует человекочитаемый список целей для экрана профиля
// из выбранных целей обучения и дневной цели.
func BuildLearningGoals(goals []users.LearningGoal, dailyGoalMinutes int) []string {
	result := make([]string, 0, len(goals)+1)
	for _, goal := range goals {
		if label, ok := goalLabels[goal]; ok {
			result = append(result, label)
		} else {
			result = append(result, string(goal))
		}
	}
	if dailyGoalMinutes > 0 {
		result = append(result, fmt.Sprintf("Ежедневно %d мин", dailyGoalMinutes))
	}
	return result
}

// accountColumns явно исключает password_hash: хэш не должен даже загружаться из БД.
const accountColumns = "id, email, name, role, is_blocked, level, created_at"

// Service выполняет операции чтения и обновления профиля пользователя.
type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// GetAccount возвращает публичные поля текущего пользователя или ErrUserNotFound.
func (s *Service) GetAccount(ctx context.Context, userID int64) (*Account, error) {
	var user users.User
	err := s.db.WithContext(ctx).Select(accountColumns).Where("id = ?", userID).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account: %w", err)
	}
	account := accountFromModel(user)
	return &account, nil
}

// GetProfile возвращает учётную запись, настройки, предпочтения и сводку целей пользователя.
func (s *Service) GetProfile(ctx context.Context, userID int64) (*Profile, error) {
	account, err := s.GetAccount(ctx, userID)
	if err != nil {
		return nil, err
	}
	settings, preferences, err := s.loadProfileData(ctx, s.db.WithContext(ctx), userID)
	if err != nil {
		return nil, err
	}
	return &Profile{
		Account:       *account,
		Settings:      settings,
		Preferences:   preferences,
		LearningGoals: BuildLearningGoals(preferences.Goals, settings.DailyGoalMinutes),
	}, nil
}

// GetSettings возвращает настройки обучения текущего пользователя.
func (s *Service) GetSettings(ctx context.Context, userID int64) (Settings, error) {
	if _, err := s.GetAccount(ctx, userID); err != nil {
		return Settings{}, err
	}
	settings, _, err := s.loadProfileData(ctx, s.db.WithContext(ctx), userID)
	return settings, err
}

// GetPreferences возвращает цели и недельную нагрузку текущего пользователя.
func (s *Service) GetPreferences(ctx context.Context, userID int64) (Preferences, error) {
	if _, err := s.GetAccount(ctx, userID); err != nil {
		return Preferences{}, err
	}
	_, preferences, err := s.loadProfileData(ctx, s.db.WithContext(ctx), userID)
	return preferences, err
}

// UpdateSettings применяет частичное обновление настроек в транзакции под блокировкой строки пользователя.
func (s *Service) UpdateSettings(ctx context.Context, userID int64, patch SettingsPatch) (Settings, error) {
	var updated Settings
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		settings, preferences, err := s.loadForUpdate(ctx, tx, userID)
		if err != nil {
			return err
		}
		if patch.DailyGoalMinutes != nil {
			settings.DailyGoalMinutes = *patch.DailyGoalMinutes
		}
		if patch.Notifications != nil {
			settings.Notifications = *patch.Notifications
		}
		if patch.Difficulty != nil {
			settings.Difficulty = *patch.Difficulty
		}
		if patch.LanguageVariant != nil {
			settings.LanguageVariant = *patch.LanguageVariant
		}
		if err := saveProfileRow(tx, userID, settings, preferences); err != nil {
			return err
		}
		updated = settings
		return nil
	})
	if err != nil {
		return Settings{}, err
	}
	return updated, nil
}

// UpdatePreferences применяет частичное обновление целей и недельной нагрузки в транзакции.
func (s *Service) UpdatePreferences(ctx context.Context, userID int64, patch PreferencesPatch) (Preferences, error) {
	var updated Preferences
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		settings, preferences, err := s.loadForUpdate(ctx, tx, userID)
		if err != nil {
			return err
		}
		if patch.Goals != nil {
			preferences.Goals = append([]users.LearningGoal(nil), (*patch.Goals)...)
		}
		if patch.WeeklyGoalMinutes != nil {
			preferences.WeeklyGoalMinutes = *patch.WeeklyGoalMinutes
		}
		if err := saveProfileRow(tx, userID, settings, preferences); err != nil {
			return err
		}
		updated = preferences
		return nil
	})
	if err != nil {
		return Preferences{}, err
	}
	return updated, nil
}

func (s *Service) loadForUpdate(ctx context.Context, tx *gorm.DB, userID int64) (Settings, Preferences, error) {
	var locked []int64
	if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).
		Table("users").Where("id = ?", userID).Pluck("id", &locked).Error; err != nil {
		return Settings{}, Preferences{}, fmt.Errorf("lock user: %w", err)
	}
	if len(locked) == 0 {
		return Settings{}, Preferences{}, ErrUserNotFound
	}
	return s.loadProfileData(ctx, tx, userID)
}

func (s *Service) loadProfileData(_ context.Context, db *gorm.DB, userID int64) (Settings, Preferences, error) {
	var row users.UserProfile
	err := db.Where("user_id = ?", userID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return DefaultSettings(), DefaultPreferences(), nil
	}
	if err != nil {
		return Settings{}, Preferences{}, fmt.Errorf("load user profile: %w", err)
	}
	return profileDataFromRow(row)
}

func profileDataFromRow(row users.UserProfile) (Settings, Preferences, error) {
	var goals []users.LearningGoal
	if err := json.Unmarshal(row.Goals, &goals); err != nil {
		return Settings{}, Preferences{}, fmt.Errorf("decode profile goals: %w", err)
	}
	if len(goals) == 0 {
		goals = append([]users.LearningGoal(nil), defaultGoals...)
	}
	settings := Settings{
		DailyGoalMinutes: row.DailyGoalMinutes,
		Notifications:    row.Notifications,
		Difficulty:       row.Difficulty,
		LanguageVariant:  row.LanguageVariant,
	}
	preferences := Preferences{
		Goals:             goals,
		WeeklyGoalMinutes: row.WeeklyGoalMinutes,
	}
	return settings, preferences, nil
}

func saveProfileRow(tx *gorm.DB, userID int64, settings Settings, preferences Preferences) error {
	encodedGoals, err := json.Marshal(preferences.Goals)
	if err != nil {
		return fmt.Errorf("encode profile goals: %w", err)
	}
	row := users.UserProfile{
		UserID:            userID,
		DailyGoalMinutes:  settings.DailyGoalMinutes,
		WeeklyGoalMinutes: preferences.WeeklyGoalMinutes,
		Notifications:     settings.Notifications,
		Difficulty:        settings.Difficulty,
		LanguageVariant:   settings.LanguageVariant,
		Goals:             models.JSON(encodedGoals),
		UpdatedAt:         time.Now().UTC(),
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"daily_goal_minutes",
			"weekly_goal_minutes",
			"notifications",
			"difficulty",
			"language_variant",
			"goals",
			"updated_at",
		}),
	}).Create(&row).Error; err != nil {
		return fmt.Errorf("save user profile: %w", err)
	}
	return nil
}

func accountFromModel(user users.User) Account {
	return Account{
		ID:        user.ID,
		Email:     user.Email,
		Name:      user.Name,
		Role:      user.Role,
		IsBlocked: user.IsBlocked,
		Level:     user.Level,
		CreatedAt: user.CreatedAt,
	}
}
