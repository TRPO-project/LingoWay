package materials

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"lingoway/internal/models/topics"

	"gorm.io/gorm"
)

// ErrInvalidModuleAnswers обозначает ошибки состава или формата присланных ответов.
var ErrInvalidModuleAnswers = errors.New("invalid module answers")

// ModuleAnswer связывает ответ с ID задания. Формат задания определяет, какое
// поле можно передать. Пустая форма или отсутствие задания означают пропуск.
type ModuleAnswer struct {
	ExerciseID int64        `json:"exercise_id"`
	ChoiceID   *string      `json:"choice_id,omitzero"`
	Pairs      []AnswerPair `json:"pairs,omitzero"`
	TokenIDs   []string     `json:"token_ids,omitzero"`
	Text       *string      `json:"text,omitzero"`
}

// AnswerPair связывает элементы левой и правой колонок по их ID.
type AnswerPair struct {
	LeftID  string `json:"left_id"`
	RightID string `json:"right_id"`
}

// Отдаём только поля ключа, необходимые ученику для разбора.
type reviewKey struct {
	CorrectChoiceID    string       `json:"correct_choice_id,omitempty"`
	Pairs              []AnswerPair `json:"pairs,omitempty"`
	TokenIDs           []string     `json:"token_ids,omitempty"`
	CorrectTranslation string       `json:"correct_translation,omitempty"`
	Rubric             *struct {
		Criteria        []string `json:"criteria"`
		ReferenceAnswer string   `json:"reference_answer,omitempty"`
	} `json:"rubric,omitempty"`
}

// ExerciseReview содержит статус, ключ и пояснение для одного задания урока.
type ExerciseReview struct {
	ExerciseID  int64     `json:"exercise_id"`
	Status      string    `json:"status"`
	AnswerKey   reviewKey `json:"answer_key"`
	Explanation string    `json:"explanation"`
}

