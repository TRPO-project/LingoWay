package database

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"lingoway/internal/catalog"
	"lingoway/internal/course"
	"lingoway/internal/materials"
	"lingoway/internal/models"
)

// Стабильные slug из seedTopics. В чистой БД каждая тема должна давать
// материал для генератора и хотя бы один урок на каждом уровне пользователя.
var starterSlugs = []string{"it", "aviation", "travel", "business", "medicine", "science", "music", "cinema", "sport", "games"}
var starterLevels = []models.CEFRLevel{"A1", "A2", "B1", "B2", "C1", "C2"}

func TestStarterCatalog(t *testing.T) {
	if len(starterTexts) != len(starterSlugs) {
		t.Fatalf("got %d starter texts, want %d", len(starterTexts), len(starterSlugs))
	}
	levels := map[models.CEFRLevel]bool{}
	for i, slug := range starterSlugs {
		text := starterTexts[slug]
		entry := catalog.MaterialInput{
			TopicID: int64(i + 1), Level: text.level, Type: models.CatalogText,
			Title: text.title, Description: &text.description, Body: &text.body,
		}
		if err := entry.Normalize(); err != nil || entry.Description == nil {
			t.Errorf("%s: invalid catalog entry or missing description: %v", slug, err)
		}
		if body, err := materials.NormalizeAndValidateText(text.body); err != nil || body != text.body {
			t.Errorf("%s: generator cannot use the original text: %v", slug, err)
		}
		levels[text.level] = true
	}
	for _, level := range starterLevels {
		if !levels[level] {
			t.Errorf("no catalog text for %s", level)
		}
	}
}

func TestStarterLessons(t *testing.T) {
	coverage := map[string]map[models.CEFRLevel]bool{}
	for _, lesson := range starterLessons {
		module := course.ModuleInput{Title: lesson.title, LevelFrom: lesson.from, LevelTo: lesson.to}
		for i, q := range lesson.questions {
			topicID := int64(slices.Index(starterSlugs, q.topic) + 1)
			if !slices.Contains(module.TopicIDs, topicID) {
				module.TopicIDs = append(module.TopicIDs, topicID)
			}
			module.ExerciseIDs = append(module.ExerciseIDs, int64(i+1))
			if coverage[q.topic] == nil {
				coverage[q.topic] = map[models.CEFRLevel]bool{}
			}
			// ProgramService.Generate выбирает пересечение диапазона урока
			// с текущим и следующим уровнем ученика.
			for j, current := range starterLevels {
				next := starterLevels[min(j+1, len(starterLevels)-1)]
				if lesson.from <= next && lesson.to >= current {
					coverage[q.topic][current] = true
				}
			}
			level := lesson.from
			if i > 0 {
				level = lesson.to
			}
			testStarterQuestion(t, q, topicID, level)
		}
		if err := module.Normalize(); err != nil {
			t.Errorf("lesson %q: %v", lesson.title, err)
		}
	}
	for _, slug := range starterSlugs {
		for _, level := range starterLevels {
			if !coverage[slug][level] {
				t.Errorf("no matching lesson for %s at %s", slug, level)
			}
		}
	}
}

func testStarterQuestion(t *testing.T, q starterQuestion, topicID int64, level models.CEFRLevel) {
	t.Helper()
	if q.correct < 0 || q.correct >= len(q.options) || strings.Count(q.text, "___") != 1 {
		t.Fatalf("%q: invalid gap or answer index %d", q.text, q.correct)
	}
	ex, err := q.exercise(topicID, level)
	if err != nil {
		t.Fatal(err)
	}
	input := course.ExerciseInput{TopicID: ex.TopicID, Level: ex.Level, Type: ex.Type, Instruction: ex.Instruction,
		QuestionText: ex.QuestionText, Content: ex.Content, AnswerKey: ex.AnswerKey, Explanation: ex.Explanation}
	if err := input.Normalize(); err != nil {
		t.Fatalf("%q: %v", q.text, err)
	}
	var content struct{ Options []struct{ ID, Text string } }
	if err := json.Unmarshal(ex.Content, &content); err != nil || len(content.Options) != len(q.options) {
		t.Fatalf("%q: invalid options: %s", q.text, ex.Content)
	}
	seen := map[string]bool{}
	for i, option := range content.Options {
		text := strings.ToLower(strings.TrimSpace(option.Text))
		if seen[text] || option.Text != q.options[i] {
			t.Errorf("%q: duplicate or unexpected option %q", q.text, option.Text)
		}
		seen[text] = true
		response := fmt.Sprintf(`{"format":"single_choice","choice_id":%q}`, option.ID)
		if correct, err := course.CheckAnswer(ex, json.RawMessage(response)); err != nil || correct != (i == q.correct) {
			t.Errorf("%q: option %q: got %t, %v", q.text, option.Text, correct, err)
		}
	}
}
