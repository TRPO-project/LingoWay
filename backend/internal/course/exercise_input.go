// Package course содержит правила и запросы админки курса: задания и модули.
// Формат HTTP задаёт пакет httpapi.
package course

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"lingoway/internal/models"
)

// Лимиты длины в символах. Они действуют только в коде, в БД проверяется непустота.
const (
	maxInstruction = 300
	maxQuestion    = 1000
	maxExplanation = 2000
	maxItem        = 300 // вариант, элемент пары, слово, критерий
	maxContext     = 5000
	maxID          = 64
)

// ValidationError описывает неверные данные. Message безопасно показывать клиенту.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

var validLevels = map[models.CEFRLevel]bool{
	models.LevelA1: true, models.LevelA2: true, models.LevelB1: true,
	models.LevelB2: true, models.LevelC1: true, models.LevelC2: true,
}

// formatByType сопоставляет тип задания формату content из exercise-templates.json.
var formatByType = map[models.ExerciseType]string{
	models.ExerciseVocabularyGap:                 "single_choice",
	models.ExerciseVocabularyContextChoice:       "single_choice",
	models.ExerciseGrammarBrackets:               "single_choice",
	models.ExerciseGrammarTense:                  "single_choice",
	models.ExerciseVocabularyMatchingTranslation: "matching",
	models.ExerciseVocabularyMatchingDefinition:  "matching",
	models.ExerciseGrammarWordOrder:              "word_order",
	models.ExerciseComprehensionQuestion:         "free_text",
	models.ExerciseReasoningQuestion:             "free_text",
}

// IsExerciseType сообщает, поддерживается ли тип задания.
func IsExerciseType(value string) bool {
	_, ok := formatByType[models.ExerciseType(value)]
	return ok
}

// ExerciseInput — данные для создания или полной замены задания.
type ExerciseInput struct {
	TopicID      int64
	Level        models.CEFRLevel
	Type         models.ExerciseType
	Instruction  string
	QuestionText string
	Content      models.JSON
	AnswerKey    models.JSON
	Explanation  string
}

// Normalize обрезает пробелы, проверяет все поля и заменяет Content и AnswerKey
// канонической записью (только известные поля). Нарушение — *ValidationError.
func (in *ExerciseInput) Normalize() error {
	if in.TopicID < 1 {
		return invalid("topic_id: укажите тему.")
	}
	if !validLevels[in.Level] {
		return invalid("level: допустимы A1, A2, B1, B2, C1, C2.")
	}
	format, ok := formatByType[in.Type]
	if !ok {
		return invalid("type: неизвестный тип задания.")
	}
	var err error
	if in.Instruction, err = clean("instruction", in.Instruction, maxInstruction); err != nil {
		return err
	}
	if in.QuestionText, err = clean("question_text", in.QuestionText, maxQuestion); err != nil {
		return err
	}
	if in.Explanation, err = clean("explanation", in.Explanation, maxExplanation); err != nil {
		return err
	}
	switch format {
	case "single_choice":
		in.Content, in.AnswerKey, err = checkChoice(in.Content, in.AnswerKey)
	case "matching":
		in.Content, in.AnswerKey, err = checkMatching(in.Content, in.AnswerKey)
	case "word_order":
		in.Content, in.AnswerKey, err = checkWordOrder(in.Content, in.AnswerKey)
	default:
		in.Content, in.AnswerKey, err = checkFreeText(in.Content, in.AnswerKey)
	}
	return err
}

// clean обрезает пробелы и проверяет длину в символах; пустая строка недопустима.
func clean(field, value string, limit int) (string, error) {
	value = strings.TrimSpace(value)
	if count := utf8.RuneCountInString(value); count < 1 || count > limit || strings.ContainsRune(value, 0) {
		return "", invalid("%s: от 1 до %d символов, без нулевых символов.", field, limit)
	}
	return value, nil
}

// decode разбирает JSON-объект в структуру; неизвестные поля запрещены.
func decode(field string, raw models.JSON, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return invalid("%s: нужен JSON-объект без лишних полей, проверьте названия и типы полей.", field)
	}
	return nil
}

func encode(content, key any) (models.JSON, models.JSON, error) {
	encodedContent, err := json.Marshal(content)
	if err != nil {
		return nil, nil, err
	}
	encodedKey, err := json.Marshal(key)
	if err != nil {
		return nil, nil, err
	}
	return encodedContent, encodedKey, nil
}

