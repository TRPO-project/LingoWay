package course

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"lingoway/internal/models"
)

func choiceInput() ExerciseInput {
	return ExerciseInput{
		TopicID:      1,
		Level:        models.LevelA2,
		Type:         models.ExerciseGrammarTense,
		Instruction:  "  Выберите ответ.  ",
		QuestionText: "  She ___ every day.  ",
		Explanation:  "  В третьем лице добавляется -s.  ",
		Content: models.JSON(`{
            "format":"single_choice",
            "options":[
                {"id":"a","text":"read"},
                {"id":" b ","text":" reads "},
                {"id":"c","text":"reading"},
                {"id":"d","text":"to read"}
            ]
        }`),
		AnswerKey: models.JSON(`{"correct_choice_id":" b "}`),
	}
}

func checkInputError(t *testing.T, err error, field string) {
	t.Helper()
	var problem *ValidationError
	if !errors.As(err, &problem) || !strings.HasPrefix(problem.Message, field+":") {
		t.Errorf("want *ValidationError for %s, got %v", field, err)
	}
}

func TestExerciseInputChoice(t *testing.T) {
	in := choiceInput()
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if in.Instruction != "Выберите ответ." || in.QuestionText != "She ___ every day." ||
		in.Explanation != "В третьем лице добавляется -s." {
		t.Fatal("text was not trimmed")
	}
	if !strings.Contains(string(in.Content), `{"id":"b","text":"reads"}`) ||
		string(in.AnswerKey) != `{"correct_choice_id":"b"}` {
		t.Fatalf("unexpected normalized JSON: %s %s", in.Content, in.AnswerKey)
	}
}

func TestExerciseInputUnknownFields(t *testing.T) {
	in := choiceInput()
	in.Content = models.JSON(`{"format":"single_choice","options":[],"extra":1}`)
	checkInputError(t, in.Normalize(), "content")

	in = choiceInput()
	in.AnswerKey = models.JSON(`{"correct_choice_id":"b","extra":1}`)
	checkInputError(t, in.Normalize(), "answer_key")
}

func TestExerciseInputDuplicateID(t *testing.T) {
	in := choiceInput()
	in.Content = models.JSON(strings.Replace(string(in.Content), `" b "`, `" a "`, 1))
	checkInputError(t, in.Normalize(), "content.options")
}

func TestExerciseInputMatching(t *testing.T) {
	in := choiceInput()
	in.Type = models.ExerciseVocabularyMatchingTranslation
	in.Content = models.JSON(`{
        "format":"matching",
        "left_items":[{"id":"a","text":"cat"},{"id":"b","text":"dog"},{"id":"c","text":"bird"},{"id":"d","text":"fish"}],
        "right_items":[{"id":"1","text":"кот"},{"id":"2","text":"пёс"},{"id":"3","text":"птица"},{"id":"4","text":"рыба"}]
    }`)
	in.AnswerKey = models.JSON(`{"pairs":[
        {"left_id":" a ","right_id":" 1 "},{"left_id":"b","right_id":"2"},
        {"left_id":"c","right_id":"3"},{"left_id":"d","right_id":"4"}
    ]}`)
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(in.AnswerKey), `{"left_id":"a","right_id":"1"}`) {
		t.Fatalf("unexpected pair: %s", in.AnswerKey)
	}
}

func TestExerciseInputWordOrder(t *testing.T) {
	in := choiceInput()
	in.Type = models.ExerciseGrammarWordOrder
	in.Content = models.JSON(`{
        "format":"word_order","source_text":"Я читаю.","target_language":"en",
        "word_bank":[{"id":"a","text":"I"},{"id":"b","text":"read"}]
    }`)
	in.AnswerKey = models.JSON(`{"token_ids":[" a ","b"]}`)
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if string(in.AnswerKey) != `{"token_ids":["a","b"]}` {
		t.Fatalf("unexpected tokens: %s", in.AnswerKey)
	}
}

func TestExerciseInputEarlyError(t *testing.T) {
	in := choiceInput()
	in.QuestionText = "   "
	before := choiceInput()
	before.QuestionText = in.QuestionText

	checkInputError(t, in.Normalize(), "question_text")
	if !reflect.DeepEqual(in, before) {
		t.Fatalf("failed validation changed instruction=%q, question_text=%q", in.Instruction, in.QuestionText)
	}
}

func TestExerciseInputLateError(t *testing.T) {
	in := choiceInput()
	in.AnswerKey = models.JSON(`{"correct_choice_id":"z"}`)
	before := choiceInput()
	before.AnswerKey = models.JSON(`{"correct_choice_id":"z"}`)

	checkInputError(t, in.Normalize(), "answer_key.correct_choice_id")
	if !reflect.DeepEqual(in, before) {
		t.Fatalf("unknown z changed input: content=%d bytes, answer_key=%d bytes", len(in.Content), len(in.AnswerKey))
	}
}

func TestExerciseInputRetry(t *testing.T) {
	in := choiceInput()
	in.AnswerKey = models.JSON(`{"correct_choice_id":"z"}`)
	checkInputError(t, in.Normalize(), "answer_key.correct_choice_id")

	// Исправляем только ключ. Текст и варианты повторно передавать не нужно.
	in.AnswerKey = models.JSON(`{"correct_choice_id":"b"}`)
	if err := in.Normalize(); err != nil {
		t.Fatalf("retry with b: %v", err)
	}
	if in.QuestionText != "She ___ every day." || string(in.AnswerKey) != `{"correct_choice_id":"b"}` {
		t.Fatal("retry did not normalize the corrected exercise")
	}
	t.Logf("z -> b: %s %s", in.QuestionText, in.AnswerKey)
}

func TestExerciseInputTrailingData(t *testing.T) {
	for _, suffix := range []string{" {}", " true", " !"} {
		in := choiceInput()
		in.Content = append(in.Content, suffix...)
		checkInputError(t, in.Normalize(), "content")

		in = choiceInput()
		in.AnswerKey = append(in.AnswerKey, suffix...)
		checkInputError(t, in.Normalize(), "answer_key")
	}
}

func TestExerciseInputNull(t *testing.T) {
	// Проверяем сам декодер. Без явной проверки null мог дойти до проверки ID.
	raw := models.JSON("  null\n")
	checkInputError(t, decode("content", raw, &choiceContent{}), "content")
	checkInputError(t, decode("answer_key", raw, &choiceKey{}), "answer_key")
}

func TestExerciseInputWhitespace(t *testing.T) {
	in := choiceInput()
	in.Content = append(in.Content, " \t\r\n"...)
	in.AnswerKey = models.JSON(" \t" + string(in.AnswerKey) + " \r\n")
	if err := in.Normalize(); err != nil {
		t.Fatal(err)
	}
	if string(in.AnswerKey) != `{"correct_choice_id":"b"}` {
		t.Fatalf("unexpected key: %s", in.AnswerKey)
	}
}
