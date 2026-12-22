package generation

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"lingoway/internal/models"
)

func TestPlanExerciseCounts(t *testing.T) {
	types := []models.ExerciseType{models.ExerciseVocabularyGap, models.ExerciseGrammarTense, models.ExerciseReasoningQuestion}
	counts, err := PlanExerciseCounts(8, types)
	if err != nil || !slices.Equal(counts, []int{3, 3, 2}) {
		t.Fatalf("got %v, %v", counts, err)
	}
	for _, tc := range []struct {
		count int
		types []models.ExerciseType
	}{
		{1, types[:1]}, {31, types}, {2, types}, {2, nil},
		{2, []models.ExerciseType{types[0], types[0]}}, {2, []models.ExerciseType{"unknown"}},
	} {
		if _, err := PlanExerciseCounts(tc.count, tc.types); err == nil {
			t.Errorf("accepted plan %+v", tc)
		}
	}
}

// Используем примеры из документации как проверяемые контракты всех девяти типов.
func TestGenerateExercisesFromExamples(t *testing.T) {
	data, err := os.ReadFile("../../../docs/exercise-examples.json")
	if err != nil {
		t.Fatal(err)
	}
	var docs struct {
		Examples []struct{ Exercise json.RawMessage }
	}
	if err := json.Unmarshal(data, &docs); err != nil || len(docs.Examples) != generatedExerciseTypeCount {
		t.Fatalf("examples: %d, error %v", len(docs.Examples), err)
	}
	input := ExerciseGenerationInput{
		SourceText: "An algorithm is a set of steps to solve a problem. A function is a block of code that does a task.",
		Count:      len(docs.Examples), Difficulty: models.LevelB1,
	}
	var raw []json.RawMessage
	for _, item := range docs.Examples {
		var exercise GeneratedExercise
		if err := json.Unmarshal(item.Exercise, &exercise); err != nil {
			t.Fatal(err)
		}
		input.Types = append(input.Types, exercise.Type)
		raw = append(raw, item.Exercise)
	}
	slices.Reverse(raw)
	completion, err := json.Marshal(map[string]any{"exercises": raw})
	if err != nil {
		t.Fatal(err)
	}
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		prompt := checkCompletionRequest(t, r, input.SourceText)
		if !strings.HasPrefix(prompt, exerciseGenerationPromptV2) || !strings.Contains(prompt, "CEFR level: B1\nTotal exercises: 9") {
			t.Error("missing level or generation plan")
		}
		for _, kind := range input.Types {
			if !strings.Contains(prompt, "- "+string(kind)+": 1\n") {
				t.Errorf("missing planned count for %s", kind)
			}
		}
		writeCompletion(w, string(completion))
	}, "key")
	exercises, err := client.GenerateExercises(t.Context(), input, ExerciseGenerationPromptVersion)
	if err != nil || len(exercises) != input.Count {
		t.Fatalf("exercises: %d, error %v", len(exercises), err)
	}
	for i, ex := range exercises {
		if ex.Type != input.Types[i] || len(ex.AnswerKey) == 0 || ex.Explanation == "" {
			t.Errorf("invalid exercise or order at %d: %s", i, ex.Type)
		}
		for _, field := range []string{"answer_key", "explanation", "rubric", "correct_choice_id", "token_ids", "pairs"} {
			if strings.Contains(string(ex.Content), `"`+field+`"`) {
				t.Errorf("private field %s in %s", field, ex.Type)
			}
		}
	}
	if _, err := client.GenerateExercises(t.Context(), input, ExerciseGenerationPromptV1); err == nil || err.Error() != "LLM_INVALID_INPUT" {
		t.Errorf("old prompt accepted open questions: %v", err)
	}
}

func TestRejectMalformedExerciseSet(t *testing.T) {
	const choice = `{"type":"vocabulary_gap","instruction":"Выберите слово","question_text":"We ___ books.","content":{"format":"single_choice","options":[{"id":"a","text":"read"},{"id":"b","text":"sleep"},{"id":"c","text":"fly"},{"id":"d","text":"walk"}]},"answer_key":{"correct_choice_id":"a"},"explanation":"Читаем книги."}`
	const question = `{"type":"reasoning_question","instruction":"Объясните","question_text":"Why?","content":{"format":"free_text","context":"We read books."},"answer_key":{"rubric":{"criteria":["Обоснование"]}},"explanation":"Обоснуйте ответ."}`
	input := ExerciseGenerationInput{
		SourceText: "We read books.", Difficulty: models.LevelB1, Count: 2,
		Types: []models.ExerciseType{models.ExerciseVocabularyGap, models.ExerciseReasoningQuestion},
	}
	valid := `{"exercises":[` + choice + "," + question + "]}"
	counts := []int{1, 1}
	if _, err := parseGeneratedExercisesJSON(valid, input, counts); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, old, replacement string }{
		{"wrong count", "," + question, ""},
		{"wrong type", "reasoning_question", "comprehension_question"},
		{"duplicate key", `"type":"vocabulary_gap"`, `"type":"bad","type":"vocabulary_gap"`},
		{"extra field", `"options":`, `"answer_key":{},"options":`},
		{"unknown key", `"correct_choice_id":"a"`, `"correct_choice_id":"z"`},
		{"duplicate option", `"sleep"`, `" READ "`},
		{"bad context", "We read books.", "Not in the source."},
		{"missing criteria", `["Обоснование"]`, `[]`},
		{"duplicate hints", `"context":`, `"vocabulary":["A","b","a","c","d"],"context":`},
		{"null char", "Читаем книги.", `Читаем\u0000книги.`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := strings.Replace(valid, tc.old, tc.replacement, 1)
			got, err := parseGeneratedExercisesJSON(response, input, counts)
			if got != nil || err == nil || err.Error() != "LLM_INVALID_RESPONSE" {
				t.Fatalf("expected full rejection, got %d exercises, %v", len(got), err)
			}
		})
	}
}
