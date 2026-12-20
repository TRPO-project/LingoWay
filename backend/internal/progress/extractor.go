package progress

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"lingoway/internal/models"
)

const (
	maxWordLength        = 100
	maxTranslationLength = 300
	maxDefinitionLength  = 500
)

// ExtractedWord — слово, извлечённое из задания (с опциональным переводом, определением или примером).
type ExtractedWord struct {
	Word            string
	NormalizedWord  string
	Translation     *string
	Definition      *string
	ExampleSentence *string
	Note            *string
}

// NormalizeWord очищает слово от лишних пробелов и проверяет длину и отсутствие NUL-байтов.
func NormalizeWord(raw string) (string, string, error) {
	if strings.ContainsRune(raw, '\x00') {
		return "", "", invalid("word: недопустимый символ.")
	}
	display := collapseSpaces(raw)
	count := utf8.RuneCountInString(display)
	if count < 1 || count > maxWordLength {
		return "", "", invalid(fmt.Sprintf("word: длина от 1 до %d символов.", maxWordLength))
	}
	return display, strings.ToLower(display), nil
}

func normalizeOptionalText(field string, raw *string, maxLen int) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	if strings.ContainsRune(*raw, '\x00') {
		return nil, invalid(field + ": недопустимый символ.")
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(trimmed) > maxLen {
		return nil, invalid(fmt.Sprintf("%s: не длиннее %d символов.", field, maxLen))
	}
	return &trimmed, nil
}

func collapseSpaces(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

type singleChoiceContent struct {
	Options []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"options"`
}

type singleChoiceKey struct {
	CorrectChoiceID string `json:"correct_choice_id"`
}

type matchingContent struct {
	LeftItems []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"left_items"`
	RightItems []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"right_items"`
}

type matchingKey struct {
	Pairs []struct {
		LeftID  string `json:"left_id"`
		RightID string `json:"right_id"`
	} `json:"pairs"`
}

type freeTextContent struct {
	Vocabulary []string `json:"vocabulary"`
}

// ExtractWordsFromExercise извлекает целевые слова из структуры content/answer_key задания
// согласно форматам из docs/exercise-examples.json.
// Для чисто грамматических заданий (brackets, tense, word_order) возвращает пустой список.
func ExtractWordsFromExercise(exerciseType models.ExerciseType, content, answerKey models.JSON) ([]ExtractedWord, error) {
	switch exerciseType {
	case models.ExerciseVocabularyGap, models.ExerciseVocabularyContextChoice:
		return extractSingleChoiceWord(content, answerKey)
	case models.ExerciseVocabularyMatchingTranslation:
		return extractMatchingWords(content, answerKey, true)
	case models.ExerciseVocabularyMatchingDefinition:
		return extractMatchingWords(content, answerKey, false)
	case models.ExerciseComprehensionQuestion, models.ExerciseReasoningQuestion:
		return extractFreeTextVocabulary(content)
	case models.ExerciseGrammarBrackets, models.ExerciseGrammarTense, models.ExerciseGrammarWordOrder:
		return []ExtractedWord{}, nil
	default:
		return []ExtractedWord{}, nil
	}
}

func extractSingleChoiceWord(content, answerKey models.JSON) ([]ExtractedWord, error) {
	var c singleChoiceContent
	if err := json.Unmarshal(content, &c); err != nil {
		return nil, fmt.Errorf("decode single_choice content: %w", err)
	}
	var k singleChoiceKey
	if err := json.Unmarshal(answerKey, &k); err != nil {
		return nil, fmt.Errorf("decode single_choice answer_key: %w", err)
	}
	for _, option := range c.Options {
		if option.ID == k.CorrectChoiceID {
			word, norm, err := NormalizeWord(option.Text)
			if err != nil {
				return []ExtractedWord{}, nil
			}
			return []ExtractedWord{{Word: word, NormalizedWord: norm}}, nil
		}
	}
	return []ExtractedWord{}, nil
}

func extractMatchingWords(content, answerKey models.JSON, isTranslation bool) ([]ExtractedWord, error) {
	var c matchingContent
	if err := json.Unmarshal(content, &c); err != nil {
		return nil, fmt.Errorf("decode matching content: %w", err)
	}
	var k matchingKey
	if err := json.Unmarshal(answerKey, &k); err != nil {
		return nil, fmt.Errorf("decode matching answer_key: %w", err)
	}

	leftByID := make(map[string]string, len(c.LeftItems))
	for _, item := range c.LeftItems {
		leftByID[item.ID] = item.Text
	}
	rightByID := make(map[string]string, len(c.RightItems))
	for _, item := range c.RightItems {
		rightByID[item.ID] = item.Text
	}

	seen := make(map[string]bool, len(k.Pairs))
	extracted := make([]ExtractedWord, 0, len(k.Pairs))
	for _, pair := range k.Pairs {
		leftText, okLeft := leftByID[pair.LeftID]
		rightText, okRight := rightByID[pair.RightID]
		if !okLeft {
			continue
		}
		word, norm, err := NormalizeWord(leftText)
		if err != nil || seen[norm] {
			continue
		}
		seen[norm] = true
		entry := ExtractedWord{Word: word, NormalizedWord: norm}
		if okRight {
			trimmed := strings.TrimSpace(rightText)
			if trimmed != "" && !strings.ContainsRune(trimmed, '\x00') {
				if isTranslation {
					if utf8.RuneCountInString(trimmed) <= maxTranslationLength {
						entry.Translation = &trimmed
					}
				} else {
					if utf8.RuneCountInString(trimmed) <= maxDefinitionLength {
						entry.Definition = &trimmed
					}
				}
			}
		}
		extracted = append(extracted, entry)
	}
	return extracted, nil
}

func extractFreeTextVocabulary(content models.JSON) ([]ExtractedWord, error) {
	var c freeTextContent
	if err := json.Unmarshal(content, &c); err != nil {
		return nil, fmt.Errorf("decode free_text content: %w", err)
	}
	seen := make(map[string]bool, len(c.Vocabulary))
	extracted := make([]ExtractedWord, 0, len(c.Vocabulary))
	for _, raw := range c.Vocabulary {
		word, norm, err := NormalizeWord(raw)
		if err != nil || seen[norm] {
			continue
		}
		seen[norm] = true
		extracted = append(extracted, ExtractedWord{Word: word, NormalizedWord: norm})
	}
	return extracted, nil
}