type item struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// cleanItems обрезает пробелы, проверяет число элементов и уникальность ID.
// Возвращает множество ID.
func cleanItems(field string, items []item, minCount, maxCount int) (map[string]bool, error) {
	if len(items) < minCount || len(items) > maxCount {
		return nil, invalid("%s: от %d до %d элементов.", field, minCount, maxCount)
	}
	ids := make(map[string]bool, len(items))
	for index := range items {
		id, err := clean(field+".id", items[index].ID, maxID)
		if err != nil {
			return nil, err
		}
		text, err := clean(field+".text", items[index].Text, maxItem)
		if err != nil {
			return nil, err
		}
		if ids[id] {
			return nil, invalid("%s: ID %q повторяется.", field, id)
		}
		ids[id] = true
		items[index] = item{ID: id, Text: text}
	}
	return ids, nil
}

// --- выбор варианта: vocabulary_gap, vocabulary_context_choice, grammar_brackets, grammar_tense ---

type choiceContent struct {
	Format  string `json:"format"`
	Options []item `json:"options"`
}

type choiceKey struct {
	CorrectChoiceID string `json:"correct_choice_id"`
}

func checkChoice(rawContent, rawKey models.JSON) (models.JSON, models.JSON, error) {
	var content choiceContent
	var key choiceKey
	if err := decode("content", rawContent, &content); err != nil {
		return nil, nil, err
	}
	if err := decode("answer_key", rawKey, &key); err != nil {
		return nil, nil, err
	}
	if content.Format != "single_choice" {
		return nil, nil, invalid("content.format: для этого типа нужно single_choice.")
	}
	ids, err := cleanItems("content.options", content.Options, 4, 4)
	if err != nil {
		return nil, nil, err
	}
	key.CorrectChoiceID = strings.TrimSpace(key.CorrectChoiceID)
	if !ids[key.CorrectChoiceID] {
		return nil, nil, invalid("answer_key.correct_choice_id: нет варианта с таким ID.")
	}
	return encode(content, key)
}

// --- сопоставление: vocabulary_matching_translation, vocabulary_matching_definition ---

type matchingContent struct {
	Format     string `json:"format"`
	LeftItems  []item `json:"left_items"`
	RightItems []item `json:"right_items"`
}

type pair struct {
	LeftID  string `json:"left_id"`
	RightID string `json:"right_id"`
}

type matchingKey struct {
	Pairs []pair `json:"pairs"`
}

func checkMatching(rawContent, rawKey models.JSON) (models.JSON, models.JSON, error) {
	var content matchingContent
	var key matchingKey
	if err := decode("content", rawContent, &content); err != nil {
		return nil, nil, err
	}
	if err := decode("answer_key", rawKey, &key); err != nil {
		return nil, nil, err
	}
	if content.Format != "matching" {
		return nil, nil, invalid("content.format: для этого типа нужно matching.")
	}
	leftIDs, err := cleanItems("content.left_items", content.LeftItems, 4, 6)
	if err != nil {
		return nil, nil, err
	}
	rightIDs, err := cleanItems("content.right_items", content.RightItems, 4, 6)
	if err != nil {
		return nil, nil, err
	}
	if len(content.LeftItems) != len(content.RightItems) || len(key.Pairs) != len(content.LeftItems) {
		return nil, nil, invalid("answer_key.pairs: слева, справа и в парах должно быть поровну элементов.")
	}
	usedLeft := make(map[string]bool, len(key.Pairs))
	usedRight := make(map[string]bool, len(key.Pairs))
	for index, p := range key.Pairs {
		p = pair{LeftID: strings.TrimSpace(p.LeftID), RightID: strings.TrimSpace(p.RightID)}
		if !leftIDs[p.LeftID] || !rightIDs[p.RightID] || usedLeft[p.LeftID] || usedRight[p.RightID] {
			return nil, nil, invalid("answer_key.pairs: каждый элемент входит ровно в одну пару с существующим ID.")
		}
		usedLeft[p.LeftID], usedRight[p.RightID] = true, true
		key.Pairs[index] = p
	}
	return encode(content, key)
}

// --- порядок слов: grammar_word_order ---

type wordOrderContent struct {
	Format         string `json:"format"`
	SourceText     string `json:"source_text"`
	TargetLanguage string `json:"target_language"`
	WordBank       []item `json:"word_bank"`
}

