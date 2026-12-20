package placement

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

var (
	placementModules   []fixtureModule
	placementExercises []fixtureExercise
)

func init() {
	if err := json.Unmarshal(modulesJSON, &placementModules); err != nil {
		panic(fmt.Errorf("decode placement modules fixture: %w", err))
	}
	if err := json.Unmarshal(exercisesJSON, &placementExercises); err != nil {
		panic(fmt.Errorf("decode placement exercises fixture: %w", err))
	}

	byModule := make(map[int64][]fixtureExercise)
	for _, exercise := range placementExercises {
		byModule[exercise.ModuleID] = append(byModule[exercise.ModuleID], exercise)
	}
	modules := make([]mocks.FixtureModule, 0, len(placementModules))
	for _, module := range placementModules {
		moduleExercises := make([]mocks.FixtureExercise, 0, len(byModule[module.ID]))
		for _, exercise := range byModule[module.ID] {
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

func placementExerciseIDs() map[int64]bool {
	ids := make(map[int64]bool, len(placementExercises))
	for _, exercise := range placementExercises {
		if exercise.ModuleID == placementModuleID {
			ids[exercise.ID] = true
		}
	}
	return ids
}
