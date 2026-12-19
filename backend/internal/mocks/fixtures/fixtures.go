// Package fixtures содержит мок-уроки, тесты и Placement Test.
// На реальном бэкенде уроки и тесты должны лежать в программе обучения,
// а вопросы - в обычных Module и Exercise. Здесь это временные данные
// с зарезервированными ID, пока бэкенд не умеет создавать такие модули сам.
package fixtures

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed modules.json exercises.json lessons.json
var fixtureFiles embed.FS

type Module struct {
	ID         int64  `json:"id"`
	TopicID    int64  `json:"topic_id"`
	Title      string `json:"title"`
	Difficulty string `json:"difficulty"`
}

type Exercise struct {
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

type Lesson struct {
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
	modules          []Module
	exercises        []Exercise
	lessons          []Lesson
	exercisesByID    map[int64]Exercise
	lessonsByID      map[int64]Lesson
	exerciseByModule map[int64][]Exercise
)

func init() {
	if err := load("modules.json", &modules); err != nil {
		panic(err)
	}
	if err := load("exercises.json", &exercises); err != nil {
		panic(err)
	}
	if err := load("lessons.json", &lessons); err != nil {
		panic(err)
	}

	exercisesByID = make(map[int64]Exercise, len(exercises))
	exerciseByModule = make(map[int64][]Exercise)
	for _, exercise := range exercises {
		exercisesByID[exercise.ID] = exercise
		exerciseByModule[exercise.ModuleID] = append(exerciseByModule[exercise.ModuleID], exercise)
	}
	lessonsByID = make(map[int64]Lesson, len(lessons))
	for _, lesson := range lessons {
		lessonsByID[lesson.ID] = lesson
	}
}

func load(name string, target any) error {
	data, err := fixtureFiles.ReadFile(name)
	if err != nil {
		return fmt.Errorf("read fixture %s: %w", name, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("decode fixture %s: %w", name, err)
	}
	return nil
}

func Modules() []Module {
	return modules
}

func Exercises() []Exercise {
	return exercises
}

func Lessons() []Lesson {
	return lessons
}

func ExerciseByID(id int64) (Exercise, bool) {
	exercise, ok := exercisesByID[id]
	return exercise, ok
}

func LessonByID(id int64) (Lesson, bool) {
	lesson, ok := lessonsByID[id]
	return lesson, ok
}

func ModuleExercises(moduleID int64) []Exercise {
	return exerciseByModule[moduleID]
}

func ExerciseCount(moduleID int64) int {
	return len(exerciseByModule[moduleID])
}
