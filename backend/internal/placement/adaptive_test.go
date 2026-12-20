package placement

import (
	"testing"

	"lingoway/internal/models"
)

func TestAdaptiveConvergenceAcrossCEFRLevels(t *testing.T) {
	profiles := []struct {
		name     string
		maxLevel int // student answers correctly when LevelIndex(q) <= maxLevel; -1 means misses everything
		want     models.CEFRLevel
	}{
		{"misses all questions", -1, models.LevelA1},
		{"true A1 student", 0, models.LevelA1},
		{"true A2 student", 1, models.LevelA2},
		{"true B1 student", 2, models.LevelB1},
		{"true B2 student", 3, models.LevelB2},
		{"true C1 student", 4, models.LevelC1},
		{"true C2 student (all correct)", 5, models.LevelC2},
	}

	for _, tc := range profiles {
		t.Run(tc.name, func(t *testing.T) {
			ability := InitialAbility
			for step := 1; step <= DefaultTotalQuestions; step++ {
				qLevel := TargetLevelForAbility(ability)
				isCorrect := LevelIndex(qLevel) <= tc.maxLevel
				ability = NextAbility(ability, qLevel, step, isCorrect)
			}
			got := FinalLevelForAbility(ability)
			if got != tc.want {
				t.Fatalf("final level = %s (ability=%.3f), want %s", got, ability, tc.want)
			}
		})
	}
}

func TestDetermineLevelFromAnswers(t *testing.T) {
	t.Run("single A1 module 0/3 -> A1", func(t *testing.T) {
		got := DetermineLevelFromAnswers([]ScoredAnswer{
			{Level: models.LevelA1, IsCorrect: false},
			{Level: models.LevelA1, IsCorrect: false},
			{Level: models.LevelA1, IsCorrect: false},
		})
		if got != models.LevelA1 {
			t.Fatalf("got %s, want A1", got)
		}
	})

	t.Run("single A1 module 2/3 -> A2", func(t *testing.T) {
		got := DetermineLevelFromAnswers([]ScoredAnswer{
			{Level: models.LevelA1, IsCorrect: true},
			{Level: models.LevelA1, IsCorrect: true},
			{Level: models.LevelA1, IsCorrect: false},
		})
		if got != models.LevelA2 {
			t.Fatalf("got %s, want A2", got)
		}
	})

	t.Run("single A1 module 3/3 -> B1", func(t *testing.T) {
		got := DetermineLevelFromAnswers([]ScoredAnswer{
			{Level: models.LevelA1, IsCorrect: true},
			{Level: models.LevelA1, IsCorrect: true},
			{Level: models.LevelA1, IsCorrect: true},
		})
		if got != models.LevelB1 {
			t.Fatalf("got %s, want B1", got)
		}
	})

	t.Run("multi-level all correct -> C2", func(t *testing.T) {
		items := []ScoredAnswer{
			{Level: models.LevelB1, IsCorrect: true},
			{Level: models.LevelB2, IsCorrect: true},
			{Level: models.LevelC1, IsCorrect: true},
			{Level: models.LevelC1, IsCorrect: true},
			{Level: models.LevelC2, IsCorrect: true},
			{Level: models.LevelC2, IsCorrect: true},
			{Level: models.LevelC2, IsCorrect: true},
		}
		if got := DetermineLevelFromAnswers(items); got != models.LevelC2 {
			t.Fatalf("got %s, want C2", got)
		}
	})
}

func TestCheckSingleChoiceAnswer(t *testing.T) {
	content := models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"am"},{"id":"c2","text":"is"}]}`)
	key := models.JSON(`{"correct_choice_id":"c1"}`)

	ok, err := CheckSingleChoiceAnswer(content, key, SingleChoiceResponse{Format: "single_choice", ChoiceID: "c1"})
	if err != nil || !ok {
		t.Fatalf("expected correct=true, got ok=%v err=%v", ok, err)
	}

	ok, err = CheckSingleChoiceAnswer(content, key, SingleChoiceResponse{Format: "single_choice", ChoiceID: "c2"})
	if err != nil || ok {
		t.Fatalf("expected correct=false, got ok=%v err=%v", ok, err)
	}

	if _, err := CheckSingleChoiceAnswer(content, key, SingleChoiceResponse{Format: "single_choice", ChoiceID: "c9"}); err == nil {
		t.Fatalf("expected error for unknown choice_id")
	}

	if _, err := CheckSingleChoiceAnswer(content, key, SingleChoiceResponse{Format: "matching", ChoiceID: "c1"}); err == nil {
		t.Fatalf("expected error for wrong format")
	}
}
