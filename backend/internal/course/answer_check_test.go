package course

import (
	"encoding/json"
	"errors"
	"testing"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
)

func exerciseOf(exerciseType models.ExerciseType, content, key string) topics.CourseExercise {
	return topics.CourseExercise{Type: exerciseType, Content: models.JSON(content), AnswerKey: models.JSON(key)}
}

func TestCheckAnswer(t *testing.T) {
	choice := exerciseOf(models.ExerciseGrammarTense,
		`{"format":"single_choice","options":[{"id":"c1","text":"a"},{"id":"c2","text":"b"},{"id":"c3","text":"c"},{"id":"c4","text":"d"}]}`,
		`{"correct_choice_id":"c1"}`)
	matching := exerciseOf(models.ExerciseVocabularyMatchingTranslation,
		`{"format":"matching","left_items":[{"id":"w1","text":"a"},{"id":"w2","text":"b"}],"right_items":[{"id":"r1","text":"x"},{"id":"r2","text":"y"}]}`,
		`{"pairs":[{"left_id":"w1","right_id":"r2"},{"left_id":"w2","right_id":"r1"}]}`)
	order := exerciseOf(models.ExerciseGrammarWordOrder,
		`{"format":"word_order","source_text":"s","target_language":"en","word_bank":[{"id":"t1","text":"I"},{"id":"t2","text":"go"},{"id":"t3","text":"home"}]}`,
		`{"token_ids":["t1","t2"]}`)

	tests := []struct {
		name     string
		exercise topics.CourseExercise
		response string
		correct  bool
		invalid  bool
	}{
		{"choice correct", choice, `{"format":"single_choice","choice_id":"c1"}`, true, false},
		{"choice wrong", choice, `{"format":"single_choice","choice_id":"c2"}`, false, false},
		{"choice unknown", choice, `{"format":"single_choice","choice_id":"zz"}`, false, true},
		{"choice empty", choice, `{"format":"single_choice"}`, false, true},
		{"format mismatch", choice, `{"format":"matching"}`, false, true},
		{"matching correct", matching, `{"format":"matching","pairs":[{"left_id":"w2","right_id":"r1"},{"left_id":"w1","right_id":"r2"}]}`, true, false},
		{"matching wrong", matching, `{"format":"matching","pairs":[{"left_id":"w1","right_id":"r1"},{"left_id":"w2","right_id":"r2"}]}`, false, false},
		{"matching incomplete", matching, `{"format":"matching","pairs":[{"left_id":"w1","right_id":"r2"}]}`, false, true},
		{"matching duplicate", matching, `{"format":"matching","pairs":[{"left_id":"w1","right_id":"r1"},{"left_id":"w2","right_id":"r1"}]}`, false, true},
		{"order correct", order, `{"format":"word_order","token_ids":["t1","t2"]}`, true, false},
		{"order wrong order", order, `{"format":"word_order","token_ids":["t2","t1"]}`, false, false},
		{"order extra word", order, `{"format":"word_order","token_ids":["t1","t2","t3"]}`, false, false},
		{"order repeated", order, `{"format":"word_order","token_ids":["t1","t1"]}`, false, true},
		{"order unknown", order, `{"format":"word_order","token_ids":["t1","t9"]}`, false, true},
		{"not an object", choice, `"text"`, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			correct, err := CheckAnswer(test.exercise, json.RawMessage(test.response))
			var validation *ValidationError
			if got := errors.As(err, &validation); got != test.invalid {
				t.Fatalf("validation error = %v (%v), want %v", got, err, test.invalid)
			}
			if correct != test.correct {
				t.Fatalf("correct = %v, want %v", correct, test.correct)
			}
		})
	}
}

func TestNextLevel(t *testing.T) {
	if nextLevel(models.LevelB1) != models.LevelB2 || nextLevel(models.LevelC2) != models.LevelC2 {
		t.Fatal("nextLevel returned an unexpected level")
	}
	if levelPosition(models.LevelA1) != 1 || levelPosition(models.LevelC2) != 6 {
		t.Fatal("levelPosition returned an unexpected position")
	}
}

func TestShuffleContentKeepsItemsAndHidesNothingElse(t *testing.T) {
	raw := models.JSON(`{"format":"single_choice","options":[{"id":"c1","text":"a"},{"id":"c2","text":"b"},{"id":"c3","text":"c"},{"id":"c4","text":"d"}]}`)
	var content choiceContent
	if err := json.Unmarshal(shuffleContent(models.ExerciseGrammarTense, raw), &content); err != nil {
		t.Fatal(err)
	}
	if content.Format != "single_choice" || len(content.Options) != 4 {
		t.Fatalf("unexpected content: %+v", content)
	}
}