// CheckGeneratedModuleAnswers проверяет все ответы до первой записи. В гостевом
// режиме возвращается только разбор. В личном режиме попытка и изменения словаря
// сохраняются в общей транзакции.
func (service *ModuleGenerationService) CheckGeneratedModuleAnswers(ctx context.Context, moduleID int64, answers []ModuleAnswer) ([]ExerciseReview, error) {
	if moduleID <= 0 {
		return nil, ErrResourceNotFound
	}
	if answers == nil {
		return nil, ErrInvalidModuleAnswers
	}
	if service.database == nil {
		return nil, ErrMaterialPreparationUnavailable
	}
	var reviews []ExerciseReview
	err := service.database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var module topics.Module
		if err := loadReadyGeneratedModule(tx, moduleID, &module); err != nil {
			return err
		}
		var exercises []topics.Exercise
		if err := tx.Select("id", "type", "content", "answer_key", "explanation").
			Where("module_id = ?", module.ID).Order("position ASC").Find(&exercises).Error; err != nil {
			return err
		}
		var err error
		reviews, err = reviewModuleAnswers(exercises, answers)
		if err != nil {
			return err
		}
		if userID := requestUserID(ctx); userID > 0 {
			return saveModuleAttempt(ctx, tx, userID, module, exercises, answers, reviews)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reviews, nil
}

// reviewModuleAnswers индексирует присланные ответы по ID и строит разбор в
// порядке упражнений, включительно с пропущенными.
func reviewModuleAnswers(exercises []topics.Exercise, answers []ModuleAnswer) ([]ExerciseReview, error) {
	if len(answers) > len(exercises) {
		return nil, ErrInvalidModuleAnswers
	}
	byExercise := make(map[int64]ModuleAnswer, len(answers))
	for _, answer := range answers {
		if _, exists := byExercise[answer.ExerciseID]; exists || answer.ExerciseID <= 0 {
			return nil, ErrInvalidModuleAnswers
		}
		byExercise[answer.ExerciseID] = answer
	}
	items := make([]ExerciseReview, 0, len(exercises))
	for _, exercise := range exercises {
		item := ExerciseReview{ExerciseID: exercise.ID, Explanation: exercise.Explanation}
		if err := json.Unmarshal(exercise.AnswerKey, &item.AnswerKey); err != nil {
			return nil, err
		}
		status, err := checkExerciseAnswer(exercise, item.AnswerKey, byExercise[exercise.ID])
		if err != nil {
			return nil, err
		}
		item.Status = status
		items = append(items, item)
		delete(byExercise, exercise.ID)
	}
	// Любой остаток относится к неизвестному или чужому упражнению.
	if len(byExercise) != 0 {
		return nil, ErrInvalidModuleAnswers
	}
	return items, nil
}

type reviewOption struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func checkExerciseAnswer(exercise topics.Exercise, key reviewKey, answer ModuleAnswer) (string, error) {
	var content struct {
		Format   string         `json:"format"`
		Options  []reviewOption `json:"options"`
		WordBank []reviewOption `json:"word_bank"`
	}
	if err := json.Unmarshal(exercise.Content, &content); err != nil {
		return "", err
	}
	if answer.ChoiceID != nil && content.Format != "single_choice" ||
		answer.Pairs != nil && content.Format != "matching" ||
		answer.TokenIDs != nil && content.Format != "word_order" ||
		answer.Text != nil && content.Format != "free_text" {
		return "", ErrInvalidModuleAnswers
	}
	switch content.Format {
	case "single_choice":
		if answer.ChoiceID == nil || *answer.ChoiceID == "" {
			return "skipped", nil
		}
		if !slices.ContainsFunc(content.Options, func(option reviewOption) bool { return option.ID == *answer.ChoiceID }) {
			return "", ErrInvalidModuleAnswers
		}
		return reviewStatus(*answer.ChoiceID == key.CorrectChoiceID), nil
	case "matching":
		if len(answer.Pairs) == 0 {
			return "skipped", nil
		}
		return checkMatching(key.Pairs, answer.Pairs)
	case "word_order":
		if len(answer.TokenIDs) == 0 {
			return "skipped", nil
		}
		return checkWordOrder(content.WordBank, key.TokenIDs, answer.TokenIDs)
	case "free_text":
		if answer.Text == nil {
			return "skipped", nil
		}
		if !utf8.ValidString(*answer.Text) || strings.ContainsRune(*answer.Text, 0) || utf8.RuneCountInString(*answer.Text) > 10000 {
			return "", ErrInvalidModuleAnswers
		}
		if strings.TrimSpace(*answer.Text) == "" {
			return "skipped", nil
		}
		// Открытый ответ ученик сверяет с критериями. Статус не зависит от текста ключа.
		return "self_review", nil
	default:
		return "", errors.New("unsupported stored exercise format")
	}
}

func checkMatching(expected, submitted []AnswerPair) (string, error) {
	// Полный ключ перечисляет каждый допустимый ID с обеих сторон. После проверки
	// пары удаляем оба ID, чтобы отклонить их повторное использование.
	rights := make(map[string]bool, len(expected))
	pairs := make(map[string]string, len(expected))
	for _, pair := range expected {
		rights[pair.RightID] = true
		pairs[pair.LeftID] = pair.RightID
	}
	correct := len(submitted) == len(expected)
	for _, pair := range submitted {
		expectedRight, exists := pairs[pair.LeftID]
		if !exists || !rights[pair.RightID] {
			return "", ErrInvalidModuleAnswers
		}
		correct = correct && pair.RightID == expectedRight
		delete(pairs, pair.LeftID)
		delete(rights, pair.RightID)
	}
	return reviewStatus(correct), nil
}

func checkWordOrder(bank []reviewOption, expected, submitted []string) (string, error) {
	words := make(map[string]string, len(bank))
	for _, token := range bank {
		words[token.ID] = token.Text
	}
	seen := make(map[string]bool, len(bank))
	correct := len(submitted) == len(expected)
	for index, id := range submitted {
		word, exists := words[id]
		if !exists || seen[id] {
			return "", ErrInvalidModuleAnswers
		}
		seen[id] = true
		// Разные фишки с одинаковой надписью в готовом предложении взаимозаменяемы.
		correct = correct && word == words[expected[index]]
	}
	return reviewStatus(correct), nil
}

func reviewStatus(correct bool) string {
	if correct {
		return "correct"
	}
	return "incorrect"
}
