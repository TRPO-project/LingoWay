package daily

import (
	"encoding/json"
	"testing"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
)

func strPtr(s string) *string { return &s }

func TestSelectForgettingWords(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	words := []users.UserDictionaryWord{
		// Freshly reviewed (forgetting = 0) -> excluded
		{ID: 1, Word: "fresh", Level: models.LevelA1, Repetitions: 2, StabilityDays: 6, LastReviewedAt: now},
		// Starting to fade (1.5 days / S=3 -> R=0.606, forgetting=0.394 >= 0.25) -> included (2nd)
		{ID: 2, Word: "fading", Level: models.LevelB1, Repetitions: 1, StabilityDays: 3, LastReviewedAt: now.Add(-36 * time.Hour)},
		// Overdue (5 days / S=3 -> R=0.189, forgetting=0.811) -> included (2nd after unlearned)
		{ID: 3, Word: "overdue", Level: models.LevelB2, Repetitions: 1, StabilityDays: 3, LastReviewedAt: now.Add(-120 * time.Hour)},
		// Unlearned/failed (repetitions=0 -> forgetting=1.0) -> included (1st!)
		{ID: 4, Word: "failed", Level: models.LevelA2, Repetitions: 0, StabilityDays: 0.5, LastReviewedAt: now},
	}

	got := SelectForgettingWords(words, 5, now)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(got), got)
	}
	if got[0].ID != 4 || got[1].ID != 3 || got[2].ID != 2 {
		t.Fatalf("unexpected priority order: %d, %d, %d (want 4, 3, 2)", got[0].ID, got[1].ID, got[2].ID)
	}
}

func TestBuildDictionaryCard_SingleChoiceAndAnswerCheck(t *testing.T) {
	target := users.UserDictionaryWord{
		ID:          10,
		Word:        "algorithm",
		Translation: strPtr("алгоритм"),
		Level:       models.LevelB1,
	}
	pool := []users.UserDictionaryWord{
		target,
		{ID: 11, Word: "database", Translation: strPtr("база данных")},
		{ID: 12, Word: "variable", Translation: strPtr("переменная")},
	}

	card := BuildDictionaryCard(target, pool)
	if card.Source != topics.DailySourceDictionaryReview || card.Type != string(models.ExerciseVocabularyGap) {
		t.Fatalf("unexpected card meta: %+v", card)
	}
	var content singleChoiceContentDTO
	if err := json.Unmarshal(card.Content, &content); err != nil {
		t.Fatalf("unmarshal content: %v", err)
	}
	if content.Format != "single_choice" || len(content.Options) != 4 {
		t.Fatalf("expected 4 single_choice options, got %+v", content)
	}
	var key singleChoiceKeyDTO
	if err := json.Unmarshal(card.AnswerKey, &key); err != nil {
		t.Fatalf("unmarshal key: %v", err)
	}

	// Submitting correct option -> true
	ok, err := CheckItemAnswer(card, json.RawMessage(`{"format":"single_choice","choice_id":"`+key.CorrectChoiceID+`"}`))
	if err != nil || !ok {
		t.Fatalf("expected correct=true, got ok=%v err=%v", ok, err)
	}

	// Submitting wrong option -> false
	wrongID := "c1"
	if key.CorrectChoiceID == "c1" {
		wrongID = "c2"
	}
	ok, err = CheckItemAnswer(card, json.RawMessage(`{"format":"single_choice","choice_id":"`+wrongID+`"}`))
	if err != nil || ok {
		t.Fatalf("expected correct=false, got ok=%v err=%v", ok, err)
	}
}

func TestBuildDictionaryCard_WordRecallFallback(t *testing.T) {
	target := users.UserDictionaryWord{
		ID:    20,
		Word:  "resilient",
		Level: models.LevelB2,
	}
	card := BuildDictionaryCard(target, []users.UserDictionaryWord{target})
	if card.Type != TypeWordRecall {
		t.Fatalf("type = %q, want %q", card.Type, TypeWordRecall)
	}

	ok, err := CheckItemAnswer(card, json.RawMessage(`{"format":"word_recall","remembered":true}`))
	if err != nil || !ok {
		t.Fatalf("expected true, got ok=%v err=%v", ok, err)
	}
	ok, err = CheckItemAnswer(card, json.RawMessage(`{"format":"word_recall","remembered":false}`))
	if err != nil || ok {
		t.Fatalf("expected false, got ok=%v err=%v", ok, err)
	}
	if _, err := CheckItemAnswer(card, json.RawMessage(`{"format":"word_recall"}`)); err == nil {
		t.Fatalf("expected validation error when remembered missing")
	}
}
