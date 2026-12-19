package mocks

import (
	"encoding/json"
	"strings"

	"lingoway/internal/mocks/fixtures"
)

type answerPayload struct {
	Format   string       `json:"format"`
	ChoiceID string       `json:"choice_id"`
	Pairs    []answerPair `json:"pairs"`
	TokenIDs []string     `json:"token_ids"`
	Text     string       `json:"text"`
}

type answerPair struct {
	LeftID  string `json:"left_id"`
	RightID string `json:"right_id"`
}

type exerciseOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type exerciseContent struct {
	Format     string           `json:"format"`
	Options    []exerciseOption `json:"options"`
	LeftItems  []exerciseOption `json:"left_items"`
	RightItems []exerciseOption `json:"right_items"`
	WordBank   []exerciseOption `json:"word_bank"`
}

type exerciseAnswerKey struct {
	CorrectChoiceID string       `json:"correct_choice_id"`
	Pairs           []answerPair `json:"pairs"`
	TokenIDs        []string     `json:"token_ids"`
}

func decodeFixtureMap(value map[string]any, target any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func optionIDs(options []exerciseOption) map[string]bool {
	result := make(map[string]bool, len(options))
	for _, option := range options {
		result[option.ID] = true
	}
	return result
}

func checkMockAnswer(exercise fixtures.Exercise, payload answerPayload) (pending bool, score float64, validation string) {
	var content exerciseContent
	if err := decodeFixtureMap(exercise.Content, &content); err != nil {
		return false, 0, "Некорректные данные задания."
	}
	var key exerciseAnswerKey
	if err := decodeFixtureMap(exercise.AnswerKey, &key); err != nil {
		return false, 0, "Некорректный ключ задания."
	}
	if payload.Format != content.Format {
		return false, 0, "Формат ответа не совпадает с заданием."
	}

	switch content.Format {
	case "single_choice":
		if payload.ChoiceID == "" {
			return false, 0, "Выберите один вариант ответа."
		}
		if !optionIDs(content.Options)[payload.ChoiceID] {
			return false, 0, "Выбран неизвестный вариант ответа."
		}
		if payload.ChoiceID == key.CorrectChoiceID {
			return false, 1, ""
		}
		return false, 0, ""
	case "matching":
		leftIDs := optionIDs(content.LeftItems)
		rightIDs := optionIDs(content.RightItems)
		if len(payload.Pairs) != len(content.LeftItems) {
			return false, 0, "Нужно сопоставить все пары."
		}
		seenLeft := make(map[string]bool, len(payload.Pairs))
		seenRight := make(map[string]bool, len(payload.Pairs))
		actual := make(map[string]string, len(payload.Pairs))
		for _, pair := range payload.Pairs {
			if !leftIDs[pair.LeftID] || !rightIDs[pair.RightID] {
				return false, 0, "В ответе есть неизвестная пара."
			}
			if seenLeft[pair.LeftID] || seenRight[pair.RightID] {
				return false, 0, "Один и тот же элемент использован дважды."
			}
			seenLeft[pair.LeftID] = true
			seenRight[pair.RightID] = true
			actual[pair.LeftID] = pair.RightID
		}
		if len(seenLeft) != len(leftIDs) {
			return false, 0, "Нужно сопоставить все пары."
		}
		expected := make(map[string]string, len(key.Pairs))
		for _, pair := range key.Pairs {
			expected[pair.LeftID] = pair.RightID
		}
		if len(actual) == len(expected) {
			correct := true
			for leftID, rightID := range expected {
				if actual[leftID] != rightID {
					correct = false
					break
				}
			}
			if correct {
				return false, 1, ""
			}
		}
		return false, 0, ""
	case "word_order":
		if len(payload.TokenIDs) < 2 {
			return false, 0, "Соберите предложение минимум из двух слов."
		}
		wordBank := optionIDs(content.WordBank)
		seen := make(map[string]bool, len(payload.TokenIDs))
		for _, tokenID := range payload.TokenIDs {
			if !wordBank[tokenID] {
				return false, 0, "В ответе есть неизвестное слово."
			}
			if seen[tokenID] {
				return false, 0, "Одно слово использовано дважды."
			}
			seen[tokenID] = true
		}
		if len(payload.TokenIDs) != len(key.TokenIDs) {
			return false, 0, ""
		}
		for index, tokenID := range key.TokenIDs {
			if payload.TokenIDs[index] != tokenID {
				return false, 0, ""
			}
		}
		return false, 1, ""
	case "free_text":
		if strings.TrimSpace(payload.Text) == "" {
			return false, 0, "Введите ответ."
		}
		if len([]rune(payload.Text)) > 10000 {
			return false, 0, "Ответ слишком длинный."
		}
		return true, 0, ""
	default:
		return false, 0, "Этот формат задания пока не поддерживается."
	}
}
