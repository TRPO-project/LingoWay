package course

import (
	"encoding/json"
	"errors"

	"lingoway/internal/models/topics"
)

// answerPayload — поле response тела ответа. Формат совпадает с моком урока:
// format обязан совпадать с content.format задания.
type answerPayload struct {
	Format   string   `json:"format"`
	ChoiceID string   `json:"choice_id"`
	Pairs    []pair   `json:"pairs"`
	TokenIDs []string `json:"token_ids"`
}

// CheckAnswer проверяет ответ ученика по content и answer_key задания.
// Неверный по форме ответ — *ValidationError, а неверный по смыслу — (false, nil).
func CheckAnswer(exercise topics.CourseExercise, response json.RawMessage) (bool, error) {
	var payload answerPayload
	if err := json.Unmarshal(response, &payload); err != nil {
		return false, invalid("response: некорректный формат ответа.")
	}
	format, ok := formatByType[exercise.Type]
	if !ok || payload.Format != format {
		return false, invalid("response.format: формат ответа не совпадает с заданием.")
	}
	switch format {
	case "single_choice":
		return checkChoiceAnswer(exercise, payload)
	case "matching":
		return checkMatchingAnswer(exercise, payload)
	default:
		return checkWordOrderAnswer(exercise, payload)
	}
}

func loadContentAndKey(exercise topics.CourseExercise, content, key any) error {
	if err := json.Unmarshal(exercise.Content, content); err != nil {
		return errors.New("course exercise content is invalid")
	}
	if err := json.Unmarshal(exercise.AnswerKey, key); err != nil {
		return errors.New("course exercise answer key is invalid")
	}
	return nil
}

func hasItem(items []item, id string) bool {
	for _, candidate := range items {
		if candidate.ID == id {
			return true
		}
	}
	return false
}

func checkChoiceAnswer(exercise topics.CourseExercise, payload answerPayload) (bool, error) {
	var content choiceContent
	var key choiceKey
	if err := loadContentAndKey(exercise, &content, &key); err != nil {
		return false, err
	}
	if payload.ChoiceID == "" {
		return false, invalid("response.choice_id: выберите один вариант ответа.")
	}
	if !hasItem(content.Options, payload.ChoiceID) {
		return false, invalid("response.choice_id: неизвестный вариант ответа.")
	}
	return payload.ChoiceID == key.CorrectChoiceID, nil
}

func checkMatchingAnswer(exercise topics.CourseExercise, payload answerPayload) (bool, error) {
	var content matchingContent
	var key matchingKey
	if err := loadContentAndKey(exercise, &content, &key); err != nil {
		return false, err
	}
	if len(payload.Pairs) != len(content.LeftItems) {
		return false, invalid("response.pairs: нужно сопоставить все пары.")
	}
	actual := make(map[string]string, len(payload.Pairs))
	usedRight := make(map[string]bool, len(payload.Pairs))
	for _, p := range payload.Pairs {
		if !hasItem(content.LeftItems, p.LeftID) || !hasItem(content.RightItems, p.RightID) {
			return false, invalid("response.pairs: в ответе есть неизвестный элемент.")
		}
		if _, seen := actual[p.LeftID]; seen || usedRight[p.RightID] {
			return false, invalid("response.pairs: элемент использован дважды.")
		}
		actual[p.LeftID], usedRight[p.RightID] = p.RightID, true
	}
	for _, expected := range key.Pairs {
		if actual[expected.LeftID] != expected.RightID {
			return false, nil
		}
	}
	return true, nil
}

func checkWordOrderAnswer(exercise topics.CourseExercise, payload answerPayload) (bool, error) {
	var content wordOrderContent
	var key wordOrderKey
	if err := loadContentAndKey(exercise, &content, &key); err != nil {
		return false, err
	}
	if len(payload.TokenIDs) < 2 {
		return false, invalid("response.token_ids: соберите предложение минимум из двух слов.")
	}
	seen := make(map[string]bool, len(payload.TokenIDs))
	for _, id := range payload.TokenIDs {
		if !hasItem(content.WordBank, id) {
			return false, invalid("response.token_ids: в ответе есть неизвестное слово.")
		}
		if seen[id] {
			return false, invalid("response.token_ids: слово использовано дважды.")
		}
		seen[id] = true
	}
	if len(payload.TokenIDs) != len(key.TokenIDs) {
		return false, nil
	}
	for index, id := range key.TokenIDs {
		if payload.TokenIDs[index] != id {
			return false, nil
		}
	}
	return true, nil
}
