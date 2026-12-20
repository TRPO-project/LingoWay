// Package dashboard агрегирует реальные данные пользователя для главного экрана:
// серию занятий, недельный прогресс, выученные слова, минуты, текущий урок и шаги на сегодня.
package dashboard

import (
	"fmt"
	"math"
	"slices"
	"time"

	"lingoway/internal/models"
)

const (
	sessionGapLimit         = 10 * time.Minute
	sessionStartMinutes     = 2.0
	weeklyStatusMarginPct   = 15
	maxTodayActions         = 3
)

// Streak хранит текущую серию активных дней и признак активности сегодня (0 или 1).
type Streak struct {
	Days  int
	Today int
}

// WeeklyProgress хранит процент выполнения недельной цели и статус: on_track, ahead или behind.
type WeeklyProgress struct {
	Percent int
	Status  string
}

// WordsLearned хранит число выученных слов всего и за текущую неделю.
type WordsLearned struct {
	Total    int
	ThisWeek int
}

// Minutes хранит оценочное число минут обучения всего и за текущую неделю.
type Minutes struct {
	Total    int
	ThisWeek int
}

// ContinueLearning описывает текущий активный урок программы пользователя.
type ContinueLearning struct {
	LessonID     int64
	Unit         string
	UnitTitle    string
	LessonNumber int
	LessonCount  int
	Title        string
	Skills       []string
}

// TodayAction описывает одно рекомендованное действие на сегодня.
type TodayAction struct {
	ID    string
	Kind  string
	Title string
	Href  string
}

// Overview — полная сводка дашборда пользователя.
type Overview struct {
	Streak           Streak
	WeeklyProgress   WeeklyProgress
	WordsLearned     WordsLearned
	Minutes          Minutes
	ContinueLearning *ContinueLearning
	TodayActions     []TodayAction
}

// StartOfISOWeek возвращает понедельник 00:00:00 UTC текущей недели.
func StartOfISOWeek(now time.Time) time.Time {
	utc := now.UTC()
	daysSinceMonday := (int(utc.Weekday()) + 6) % 7 // Mon=0 .. Sun=6
	monday := utc.AddDate(0, 0, -daysSinceMonday)
	return time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, time.UTC)
}

// StartOfUTCDay возвращает начало текущих суток в UTC.
func StartOfUTCDay(now time.Time) time.Time {
	utc := now.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
}

