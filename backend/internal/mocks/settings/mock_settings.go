package settings

import "sync"

// Values хранит настройки обучения пользователя в памяти мока.
type Values struct {
	DailyGoalMinutes int    `json:"daily_goal_minutes"`
	Notifications    bool   `json:"notifications"`
	Difficulty       string `json:"difficulty"`
	LanguageVariant  string `json:"language_variant"`
}

var (
	allowedDailyGoals = map[int]bool{15: true, 30: true, 60: true, 90: true}
	allowedDifficulty = map[string]bool{"adaptive": true, "easy": true, "hard": true}
	allowedVariants   = map[string]bool{"US": true, "UK": true}
	defaultValues     = Values{
		DailyGoalMinutes: 30,
		Notifications:    true,
		Difficulty:       "adaptive",
		LanguageVariant:  "US",
	}
)

var settingsState = struct {
	sync.Mutex
	byUser map[int64]Values
}{
	byUser: map[int64]Values{},
}

// ForUser возвращает настройки пользователя. Значения сбрасываются при перезапуске.
func ForUser(userID int64) Values {
	settingsState.Lock()
	defer settingsState.Unlock()
	values, ok := settingsState.byUser[userID]
	if !ok {
		values = defaultValues
	}
	return values
}

func updateForUser(userID int64, update func(*Values) string) (Values, string) {
	settingsState.Lock()
	defer settingsState.Unlock()
	values, ok := settingsState.byUser[userID]
	if !ok {
		values = defaultValues
	}
	if message := update(&values); message != "" {
		return Values{}, message
	}
	settingsState.byUser[userID] = values
	return values, ""
}
