// Package placement реализует адаптивный Placement Test (A1–C2),
// сохранение результата в БД и совместимость с маршрутами OpenAPI.
package placement

import (
	"encoding/json"
	"math"
	"strings"

	"lingoway/internal/models"
)

const (
	// DefaultTotalQuestions — целевое число вопросов в адаптивном тесте.
	DefaultTotalQuestions = 10
	// InitialAbility — стартовая оценка уровня (2.0 соответствует B1).
	InitialAbility = 2.0
	minAbility     = 0.0
	maxAbility     = 5.0
)

var cefrScale = []models.CEFRLevel{
	models.LevelA1, // 0
	models.LevelA2, // 1
	models.LevelB1, // 2
	models.LevelB2, // 3
	models.LevelC1, // 4
	models.LevelC2, // 5
}

// LevelIndex возвращает числовой индекс уровня CEFR (A1=0 .. C2=5).
func LevelIndex(level models.CEFRLevel) int {
	for i, item := range cefrScale {
		if item == level {
			return i
		}
	}
	return 0
}

// LevelByIndex возвращает уровень CEFR по индексу с ограничением в [0, 5].
func LevelByIndex(index int) models.CEFRLevel {
	if index < 0 {
		return cefrScale[0]
	}
	if index >= len(cefrScale) {
		return cefrScale[len(cefrScale)-1]
	}
	return cefrScale[index]
}

// TargetLevelForAbility выбирает уровень следующего вопроса для текущей оценки способности.
func TargetLevelForAbility(ability float64) models.CEFRLevel {
	return LevelByIndex(int(math.Round(clampAbility(ability))))
}

// FinalLevelForAbility преобразует итоговую оценку способности [0..5] в уровень CEFR.
// Пороги откалиброваны под 1PL Rasch-обновление: ученик, стабильно решающий уровень L
// и ошибающийся на L+1, стабилизируется около L+0.5 и получает уровень L.
func FinalLevelForAbility(ability float64) models.CEFRLevel {
	v := clampAbility(ability)
	switch {
	case v < 0.7:
		return models.LevelA1
	case v < 1.7:
		return models.LevelA2
	case v < 2.7:
		return models.LevelB1
	case v < 3.7:
		return models.LevelB2
	case v < 4.7:
		return models.LevelC1
	default:
		return models.LevelC2
	}
}

// NextAbility обновляет оценку способности после ответа на вопрос уровня questionLevel
// по 1PL Rasch/Elo-модели: p = 1 / (1 + exp(-(ability - d))), next = ability + K * (y - p).
func NextAbility(currentAbility float64, questionLevel models.CEFRLevel, step int, isCorrect bool) float64 {
	d := float64(LevelIndex(questionLevel))
	expected := 1.0 / (1.0 + math.Exp(-(currentAbility - d)))
	outcome := 0.0
	if isCorrect {
		outcome = 1.0
	}
	k := stepLearningRate(step)
	return clampAbility(currentAbility + k*(outcome-expected))
}

func stepLearningRate(step int) float64 {
	switch {
	case step <= 2:
		return 1.6
	case step <= 5:
		return 1.2
	default:
		return 0.8
	}
}

func clampAbility(v float64) float64 {
	if v < minAbility {
		return minAbility
	}
	if v > maxAbility {
		return maxAbility
	}
	return v
}

// CandidateLevelsOrder возвращает порядок уровней от ближайшего к целевому
// на случай, если вопросы на точном уровне уже закончились.
func CandidateLevelsOrder(target models.CEFRLevel) []models.CEFRLevel {
	center := LevelIndex(target)
	result := make([]models.CEFRLevel, 0, len(cefrScale))
	result = append(result, cefrScale[center])
	for offset := 1; offset < len(cefrScale); offset++ {
		if center+offset < len(cefrScale) {
			result = append(result, cefrScale[center+offset])
		}
		if center-offset >= 0 {
			result = append(result, cefrScale[center-offset])
		}
	}
	return result
}

// ScoredAnswer описывает проверенный ответ для расчёта уровня в POST /api/placement-test/finish.
type ScoredAnswer struct {
	Level     models.CEFRLevel
	IsCorrect bool
}

// DetermineLevelFromAnswers вычисляет уровень CEFR по набору проверенных ответов.
// Если ответы охватывают несколько уровней, используется адаптивная Rasch-оценка;
// если все вопросы одного уровня (например, фиксированный модуль), уровень определяется
// относительно сложности модуля и процента верных ответов.
func DetermineLevelFromAnswers(items []ScoredAnswer) models.CEFRLevel {
	if len(items) == 0 {
		return models.LevelA1
	}
	firstLevel := items[0].Level
	multiLevel := false
	correct := 0
	for _, item := range items {
		if item.Level != firstLevel {
			multiLevel = true
		}
		if item.IsCorrect {
			correct++
		}
	}

	if multiLevel {
		ability := InitialAbility
		for i, item := range items {
			ability = NextAbility(ability, item.Level, i+1, item.IsCorrect)
		}
		return FinalLevelForAbility(ability)
	}

	percent := correct * 100 / len(items)
	baseIdx := LevelIndex(firstLevel)
	if firstLevel == models.LevelA1 {
		switch {
		case percent >= 80:
			return models.LevelB1
		case percent >= 50:
			return models.LevelA2
		default:
			return models.LevelA1
		}
	}
	switch {
	case percent >= 80:
		return LevelByIndex(baseIdx + 1)
	case percent >= 40:
		return firstLevel
	default:
		return LevelByIndex(baseIdx - 1)
	}
}

// SingleChoiceResponse — формат ответа пользователя на закрытый вопрос Placement Test.
type SingleChoiceResponse struct {
	Format   string `json:"format"`
	ChoiceID string `json:"choice_id"`
}

type singleChoiceContent struct {
	Format  string `json:"format"`
	Options []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"options"`
}

type singleChoiceAnswerKey struct {
	CorrectChoiceID string `json:"correct_choice_id"`
}

// CheckSingleChoiceAnswer проверяет, что ответ соответствует вариантам вопроса,
// и сравнивает choice_id с приватным answer_key.
func CheckSingleChoiceAnswer(content, answerKey models.JSON, response SingleChoiceResponse) (bool, error) {
	if strings.TrimSpace(response.Format) != "single_choice" {
		return false, invalid("response.format должен быть single_choice.")
	}
	choiceID := strings.TrimSpace(response.ChoiceID)
	if choiceID == "" {
		return false, invalid("response.choice_id обязателен.")
	}

	var parsedContent singleChoiceContent
	if err := json.Unmarshal(content, &parsedContent); err != nil {
		return false, err
	}
	optionExists := false
	for _, option := range parsedContent.Options {
		if option.ID == choiceID {
			optionExists = true
			break
		}
	}
	if !optionExists {
		return false, invalid("response.choice_id не соответствует вариантам вопроса.")
	}

	var parsedKey singleChoiceAnswerKey
	if err := json.Unmarshal(answerKey, &parsedKey); err != nil {
		return false, err
	}
	return choiceID == parsedKey.CorrectChoiceID, nil
}
