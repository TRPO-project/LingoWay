package mocks

import "sync"

// FixtureModule описывает модуль, который мок записывает в таблицы modules и exercises.
type FixtureModule struct {
	ID         int64
	TopicID    int64
	Title      string
	Difficulty string
	Exercises  []FixtureExercise
}

// FixtureExercise описывает упражнение мок-модуля.
type FixtureExercise struct {
	ID           int64
	ModuleID     int64
	Position     int
	Type         string
	Instruction  string
	QuestionText string
	Content      map[string]any
	AnswerKey    map[string]any
	Explanation  string
}

var fixtureRegistry = struct {
	sync.Mutex
	modules []FixtureModule
	byID    map[int64]FixtureExercise
}{
	byID: map[int64]FixtureExercise{},
}

// RegisterFixtureModules сохраняет данные из пакетов страниц для сидирования и
// проверки ответов. Пакеты страниц вызывают её в init().
func RegisterFixtureModules(modules ...FixtureModule) {
	fixtureRegistry.Lock()
	defer fixtureRegistry.Unlock()
	for _, module := range modules {
		fixtureRegistry.modules = append(fixtureRegistry.modules, module)
		for _, exercise := range module.Exercises {
			fixtureRegistry.byID[exercise.ID] = exercise
		}
	}
}

func registeredFixtureModules() []FixtureModule {
	fixtureRegistry.Lock()
	defer fixtureRegistry.Unlock()
	return append([]FixtureModule(nil), fixtureRegistry.modules...)
}

// FixtureExerciseByID возвращает упражнение из любого зарегистрированного мок-модуля.
func FixtureExerciseByID(id int64) (FixtureExercise, bool) {
	fixtureRegistry.Lock()
	defer fixtureRegistry.Unlock()
	exercise, ok := fixtureRegistry.byID[id]
	return exercise, ok
}
