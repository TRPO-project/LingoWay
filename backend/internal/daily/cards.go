// Package daily реализует «Задание дня»: подбор 5 заданий в день с приоритетом
// забывающихся слов из личного словаря, проверку ответов и синхронизацию со словарём.
package daily

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"lingoway/internal/course"
	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/progress"
)

const (
	// DefaultTaskSize — число заданий в одном задании дня.
	DefaultTaskSize = 5
	// ForgettingStartThreshold — порог коэффициента забывчивости (1 - R(t)), с которого
	// слово считается начинающим забываться и попадает в задание дня.
	ForgettingStartThreshold = 0.25
	// TypeWordRecall — формат карточки самопроверки, если у слова нет перевода и определения.
	TypeWordRecall = "word_recall"
)

var (
	fallbackRussianDistractors = []string{
		"обстоятельство",
		"преимущество",
		"предположение",
		"последовательность",
		"ответственность",
		"оборудование",
	}
	fallbackEnglishDistractors = []string{
		"a regular habit or daily routine",
		"a formal written agreement between parties",
		"a sudden and unexpected change in plans",
		"a detailed summary of past events",
		"a tool used to measure distance or time",
		"a short journey made for pleasure",
	}
)

// ValidationError описывает неверный формат ответа клиента; Message безопасно показать пользователю.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(message string) error { return &ValidationError{Message: message} }

// SelectForgettingWords отбирает до limit слов из словаря, которые начали забываться
// (forgetting_coefficient >= 0.25 или repetitions == 0), сортируя по убыванию забывчивости.
func SelectForgettingWords(words []users.UserDictionaryWord, limit int, now time.Time) []users.UserDictionaryWord {
	if limit <= 0 || len(words) == 0 {
		return nil
	}
	type scored struct {
		word       users.UserDictionaryWord
		forgetting float64
	}
	candidates := make([]scored, 0, len(words))
	for _, w := range words {
		mem := progress.ComputeMemoryState(w.Repetitions, w.StabilityDays, w.LastReviewedAt, now)
		if mem.NeedsReview || mem.ForgettingCoefficient >= ForgettingStartThreshold {
			candidates = append(candidates, scored{word: w, forgetting: mem.ForgettingCoefficient})
		}
	}
	slices.SortFunc(candidates, func(a, b scored) int {
		switch {
		case a.forgetting > b.forgetting:
			return -1
		case a.forgetting < b.forgetting:
			return 1
		case a.word.LastReviewedAt.Before(b.word.LastReviewedAt):
			return -1
		case a.word.LastReviewedAt.After(b.word.LastReviewedAt):
			return 1
		case a.word.ID < b.word.ID:
			return -1
		case a.word.ID > b.word.ID:
			return 1
		default:
			return 0
		}
	})
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	result := make([]users.UserDictionaryWord, len(candidates))
	for i, c := range candidates {
		result[i] = c.word
	}
	return result
}

type choiceOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type singleChoiceContentDTO struct {
	Format  string         `json:"format"`
	Options []choiceOption `json:"options"`
}

type singleChoiceKeyDTO struct {
	CorrectChoiceID string `json:"correct_choice_id"`
}

type wordRecallContentDTO struct {
	Format          string  `json:"format"`
	Word            string  `json:"word"`
	Translation     *string `json:"translation"`
	Definition      *string `json:"definition"`
	ExampleSentence *string `json:"example_sentence"`
}

// BuildDictionaryCard строит пункт задания дня из слова личного словаря.
// Если есть перевод или определение — собирает тест single_choice из 4 вариантов;
// иначе создаёт карточку самопроверки word_recall.
func BuildDictionaryCard(target users.UserDictionaryWord, pool []users.UserDictionaryWord) topics.DailyTaskItem {
	wordID := target.ID
	if target.Translation != nil && strings.TrimSpace(*target.Translation) != "" {
		correctText := strings.TrimSpace(*target.Translation)
		distractors := collectDistractors(correctText, pool, true)
		return buildSingleChoiceCard(
			wordID, target,
			string(models.ExerciseVocabularyGap),
			"Выберите правильный перевод слова из вашего словаря.",
			correctText, distractors,
		)
	}
	if target.Definition != nil && strings.TrimSpace(*target.Definition) != "" {
		correctText := strings.TrimSpace(*target.Definition)
		distractors := collectDistractors(correctText, pool, false)
		return buildSingleChoiceCard(
			wordID, target,
			string(models.ExerciseVocabularyContextChoice),
			"Выберите правильное определение слова из вашего словаря.",
			correctText, distractors,
		)
	}

	contentBytes, _ := json.Marshal(wordRecallContentDTO{
		Format:          TypeWordRecall,
		Word:            target.Word,
		Translation:     target.Translation,
		Definition:      target.Definition,
		ExampleSentence: target.ExampleSentence,
	})
	keyBytes, _ := json.Marshal(map[string]string{"word": target.Word})
	explanation := fmt.Sprintf("Слово «%s» (уровень %s).", target.Word, target.Level)
	if target.ExampleSentence != nil && strings.TrimSpace(*target.ExampleSentence) != "" {
		explanation += " Пример: " + strings.TrimSpace(*target.ExampleSentence)
	}
	return topics.DailyTaskItem{
		Source:           topics.DailySourceDictionaryReview,
		DictionaryWordID: &wordID,
		Level:            target.Level,
		Type:             TypeWordRecall,
		Instruction:      "Вспомните значение слова из словаря и отметьте результат.",
		QuestionText:     target.Word,
		Content:          models.JSON(contentBytes),
		AnswerKey:        models.JSON(keyBytes),
		Explanation:      explanation,
	}
}