type wordOrderKey struct {
	TokenIDs           []string `json:"token_ids"`
	CorrectTranslation *string  `json:"correct_translation,omitempty"`
}

func checkWordOrder(rawContent, rawKey models.JSON) (models.JSON, models.JSON, error) {
	var content wordOrderContent
	var key wordOrderKey
	if err := decode("content", rawContent, &content); err != nil {
		return nil, nil, err
	}
	if err := decode("answer_key", rawKey, &key); err != nil {
		return nil, nil, err
	}
	if content.Format != "word_order" || content.TargetLanguage != "en" {
		return nil, nil, invalid("content: нужно format = word_order и target_language = en.")
	}
	var err error
	if content.SourceText, err = clean("content.source_text", content.SourceText, maxQuestion); err != nil {
		return nil, nil, err
	}
	bankIDs, err := cleanItems("content.word_bank", content.WordBank, 2, 40)
	if err != nil {
		return nil, nil, err
	}
	if len(key.TokenIDs) < 2 || len(key.TokenIDs) > 40 {
		return nil, nil, invalid("answer_key.token_ids: от 2 до 40 слов.")
	}
	used := make(map[string]bool, len(key.TokenIDs))
	for index, id := range key.TokenIDs {
		id = strings.TrimSpace(id)
		if !bankIDs[id] || used[id] {
			return nil, nil, invalid("answer_key.token_ids: слова должны быть из word_bank и не повторяться.")
		}
		used[id] = true
		key.TokenIDs[index] = id
	}
	if key.CorrectTranslation != nil {
		translation, err := clean("answer_key.correct_translation", *key.CorrectTranslation, maxQuestion)
		if err != nil {
			return nil, nil, err
		}
		key.CorrectTranslation = &translation
	}
	return encode(content, key)
}

// --- открытые вопросы: comprehension_question, reasoning_question ---

type freeTextContent struct {
	Format     string   `json:"format"`
	Context    string   `json:"context"`
	Vocabulary []string `json:"vocabulary,omitempty"`
}

type rubric struct {
	Criteria        []string `json:"criteria"`
	ReferenceAnswer *string  `json:"reference_answer,omitempty"`
}

type freeTextKey struct {
	Rubric *rubric `json:"rubric"`
}

func checkFreeText(rawContent, rawKey models.JSON) (models.JSON, models.JSON, error) {
	var content freeTextContent
	var key freeTextKey
	if err := decode("content", rawContent, &content); err != nil {
		return nil, nil, err
	}
	if err := decode("answer_key", rawKey, &key); err != nil {
		return nil, nil, err
	}
	if content.Format != "free_text" {
		return nil, nil, invalid("content.format: для этого типа нужно free_text.")
	}
	var err error
	if content.Context, err = clean("content.context", content.Context, maxContext); err != nil {
		return nil, nil, err
	}
	if content.Vocabulary != nil {
		if len(content.Vocabulary) != 5 {
			return nil, nil, invalid("content.vocabulary: ровно 5 слов или поле не указывается.")
		}
		seen := make(map[string]bool, 5)
		for index, word := range content.Vocabulary {
			if word, err = clean("content.vocabulary", word, maxItem); err != nil {
				return nil, nil, err
			}
			if seen[strings.ToLower(word)] {
				return nil, nil, invalid("content.vocabulary: слова не должны повторяться.")
			}
			seen[strings.ToLower(word)] = true
			content.Vocabulary[index] = word
		}
	}
	if key.Rubric == nil || len(key.Rubric.Criteria) < 1 || len(key.Rubric.Criteria) > 10 {
		return nil, nil, invalid("answer_key.rubric.criteria: от 1 до 10 критериев.")
	}
	for index, criterion := range key.Rubric.Criteria {
		if criterion, err = clean("answer_key.rubric.criteria", criterion, maxItem); err != nil {
			return nil, nil, err
		}
		key.Rubric.Criteria[index] = criterion
	}
	if key.Rubric.ReferenceAnswer != nil {
		reference, err := clean("answer_key.rubric.reference_answer", *key.Rubric.ReferenceAnswer, maxQuestion)
		if err != nil {
			return nil, nil, err
		}
		key.Rubric.ReferenceAnswer = &reference
	}
	return encode(content, key)
}
