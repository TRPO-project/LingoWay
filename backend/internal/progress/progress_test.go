package progress

import (
	"math"
	"testing"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
)

func TestComputeMemoryState(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("freshly learned word has full retention", func(t *testing.T) {
		state := ComputeMemoryState(1, InitialStabilityDays, now, now)
		if state.Retention != 1.0 || state.ForgettingCoefficient != 0.0 || state.NeedsReview {
			t.Fatalf("unexpected state: %+v", state)
		}
	})

	t.Run("word decays exponentially over time", func(t *testing.T) {
		threeDaysAgo := now.Add(-72 * time.Hour)
		state := ComputeMemoryState(1, 3.0, threeDaysAgo, now)
		wantRetention := math.Exp(-1.0)
		if math.Abs(state.Retention-wantRetention) > 1e-6 {
			t.Fatalf("retention = %v, want %v", state.Retention, wantRetention)
		}
		if math.Abs(state.ForgettingCoefficient-(1-wantRetention)) > 1e-6 {
			t.Fatalf("forgetting = %v, want %v", state.ForgettingCoefficient, 1-wantRetention)
		}
		if !state.NeedsReview {
			t.Fatalf("expected NeedsReview=true when retention %.3f < %.3f", state.Retention, ReviewThreshold)
		}
	})

	t.Run("unlearned word (repetitions=0) contributes zero and needs review", func(t *testing.T) {
		state := ComputeMemoryState(0, MinStabilityDays, now, now)
		if state.Retention != 0 || state.ForgettingCoefficient != 1 || !state.NeedsReview {
			t.Fatalf("unexpected state: %+v", state)
		}
	})
}

func TestApplyReview(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	state := NewReviewState(true, now)
	if state.Repetitions != 1 || state.CorrectCount != 1 || state.StabilityDays != InitialStabilityDays {
		t.Fatalf("unexpected initial correct state: %+v", state)
	}

	// Second correct answer doubles stability: 3 -> 6
	state = ApplyReview(state, true, now.Add(24*time.Hour))
	if state.Repetitions != 2 || state.CorrectCount != 2 || state.StabilityDays != 6.0 {
		t.Fatalf("unexpected second correct state: %+v", state)
	}

	// Wrong answer resets repetitions to 0 and halves stability: 6 -> 3
	state = ApplyReview(state, false, now.Add(48*time.Hour))
	if state.Repetitions != 0 || state.WrongCount != 1 || state.StabilityDays != 3.0 {
		t.Fatalf("unexpected wrong review state: %+v", state)
	}

	// Repeated errors clamp stability at MinStabilityDays
	for i := 0; i < 10; i++ {
		state = ApplyReview(state, false, now.Add(72*time.Hour))
	}
	if state.StabilityDays != MinStabilityDays {
		t.Fatalf("stability = %v, want %v", state.StabilityDays, MinStabilityDays)
	}

	// Recovering with correct review restores at least InitialStabilityDays
	state = ApplyReview(state, true, now.Add(96*time.Hour))
	if state.Repetitions != 1 || state.StabilityDays != InitialStabilityDays {
		t.Fatalf("unexpected recovered state: %+v", state)
	}
}

func TestCalculateLevelProgress(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	words := []users.UserDictionaryWord{
		// A1: 1 fresh word (R = 1.0), 1 decayed word (t = 3d, S = 3d -> R = e^-1 ≈ 0.3679, needs review)
		{Level: models.LevelA1, Repetitions: 1, StabilityDays: 3.0, LastReviewedAt: now},
		{Level: models.LevelA1, Repetitions: 1, StabilityDays: 3.0, LastReviewedAt: now.Add(-72 * time.Hour)},
		// B1: 1 wrong/unlearned word (R = 0.0, needs review)
		{Level: models.LevelB1, Repetitions: 0, StabilityDays: 0.5, LastReviewedAt: now},
		// C2 word maps into C1 -> C2 transition
		{Level: models.LevelC2, Repetitions: 2, StabilityDays: 6.0, LastReviewedAt: now},
	}

	report := CalculateLevelProgress(words, now)
	if len(report.Levels) != 5 {
		t.Fatalf("len(Levels) = %d, want 5", len(report.Levels))
	}

	a1 := report.Levels[0]
	if a1.FromLevel != models.LevelA1 || a1.ToLevel != models.LevelA2 || a1.TargetWords != 500 {
		t.Fatalf("unexpected A1 transition metadata: %+v", a1)
	}
	wantA1Eff := round2(1.0 + math.Exp(-1.0))
	if a1.WordsTotal != 2 || a1.EffectiveWords != wantA1Eff || a1.WordsDueForReview != 1 {
		t.Fatalf("unexpected A1 progress: %+v (want eff=%v)", a1, wantA1Eff)
	}
	if a1.ProgressPercent != round2((1.0+math.Exp(-1.0))/500.0*100.0) {
		t.Fatalf("unexpected A1 percent: %v", a1.ProgressPercent)
	}

	b1 := report.Levels[2]
	if b1.WordsTotal != 1 || b1.EffectiveWords != 0 || b1.WordsDueForReview != 1 || b1.ForgettingCoefficient != 1 {
		t.Fatalf("unexpected B1 progress: %+v", b1)
	}

	c1 := report.Levels[4]
	if c1.FromLevel != models.LevelC1 || c1.ToLevel != models.LevelC2 || c1.TargetWords != 2500 {
		t.Fatalf("unexpected C1-C2 metadata: %+v", c1)
	}
	if c1.WordsTotal != 1 || c1.EffectiveWords != 1.0 || c1.WordsDueForReview != 0 {
		t.Fatalf("unexpected C1-C2 progress: %+v", c1)
	}

	if report.Summary.TotalWords != 4 || report.Summary.WordsDueForReview != 2 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
}

