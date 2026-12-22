package users

// UserRole определяет базовые права пользователя; прогресс к роли не относится.
type UserRole string

const (
	RoleStudent UserRole = "student"
	RoleTeacher UserRole = "teacher"
	RoleAdmin   UserRole = "admin"
)

// LearningDifficulty задаёт желаемую сложность обучения в профиле пользователя.
type LearningDifficulty string

const (
	DifficultyAdaptive LearningDifficulty = "adaptive"
	DifficultyEasy     LearningDifficulty = "easy"
	DifficultyHard     LearningDifficulty = "hard"
)

// LanguageVariant задаёт предпочитаемый вариант английского языка.
type LanguageVariant string

const (
	LanguageVariantUS LanguageVariant = "US"
	LanguageVariantUK LanguageVariant = "UK"
)

// LearningGoal задаёт цель изучения английского из справочника экрана Topics & Goals.
type LearningGoal string

const (
	GoalTravel   LearningGoal = "travel"
	GoalWork     LearningGoal = "work"
	GoalStudy    LearningGoal = "study"
	GoalEveryday LearningGoal = "everyday"
	GoalExams    LearningGoal = "exams"
	GoalCulture  LearningGoal = "culture"
)
