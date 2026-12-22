package dashboard

import (
	"slices"
	"testing"
	"time"

	"lingoway/internal/models"
)

func TestCalculateStreak(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC) // Sunday

	t.Run("no activity -> 0 days", func(t *testing.T) {
		got := CalculateStreak(nil, now)
		if got.Days != 0 || got.Today != 0 {
			t.Fatalf("got %+v, want {0 0}", got)
		}
	})

	t.Run("active today and 2 previous days -> 3 days, today=1", func(t *testing.T) {
		timestamps := []time.Time{
			now.Add(-1 * time.Hour),
			now.Add(-2 * time.Hour),
			now.AddDate(0, 0, -1),
			now.AddDate(0, 0, -2),
			now.AddDate(0, 0, -5), // gap breaks streak
		}
		got := CalculateStreak(timestamps, now)
		if got.Days != 3 || got.Today != 1 {
			t.Fatalf("got %+v, want {3 1}", got)
		}
	})

	t.Run("active yesterday preserves streak with today=0", func(t *testing.T) {
		timestamps := []time.Time{
			now.AddDate(0, 0, -1),
			now.AddDate(0, 0, -2),
		}
		got := CalculateStreak(timestamps, now)
		if got.Days != 2 || got.Today != 0 {
			t.Fatalf("got %+v, want {2 0}", got)
		}
	})

	t.Run("last activity 2 days ago breaks streak", func(t *testing.T) {
		timestamps := []time.Time{now.AddDate(0, 0, -2)}
		got := CalculateStreak(timestamps, now)
		if got.Days != 0 || got.Today != 0 {
			t.Fatalf("got %+v, want {0 0}", got)
		}
	})
}

func TestEstimateMinutes(t *testing.T) {
	base := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	if got := EstimateMinutes(nil); got != 0 {
		t.Fatalf("empty = %d, want 0", got)
	}
	// Single event -> 2 min
	if got := EstimateMinutes([]time.Time{base}); got != 2 {
		t.Fatalf("single = %d, want 2", got)
	}
	// Session 1: 10:00 -> 10:04 -> 10:08 (2 + 8 = 10 min), Session 2: 11:00 (2 min) -> total 12 min
	events := []time.Time{
		base.Add(60 * time.Minute),
		base.Add(4 * time.Minute),
		base,
		base.Add(8 * time.Minute),
	}
	if got := EstimateMinutes(events); got != 12 {
		t.Fatalf("two sessions = %d, want 12", got)
	}
}

func TestCalculateWeeklyProgress(t *testing.T) {
	wednesday := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC) // day 3/7 -> expected ~42%

	t.Run("ahead when goal met", func(t *testing.T) {
		got := CalculateWeeklyProgress(35, 30, wednesday)
		if got.Percent != 100 || got.Status != "ahead" {
			t.Fatalf("got %+v, want 100 ahead", got)
		}
	})

	t.Run("on_track near expected pace", func(t *testing.T) {
		got := CalculateWeeklyProgress(12, 30, wednesday) // 40% vs 42%
		if got.Percent != 40 || got.Status != "on_track" {
			t.Fatalf("got %+v, want 40 on_track", got)
		}
	})

	t.Run("behind when far below pace", func(t *testing.T) {
		got := CalculateWeeklyProgress(3, 30, wednesday) // 10% vs 42%
		if got.Percent != 10 || got.Status != "behind" {
			t.Fatalf("got %+v, want 10 behind", got)
		}
	})
}

func TestStartOfISOWeek(t *testing.T) {
	sunday := time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC)
	got := StartOfISOWeek(sunday)
	want := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSkillsFromExerciseTypes(t *testing.T) {
	got := SkillsFromExerciseTypes([]models.ExerciseType{
		models.ExerciseGrammarTense,
		models.ExerciseVocabularyGap,
		models.ExerciseGrammarBrackets,
	})
	want := []string{"Лексика", "Грамматика"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBuildTodayActions(t *testing.T) {
	for _, action := range BuildTodayActions(TodayActionsInput{DailyTaskCompleted: true}) {
		if action.ID == "choose-topics" && action.Href != "/profile" {
			t.Fatalf("topic selection is in the profile: %+v", action)
		}
	}
	actions := BuildTodayActions(TodayActionsInput{
		ContinueLearning:   &ContinueLearning{LessonID: 12, Title: "Past Simple"},
		DailyTaskCompleted: false,
		DueWordsCount:      5,
		MinutesToday:       10,
		DailyGoalMinutes:   30,
		HasTopics:          false,
	})
	if len(actions) != 3 {
		t.Fatalf("len(actions) = %d, want 3: %+v", len(actions), actions)
	}
	if actions[0].ID != "daily-task" || actions[0].Href != "/daily-task" || actions[1].Href != "/lessons/12" || actions[2].Title != "Повторить 5 слов" {
		t.Fatalf("unexpected actions: %+v", actions)
	}
}