func TestExtractWordsFromExercise(t *testing.T) {
	t.Run("vocabulary_gap extracts correct option", func(t *testing.T) {
		content := models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"Algorithm"},{"id":"c2","text":"apple"}]}`)
		key := models.JSON(`{"correct_choice_id":"c1"}`)
		words, err := ExtractWordsFromExercise(models.ExerciseVocabularyGap, content, key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(words) != 1 || words[0].Word != "Algorithm" || words[0].NormalizedWord != "algorithm" {
			t.Fatalf("got %+v", words)
		}
	})

	t.Run("vocabulary_matching_translation extracts pairs with translations", func(t *testing.T) {
		content := models.JSON(`{
			"format":"matching",
			"left_items":[{"id":"w1","text":"algorithm"},{"id":"w2","text":"database"}],
			"right_items":[{"id":"r1","text":"база данных"},{"id":"r2","text":"алгоритм"}]
		}`)
		key := models.JSON(`{"pairs":[{"left_id":"w1","right_id":"r2"},{"left_id":"w2","right_id":"r1"}]}`)
		words, err := ExtractWordsFromExercise(models.ExerciseVocabularyMatchingTranslation, content, key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(words) != 2 {
			t.Fatalf("got %d words, want 2", len(words))
		}
		if words[0].Word != "algorithm" || words[0].Translation == nil || *words[0].Translation != "алгоритм" {
			t.Fatalf("unexpected first word: %+v", words[0])
		}
		if words[1].Word != "database" || words[1].Translation == nil || *words[1].Translation != "база данных" {
			t.Fatalf("unexpected second word: %+v", words[1])
		}
	})

	t.Run("vocabulary_matching_definition extracts pairs with definitions", func(t *testing.T) {
		content := models.JSON(`{
			"format":"matching",
			"left_items":[{"id":"w1","text":"variable"}],
			"right_items":[{"id":"r1","text":"a value that can change"}]
		}`)
		key := models.JSON(`{"pairs":[{"left_id":"w1","right_id":"r1"}]}`)
		words, err := ExtractWordsFromExercise(models.ExerciseVocabularyMatchingDefinition, content, key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(words) != 1 || words[0].Definition == nil || *words[0].Definition != "a value that can change" {
			t.Fatalf("unexpected word: %+v", words)
		}
	})

	t.Run("reasoning_question extracts vocabulary hints", func(t *testing.T) {
		content := models.JSON(`{"format":"free_text","context":"...","vocabulary":["algorithm","steps","Algorithm"]}`)
		words, err := ExtractWordsFromExercise(models.ExerciseReasoningQuestion, content, models.JSON(`{}`))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(words) != 2 || words[0].NormalizedWord != "algorithm" || words[1].NormalizedWord != "steps" {
			t.Fatalf("unexpected words: %+v", words)
		}
	})

	t.Run("grammar exercise extracts nothing", func(t *testing.T) {
		words, err := ExtractWordsFromExercise(models.ExerciseGrammarTense, models.JSON(`{}`), models.JSON(`{}`))
		if err != nil || len(words) != 0 {
			t.Fatalf("got %+v, err=%v; want empty", words, err)
		}
	})
}

func TestWordInputNormalize(t *testing.T) {
	str := func(v string) *string { return &v }
	id := func(v int64) *int64 { return &v }

	tests := []struct {
		name    string
		input   WordInput
		wantErr bool
	}{
		{
			name: "valid word with whitespace collapsed",
			input: WordInput{
				Word:        "  machine   learning ",
				Translation: str(" машинное обучение "),
				Level:       models.LevelB2,
				TopicID:     id(1),
				IsCorrect:   true,
			},
		},
		{
			name:    "empty word rejected",
			input:   WordInput{Word: "   ", Level: models.LevelA1},
			wantErr: true,
		},
		{
			name:    "nul byte rejected",
			input:   WordInput{Word: "alg\x00orithm", Level: models.LevelA1},
			wantErr: true,
		},
		{
			name:    "invalid level rejected",
			input:   WordInput{Word: "algorithm", Level: "D1"},
			wantErr: true,
		},
		{
			name:    "non-positive topic id rejected",
			input:   WordInput{Word: "algorithm", Level: models.LevelA1, TopicID: id(0)},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.input
			err := in.Normalize()
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				if in.Word != "machine learning" || in.NormalizedWord != "machine learning" {
					t.Fatalf("normalized word = %q / %q", in.Word, in.NormalizedWord)
				}
				if in.Translation == nil || *in.Translation != "машинное обучение" {
					t.Fatalf("unexpected translation: %v", in.Translation)
				}
			}
		})
	}
}