func collectDistractors(correctText string, pool []users.UserDictionaryWord, useTranslation bool) []string {
	correctNorm := strings.ToLower(strings.TrimSpace(correctText))
	seen := map[string]bool{correctNorm: true}
	var candidates []string
	for _, item := range pool {
		var raw *string
		if useTranslation {
			raw = item.Translation
		} else {
			raw = item.Definition
		}
		if raw == nil {
			continue
		}
		trimmed := strings.TrimSpace(*raw)
		norm := strings.ToLower(trimmed)
		if trimmed == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		candidates = append(candidates, trimmed)
	}
	rand.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })

	fallbacks := fallbackEnglishDistractors
	if useTranslation {
		fallbacks = fallbackRussianDistractors
	}
	for _, fb := range fallbacks {
		if len(candidates) >= 3 {
			break
		}
		norm := strings.ToLower(fb)
		if !seen[norm] {
			seen[norm] = true
			candidates = append(candidates, fb)
		}
	}
	if len(candidates) > 3 {
		candidates = candidates[:3]
	}
	return candidates
}

func buildSingleChoiceCard(
	wordID int64,
	target users.UserDictionaryWord,
	exType, instruction, correctText string,
	distractors []string,
) topics.DailyTaskItem {
	texts := make([]string, 0, 1+len(distractors))
	texts = append(texts, correctText)
	texts = append(texts, distractors...)
	rand.Shuffle(len(texts), func(i, j int) { texts[i], texts[j] = texts[j], texts[i] })

	options := make([]choiceOption, len(texts))
	correctID := "c1"
	for i, text := range texts {
		id := fmt.Sprintf("c%d", i+1)
		options[i] = choiceOption{ID: id, Text: text}
		if text == correctText {
			correctID = id
		}
	}
	contentBytes, _ := json.Marshal(singleChoiceContentDTO{Format: "single_choice", Options: options})
	keyBytes, _ := json.Marshal(singleChoiceKeyDTO{CorrectChoiceID: correctID})

	explanation := fmt.Sprintf("%s — %s.", target.Word, correctText)
	if target.ExampleSentence != nil && strings.TrimSpace(*target.ExampleSentence) != "" {
		explanation += " Пример: " + strings.TrimSpace(*target.ExampleSentence)
	}
	return topics.DailyTaskItem{
		Source:           topics.DailySourceDictionaryReview,
		DictionaryWordID: &wordID,
		Level:            target.Level,
		Type:             exType,
		Instruction:      instruction,
		QuestionText:     target.Word,
		Content:          models.JSON(contentBytes),
		AnswerKey:        models.JSON(keyBytes),
		Explanation:      explanation,
	}
}

// CheckItemAnswer проверяет ответ ученика на пункт задания дня (word_recall или закрытые форматы курса).
func CheckItemAnswer(item topics.DailyTaskItem, rawResponse json.RawMessage) (bool, error) {
	if len(rawResponse) == 0 {
		return false, invalid("response обязателен.")
	}
	if item.Type == TypeWordRecall {
		var payload struct {
			Format     string `json:"format"`
			Remembered *bool  `json:"remembered"`
		}
		if err := json.Unmarshal(rawResponse, &payload); err != nil {
			return false, invalid("response: некорректный формат ответа.")
		}
		if payload.Format != TypeWordRecall {
			return false, invalid("response.format должен быть word_recall.")
		}
		if payload.Remembered == nil {
			return false, invalid("response.remembered обязательно.")
		}
		return *payload.Remembered, nil
	}

	ok, err := course.CheckAnswer(topics.CourseExercise{
		Type:      models.ExerciseType(item.Type),
		Content:   item.Content,
		AnswerKey: item.AnswerKey,
	}, rawResponse)
	if err != nil {
		var courseVal *course.ValidationError
		if errors.As(err, &courseVal) {
			return false, invalid(courseVal.Message)
		}
		return false, err
	}
	return ok, nil
}
