package database

import (
	"encoding/json"
	"testing"

	"lingoway/internal/models"
)

func TestInitialPlacementQuestionsValid(t *testing.T) {
	questions := initialPlacementQuestions()
	if len(questions) != 18 {
		t.Fatalf("len(questions) = %d, want 18", len(questions))
	}
	byLevel := map[models.CEFRLevel]int{}
	for idx, q := range questions {
		byLevel[q.Level]++
		var content struct {
			Format  string `json:"format"`
			Options []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"options"`
		}
		if err := json.Unmarshal(q.Content, &content); err != nil {
			t.Fatalf("question %d invalid content JSON: %v", idx, err)
		}
		if content.Format != "single_choice" || len(content.Options) != 4 {
			t.Fatalf("question %d unexpected format/options: %+v", idx, content)
		}
		var key struct {
			CorrectChoiceID string `json:"correct_choice_id"`
		}
		if err := json.Unmarshal(q.AnswerKey, &key); err != nil {
			t.Fatalf("question %d invalid answer_key JSON: %v", idx, err)
		}
		optionIDs := map[string]bool{}
		for _, opt := range content.Options {
			if opt.ID == "" || opt.Text == "" || optionIDs[opt.ID] {
				t.Fatalf("question %d invalid/duplicate option: %+v", idx, opt)
			}
			optionIDs[opt.ID] = true
		}
		if !optionIDs[key.CorrectChoiceID] {
			t.Fatalf("question %d correct_choice_id %q not in options", idx, key.CorrectChoiceID)
		}
	}
	for _, level := range []models.CEFRLevel{
		models.LevelA1, models.LevelA2, models.LevelB1,
		models.LevelB2, models.LevelC1, models.LevelC2,
	} {
		if byLevel[level] != 3 {
			t.Fatalf("level %s has %d questions, want 3", level, byLevel[level])
		}
	}
}
