package lesson

import (
	_ "embed"
	"encoding/json"
	"fmt"

	"lingoway/internal/mocks"
)

//go:embed fixtures/modules.json
var modulesJSON []byte

//go:embed fixtures/exercises.json
var exercisesJSON []byte

//go:embed fixtures/lessons.json
var lessonsJSON []byte

type fixtureModule struct {
	ID         int64  `json:"id"`
	TopicID    int64  `json:"topic_id"`
	Title      string `json:"title"`
	Difficulty string `json:"difficulty"`
}

type fixtureExercise struct {
	ID           int64          `json:"id"`
	ModuleID     int64          `json:"module_id"`
	Position     int            `json:"position"`
	Type         string         `json:"type"`
	Instruction  string         `json:"instruction"`
	QuestionText string         `json:"question_text"`
	Content      map[string]any `json:"content"`
	AnswerKey    map[string]any `json:"answer_key"`
	Explanation  string         `json:"explanation"`
}

type VocabularyItem struct {
	Word        string `json:"word"`
	Translation string `json:"translation"`
	Example     string `json:"example,omitempty"`
}

type fixtureLesson struct {
	ID         int64            `json:"id"`
	Title      string           `json:"title"`
	TopicID    int64            `json:"topic_id"`
	TopicName  string           `json:"topic_name"`
	Difficulty string           `json:"difficulty"`
	ModuleID   int64            `json:"module_id"`
	Theory     []string         `json:"theory"`
	Vocabulary []VocabularyItem `json:"vocabulary"`
}

var (
	lessonModules     []fixtureModule
	lessonExercises   []fixtureExercise
	lessonData        []fixtureLesson
	exercisesByModule map[int64][]fixtureExercise
	lessonsByID       map[int64]fixtureLesson
)

func init() {
	if err := json.Unmarshal(modulesJSON, &lessonModules); err != nil {
		panic(fmt.Errorf("decode lesson modules fixture: %w", err))
	}
	if err := json.Unmarshal(exercisesJSON, &lessonExercises); err != nil {
		panic(fmt.Errorf("decode lesson exercises fixture: %w", err))
	}
	if err := json.Unmarshal(lessonsJSON, &lessonData); err != nil {
		panic(fmt.Errorf("decode lesson fixture: %w", err))
	}

	exercisesByModule = make(map[int64][]fixtureExercise)
	for _, exercise := range lessonExercises {
		exercisesByModule[exercise.ModuleID] = append(exercisesByModule[exercise.ModuleID], exercise)
	}
	lessonsByID = make(map[int64]fixtureLesson, len(lessonData))
	for _, lesson := range lessonData {
		lessonsByID[lesson.ID] = lesson
	}

	modules := make([]mocks.FixtureModule, 0, len(lessonModules))
	for _, module := range lessonModules {
		moduleExercises := make([]mocks.FixtureExercise, 0, len(exercisesByModule[module.ID]))
		for _, exercise := range exercisesByModule[module.ID] {
			moduleExercises = append(moduleExercises, mocks.FixtureExercise{
				ID:           exercise.ID,
				ModuleID:     exercise.ModuleID,
				Position:     exercise.Position,
				Type:         exercise.Type,
				Instruction:  exercise.Instruction,
				QuestionText: exercise.QuestionText,
				Content:      exercise.Content,
				AnswerKey:    exercise.AnswerKey,
				Explanation:  exercise.Explanation,
			})
		}
		modules = append(modules, mocks.FixtureModule{
			ID:         module.ID,
			TopicID:    module.TopicID,
			Title:      module.Title,
			Difficulty: module.Difficulty,
			Exercises:  moduleExercises,
		})
	}
	mocks.RegisterFixtureModules(modules...)
}

func lessonByID(id int64) (fixtureLesson, bool) {
	lesson, ok := lessonsByID[id]
	return lesson, ok
}

func exerciseCount(moduleID int64) int {
	return len(exercisesByModule[moduleID])
}
