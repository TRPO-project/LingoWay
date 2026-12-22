package materials

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
)

func reviewExercises() []topics.Exercise {
	return []topics.Exercise{
		{ID: 1, Content: models.JSON(`{"format":"single_choice","options":[{"id":"a"},{"id":"b"},{"id":"c"},{"id":"d"}]}`),
			AnswerKey: models.JSON(`{"correct_choice_id":"a","distractor_types":{"b":"private"}}`), Explanation: "An explanation."},
		{ID: 2, Content: models.JSON(`{"format":"matching"}`),
			AnswerKey: models.JSON(`{"pairs":[{"left_id":"a","right_id":"1"},{"left_id":"b","right_id":"2"}]}`)},
		{ID: 3, Content: models.JSON(`{"format":"word_order","word_bank":[{"id":"1","text":"had"},{"id":"2","text":"had"},{"id":"3","text":"fun"}]}`),
			AnswerKey: models.JSON(`{"token_ids":["1","2","3"]}`)},
		{ID: 4, Content: models.JSON(`{"format":"free_text","context":"Read."}`),
			AnswerKey: models.JSON(`{"rubric":{"criteria":["Reading"]}}`)},
	}
}

func TestReviewAnswersInModuleOrder(t *testing.T) {
	choice, text := "a", "An open answer."
	reviews, err := reviewModuleAnswers(reviewExercises(), []ModuleAnswer{
		{ExerciseID: 4, Text: &text},
		{ExerciseID: 3, TokenIDs: []string{"2", "1", "3"}},
		{ExerciseID: 2, Pairs: []AnswerPair{{"b", "2"}, {"a", "1"}}},
		{ExerciseID: 1, ChoiceID: &choice},
	})
	if err != nil || len(reviews) != 4 {
		t.Fatalf("got %d reviews, %v", len(reviews), err)
	}
	for i, status := range []string{"correct", "correct", "correct", "self_review"} {
		if got := reviews[i]; got.ExerciseID != int64(i+1) || got.Status != status {
			t.Errorf("exercise %d: %+v", i+1, got)
		}
	}
	raw, err := json.Marshal(reviews)
	if err != nil || strings.Contains(string(raw), "private") || reviews[0].Explanation == "" || reviews[3].AnswerKey.Rubric == nil {
		t.Errorf("unexpected review fields: %s (%v)", raw, err)
	}
}

func TestReviewWrongAndSkippedAnswers(t *testing.T) {
	choice, text := "b", " \n "
	reviews, err := reviewModuleAnswers(reviewExercises(), []ModuleAnswer{
		{ExerciseID: 1, ChoiceID: &choice},
		{ExerciseID: 2, Pairs: []AnswerPair{{"a", "1"}}},
		{ExerciseID: 3, TokenIDs: []string{"3", "2", "1"}},
		{ExerciseID: 4, Text: &text},
	})
	if err != nil || len(reviews) != 4 {
		t.Fatalf("got %d reviews, %v", len(reviews), err)
	}
	for i, status := range []string{"incorrect", "incorrect", "incorrect", "skipped"} {
		if reviews[i].Status != status {
			t.Errorf("exercise %d: got %s", i+1, reviews[i].Status)
		}
	}
	reviews, err = reviewModuleAnswers(reviewExercises(), []ModuleAnswer{})
	if err != nil || len(reviews) != 4 {
		t.Fatalf("empty submission: %d reviews, %v", len(reviews), err)
	}
	for _, review := range reviews {
		if review.Status != "skipped" {
			t.Errorf("unanswered: got %s", review.Status)
		}
	}
}

func TestRejectInvalidAnswersAsOneAttempt(t *testing.T) {
	badChoice, longText := "missing", strings.Repeat("я", 10001)
	for name, answers := range map[string][]ModuleAnswer{
		"unknown":           {{ExerciseID: 9}},
		"duplicate":         {{ExerciseID: 1}, {ExerciseID: 1}},
		"wrong format":      {{ExerciseID: 1, Pairs: []AnswerPair{}}},
		"unexpected choice": {{ExerciseID: 1, ChoiceID: &badChoice}},
		"duplicate right":   {{ExerciseID: 2, Pairs: []AnswerPair{{"a", "1"}, {"b", "1"}}}},
		"duplicate left":    {{ExerciseID: 2, Pairs: []AnswerPair{{"a", "1"}, {"a", "2"}}}},
		"unknown token":     {{ExerciseID: 3, TokenIDs: []string{"1", "4"}}},
		"duplicate token":   {{ExerciseID: 3, TokenIDs: []string{"1", "1", "3"}}},
		"long text":         {{ExerciseID: 4, Text: &longText}},
	} {
		t.Run(name, func(t *testing.T) {
			reviews, err := reviewModuleAnswers(reviewExercises(), answers)
			if reviews != nil || !errors.Is(err, ErrInvalidModuleAnswers) {
				t.Fatalf("got %d reviews, %v", len(reviews), err)
			}
		})
	}
}
