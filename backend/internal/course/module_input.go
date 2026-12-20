package course

import "lingoway/internal/models"

const (
	maxModuleTitle     = 120
	maxModuleTopics    = 3
	maxModuleExercises = 99
)

var levelOrder = []models.CEFRLevel{
	models.LevelA1, models.LevelA2, models.LevelB1, models.LevelB2, models.LevelC1, models.LevelC2,
}

// levelIndex возвращает номер уровня от A1 (0) до C2 (5) или -1 для неизвестного.
func levelIndex(level models.CEFRLevel) int {
	for index, candidate := range levelOrder {
		if candidate == level {
			return index
		}
	}
	return -1
}

// ModuleInput — данные для создания или полной замены модуля.
// ExerciseIDs задаёт порядок заданий в модуле.
type ModuleInput struct {
	Title       string
	LevelFrom   models.CEFRLevel
	LevelTo     models.CEFRLevel
	TopicIDs    []int64
	ExerciseIDs []int64
}

// Normalize обрезает пробелы и проверяет поля. Нарушение — *ValidationError.
// Существование тем и заданий и их совместимость проверяет сервис в транзакции.
func (in *ModuleInput) Normalize() error {
	var err error
	if in.Title, err = clean("title", in.Title, maxModuleTitle); err != nil {
		return err
	}
	from, to := levelIndex(in.LevelFrom), levelIndex(in.LevelTo)
	if from < 0 || to < 0 {
		return invalid("level_from, level_to: допустимы A1, A2, B1, B2, C1, C2.")
	}
	if to-from < 0 || to-from > 1 {
		return invalid("level_from, level_to: один уровень или два соседних, level_from не выше level_to.")
	}
	if err := checkIDs("topic_ids", in.TopicIDs, 1, maxModuleTopics); err != nil {
		return err
	}
	return checkIDs("exercise_ids", in.ExerciseIDs, 1, maxModuleExercises)
}

func checkIDs(field string, ids []int64, minCount, maxCount int) error {
	if len(ids) < minCount || len(ids) > maxCount {
		return invalid("%s: от %d до %d значений.", field, minCount, maxCount)
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id < 1 || seen[id] {
			return invalid("%s: положительные ID без повторов.", field)
		}
		seen[id] = true
	}
	return nil
}