// CalculateStreak считает длину текущей серии дней с активностью.
// Если сегодня уже была активность — today=1 и серия считается от сегодня назад.
// Если сегодня активности ещё не было, но была вчера — серия сохраняется (today=0).
func CalculateStreak(timestamps []time.Time, now time.Time) Streak {
	if len(timestamps) == 0 {
		return Streak{}
	}
	activeDays := make(map[string]bool, len(timestamps))
	for _, ts := range timestamps {
		if ts.IsZero() {
			continue
		}
		activeDays[ts.UTC().Format("2006-01-02")] = true
	}

	todayDate := StartOfUTCDay(now)
	todayKey := todayDate.Format("2006-01-02")
	yesterdayDate := todayDate.AddDate(0, 0, -1)
	yesterdayKey := yesterdayDate.Format("2006-01-02")

	var cursor time.Time
	todayCount := 0
	switch {
	case activeDays[todayKey]:
		cursor = todayDate
		todayCount = 1
	case activeDays[yesterdayKey]:
		cursor = yesterdayDate
	default:
		return Streak{Days: 0, Today: 0}
	}

	days := 0
	for activeDays[cursor.Format("2006-01-02")] {
		days++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return Streak{Days: days, Today: todayCount}
}

// EstimateMinutes оценивает суммарное время занятий в минутах по меткам активности:
// события с паузой <= 10 минут объединяются в одну учебную сессию (база 2 мин на старт
// сессии плюс фактический интервал между событиями).
func EstimateMinutes(timestamps []time.Time) int {
	valid := make([]time.Time, 0, len(timestamps))
	for _, ts := range timestamps {
		if !ts.IsZero() {
			valid = append(valid, ts.UTC())
		}
	}
	if len(valid) == 0 {
		return 0
	}
	slices.SortFunc(valid, func(a, b time.Time) int {
		return a.Compare(b)
	})

	totalMinutes := sessionStartMinutes
	for i := 1; i < len(valid); i++ {
		gap := valid[i].Sub(valid[i-1])
		if gap <= sessionGapLimit {
			totalMinutes += gap.Minutes()
		} else {
			totalMinutes += sessionStartMinutes
		}
	}
	return int(math.Round(totalMinutes))
}

// CalculateWeeklyProgress считает процент выполнения недельной цели и статус темпа.
func CalculateWeeklyProgress(minutesThisWeek, weeklyGoalMinutes int, now time.Time) WeeklyProgress {
	if weeklyGoalMinutes <= 0 {
		weeklyGoalMinutes = 30
	}
	if minutesThisWeek < 0 {
		minutesThisWeek = 0
	}
	percent := (minutesThisWeek*100 + weeklyGoalMinutes/2) / weeklyGoalMinutes
	if percent > 100 {
		percent = 100
	}

	dayOfWeek := (int(now.UTC().Weekday())+6)%7 + 1 // Mon=1 .. Sun=7
	expectedPercent := (dayOfWeek * 100) / 7

	status := "on_track"
	switch {
	case percent >= 100 || percent >= expectedPercent+weeklyStatusMarginPct:
		status = "ahead"
	case percent+weeklyStatusMarginPct < expectedPercent:
		status = "behind"
	}
	return WeeklyProgress{
		Percent: percent,
		Status:  status,
	}
}

// SkillsFromExerciseTypes переводит типы заданий модуля в читаемые названия навыков.
func SkillsFromExerciseTypes(exerciseTypes []models.ExerciseType) []string {
	hasVocab := false
	hasGrammar := false
	for _, t := range exerciseTypes {
		switch t {
		case models.ExerciseVocabularyGap,
			models.ExerciseVocabularyMatchingTranslation,
			models.ExerciseVocabularyMatchingDefinition,
			models.ExerciseVocabularyContextChoice:
			hasVocab = true
		case models.ExerciseGrammarBrackets,
			models.ExerciseGrammarTense,
			models.ExerciseGrammarWordOrder:
			hasGrammar = true
		}
	}
	skills := make([]string, 0, 2)
	if hasVocab {
		skills = append(skills, "Лексика")
	}
	if hasGrammar {
		skills = append(skills, "Грамматика")
	}
	return skills
}

// TodayActionsInput содержит данные для формирования списка «Сегодня / Следующие шаги».
type TodayActionsInput struct {
	ContinueLearning   *ContinueLearning
	DailyTaskCompleted bool
	DueWordsCount      int
	MinutesToday       int
	DailyGoalMinutes   int
	HasTopics          bool
}

// BuildTodayActions собирает до 3 актуальных действий на основе текущего состояния ученика.
func BuildTodayActions(input TodayActionsInput) []TodayAction {
	actions := make([]TodayAction, 0, maxTodayActions)

	if !input.DailyTaskCompleted {
		actions = append(actions, TodayAction{
			ID:    "daily-task",
			Kind:  "daily_task",
			Title: "Пройти задание дня",
			Href:  "/practice",
		})
	}

	if input.ContinueLearning != nil && len(actions) < maxTodayActions {
		actions = append(actions, TodayAction{
			ID:    fmt.Sprintf("lesson-%d", input.ContinueLearning.LessonID),
			Kind:  "lesson",
			Title: fmt.Sprintf("Продолжить: %s", input.ContinueLearning.Title),
			Href:  fmt.Sprintf("/lessons/%d", input.ContinueLearning.LessonID),
		})
	} else if input.ContinueLearning == nil && len(actions) < maxTodayActions {
		actions = append(actions, TodayAction{
			ID:    "program-start",
			Kind:  "program",
			Title: "Собрать программу обучения",
			Href:  "/program",
		})
	}

	if input.DueWordsCount > 0 && len(actions) < maxTodayActions {
		actions = append(actions, TodayAction{
			ID:    fmt.Sprintf("review-%d", input.DueWordsCount),
			Kind:  "review",
			Title: fmt.Sprintf("Повторить %d %s", input.DueWordsCount, wordPluralRU(input.DueWordsCount)),
			Href:  "/progress",
		})
	}

	if input.DailyGoalMinutes > 0 && input.MinutesToday < input.DailyGoalMinutes && len(actions) < maxTodayActions {
		remaining := input.DailyGoalMinutes - input.MinutesToday
		actions = append(actions, TodayAction{
			ID:    fmt.Sprintf("daily-goal-%d", remaining),
			Kind:  "practice",
			Title: fmt.Sprintf("Ещё %d мин до дневной цели", remaining),
			Href:  "/practice",
		})
	}

	if !input.HasTopics && len(actions) < maxTodayActions {
		actions = append(actions, TodayAction{
			ID:    "choose-topics",
			Kind:  "topics",
			Title: "Выбрать темы обучения",
			Href:  "/topics",
		})
	}

	return actions
}

func wordPluralRU(n int) string {
	mod10 := n % 10
	mod100 := n % 100
	if mod10 == 1 && mod100 != 11 {
		return "слово"
	}
	if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
		return "слова"
	}
	return "слов"
}
