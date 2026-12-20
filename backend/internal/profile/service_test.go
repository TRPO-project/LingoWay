package profile

import (
	"errors"
	"slices"
	"testing"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
)

func intPtr(v int) *int          { return &v }
func boolPtr(v bool) *bool       { return &v }
func strPtr(v string) *string    { return &v }
func slicePtr(v []string) *[]string { return &v }

func TestNewSettingsPatch(t *testing.T) {
	tests := []struct {
		name            string
		daily           *int
		notifications   *bool
		difficulty      *string
		languageVariant *string
		wantErr         bool
	}{
		{"empty body", nil, nil, nil, nil, true},
		{"valid daily goal 15", intPtr(15), nil, nil, nil, false},
		{"valid daily goal 90", intPtr(90), nil, nil, nil, false},
		{"invalid daily goal", intPtr(45), nil, nil, nil, true},
		{"negative daily goal", intPtr(-15), nil, nil, nil, true},
		{"valid notifications false", nil, boolPtr(false), nil, nil, false},
		{"valid difficulty adaptive", nil, nil, strPtr("adaptive"), nil, false},
		{"valid difficulty hard", nil, nil, strPtr("hard"), nil, false},
		{"invalid difficulty", nil, nil, strPtr("expert"), nil, true},
		{"valid language US", nil, nil, nil, strPtr("US"), false},
		{"valid language UK", nil, nil, nil, strPtr("UK"), false},
		{"invalid language lowercase", nil, nil, nil, strPtr("us"), true},
		{"all fields valid", intPtr(60), boolPtr(true), strPtr("easy"), strPtr("UK"), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			patch, err := NewSettingsPatch(tc.daily, tc.notifications, tc.difficulty, tc.languageVariant)
			if tc.wantErr {
				var validationErr *ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("err = %v, want *ValidationError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.daily != nil && (patch.DailyGoalMinutes == nil || *patch.DailyGoalMinutes != *tc.daily) {
				t.Fatalf("daily_goal_minutes = %v, want %d", patch.DailyGoalMinutes, *tc.daily)
			}
			if tc.notifications != nil && (patch.Notifications == nil || *patch.Notifications != *tc.notifications) {
				t.Fatalf("notifications = %v, want %v", patch.Notifications, *tc.notifications)
			}
			if tc.difficulty != nil && (patch.Difficulty == nil || string(*patch.Difficulty) != *tc.difficulty) {
				t.Fatalf("difficulty = %v, want %s", patch.Difficulty, *tc.difficulty)
			}
			if tc.languageVariant != nil && (patch.LanguageVariant == nil || string(*patch.LanguageVariant) != *tc.languageVariant) {
				t.Fatalf("language_variant = %v, want %s", patch.LanguageVariant, *tc.languageVariant)
			}
		})
	}
}

func TestNewPreferencesPatch(t *testing.T) {
	tooMany := make([]string, maxGoalsInRequest+1)
	for i := range tooMany {
		tooMany[i] = "travel"
	}

	tests := []struct {
		name      string
		goals     *[]string
		weekly    *int
		wantGoals []users.LearningGoal
		wantErr   bool
	}{
		{"empty body", nil, nil, nil, true},
		{"empty goals list", slicePtr([]string{}), nil, nil, true},
		{"unknown goal", slicePtr([]string{"travel", "space"}), nil, nil, true},
		{"too many goals in request", slicePtr(tooMany), nil, nil, true},
		{"invalid weekly goal", nil, intPtr(45), nil, true},
		{"valid weekly goal only", nil, intPtr(60), nil, false},
		{
			"deduplicates preserving order",
			slicePtr([]string{"exams", "work", "exams", "culture", "work"}),
			intPtr(90),
			[]users.LearningGoal{users.GoalExams, users.GoalWork, users.GoalCulture},
			false,
		},
		{
			"all allowed goals",
			slicePtr([]string{"travel", "work", "study", "everyday", "exams", "culture"}),
			nil,
			[]users.LearningGoal{
				users.GoalTravel, users.GoalWork, users.GoalStudy,
				users.GoalEveryday, users.GoalExams, users.GoalCulture,
			},
			false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			patch, err := NewPreferencesPatch(tc.goals, tc.weekly)
			if tc.wantErr {
				var validationErr *ValidationError
				if !errors.As(err, &validationErr) {
					t.Fatalf("err = %v, want *ValidationError", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantGoals != nil {
				if patch.Goals == nil || !slices.Equal(*patch.Goals, tc.wantGoals) {
					t.Fatalf("goals = %v, want %v", patch.Goals, tc.wantGoals)
				}
			}
			if tc.weekly != nil && (patch.WeeklyGoalMinutes == nil || *patch.WeeklyGoalMinutes != *tc.weekly) {
				t.Fatalf("weekly_goal_minutes = %v, want %d", patch.WeeklyGoalMinutes, *tc.weekly)
			}
		})
	}
}

func TestBuildLearningGoals(t *testing.T) {
	got := BuildLearningGoals([]users.LearningGoal{users.GoalTravel, users.GoalStudy}, 60)
	want := []string{"Путешествия", "Учёба", "Ежедневно 60 мин"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestProfileDataFromRow(t *testing.T) {
	row := users.UserProfile{
		UserID:            10,
		DailyGoalMinutes:  60,
		WeeklyGoalMinutes: 90,
		Notifications:     false,
		Difficulty:        users.DifficultyHard,
		LanguageVariant:   users.LanguageVariantUK,
		Goals:             models.JSON(`["work","exams"]`),
	}
	settings, preferences, err := profileDataFromRow(row)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if settings.DailyGoalMinutes != 60 || settings.Notifications || settings.Difficulty != users.DifficultyHard || settings.LanguageVariant != users.LanguageVariantUK {
		t.Fatalf("unexpected settings: %+v", settings)
	}
	wantGoals := []users.LearningGoal{users.GoalWork, users.GoalExams}
	if preferences.WeeklyGoalMinutes != 90 || !slices.Equal(preferences.Goals, wantGoals) {
		t.Fatalf("unexpected preferences: %+v", preferences)
	}
}
