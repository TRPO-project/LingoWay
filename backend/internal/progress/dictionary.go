package progress

import (
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
)

// WordStatus описывает текущий статус освоения слова в личном словаре.
type WordStatus string

const (
	WordStatusNew         WordStatus = "new"
	WordStatusLearning    WordStatus = "learning"
	WordStatusMastered    WordStatus = "mastered"
	WordStatusNeedsReview WordStatus = "needs_review"

	// MasteredMinRepetitions и MasteredMinStabilityDays задают порог перехода слова в mastered.
	// После 3 последовательных верных ответов stability_days достигает 12 дней (3 -> 6 -> 12).
	MasteredMinRepetitions   = 3
	MasteredMinStabilityDays = 12.0

	maxExampleLength = 500
	maxNoteLength    = 500

	DefaultReviewQueueLimit = 10
	MaxReviewQueueLimit     = 50
)

var validWordStatuses = map[WordStatus]bool{
	WordStatusNew:         true,
	WordStatusLearning:    true,
	WordStatusMastered:    true,
	WordStatusNeedsReview: true,
}

// IsValidWordStatus проверяет, входит ли строка в допустимые статусы слова.
func IsValidWordStatus(value WordStatus) bool {
	return validWordStatuses[value]
}

// ComputeWordStatus вычисляет статус освоения слова на основе счётчиков и текущей сохранности.
func ComputeWordStatus(correctCount, repetitions int, stabilityDays float64, mem MemoryState) WordStatus {
	if correctCount <= 0 {
		return WordStatusNew
	}
	if repetitions <= 0 || mem.NeedsReview {
		return WordStatusNeedsReview
	}
	if repetitions >= MasteredMinRepetitions && stabilityDays >= MasteredMinStabilityDays {
		return WordStatusMastered
	}
	return WordStatusLearning
}

// DictionarySummary содержит сводку личного словаря по статусам, уровням и забывчивости.
type DictionarySummary struct {
	TotalWords                   int
	ByStatus                     map[WordStatus]int
	ByLevel                      map[models.CEFRLevel]int
	DueForReview                 int
	AverageRetention             float64
	AverageForgettingCoefficient float64
}

// ReviewQueueFilter задаёт параметры выборки очереди повторения.
type ReviewQueueFilter struct {
	Levels   []models.CEFRLevel
	TopicIDs []int64
	Limit    int
}

// ReviewQueueResult возвращает слова для повторения и общее число слов, требующих повторения.
type ReviewQueueResult struct {
	Items    []WordView
	TotalDue int
}

// WordPatch задаёт частичное редактирование карточки слова.
// Флаги *Set позволяют различать «поле не передано» и «очистить поле (null)».
type WordPatch struct {
	TranslationSet     bool
	Translation        *string
	DefinitionSet      bool
	Definition         *string
	ExampleSentenceSet bool
	ExampleSentence    *string
	NoteSet            bool
	Note               *string
	LevelSet           bool
	Level              models.CEFRLevel
	TopicIDSet         bool
	TopicID            *int64
}

// Normalize проверяет поля PATCH /api/me/dictionary/words/{id}.
func (p *WordPatch) Normalize() error {
	if !p.TranslationSet && !p.DefinitionSet && !p.ExampleSentenceSet && !p.NoteSet && !p.LevelSet && !p.TopicIDSet {
		return invalid("Не переданы поля для обновления.")
	}
	if p.TranslationSet {
		v, err := normalizeOptionalText("translation", p.Translation, maxTranslationLength)
		if err != nil {
			return err
		}
		p.Translation = v
	}
	if p.DefinitionSet {
		v, err := normalizeOptionalText("definition", p.Definition, maxDefinitionLength)
		if err != nil {
			return err
		}
		p.Definition = v
	}
	if p.ExampleSentenceSet {
		v, err := normalizeOptionalText("example_sentence", p.ExampleSentence, maxExampleLength)
		if err != nil {
			return err
		}
		p.ExampleSentence = v
	}
	if p.NoteSet {
		v, err := normalizeOptionalText("note", p.Note, maxNoteLength)
		if err != nil {
			return err
		}
		p.Note = v
	}
	if p.LevelSet && !validLevels[p.Level] {
		return invalid("level: допустимы A1, A2, B1, B2, C1, C2.")
	}
	if p.TopicIDSet && p.TopicID != nil && *p.TopicID < 1 {
		return invalid("topic_id: должно быть положительным числом.")
	}
	return nil
}

// CalculateDictionarySummary вычисляет статистику личного словаря по статусам и уровням.
func CalculateDictionarySummary(words []users.UserDictionaryWord, now time.Time) DictionarySummary {
	byStatus := map[WordStatus]int{
		WordStatusNew:         0,
		WordStatusLearning:    0,
		WordStatusMastered:    0,
		WordStatusNeedsReview: 0,
	}
	byLevel := map[models.CEFRLevel]int{
		models.LevelA1: 0,
		models.LevelA2: 0,
		models.LevelB1: 0,
		models.LevelB2: 0,
		models.LevelC1: 0,
		models.LevelC2: 0,
	}

	var totalRetention float64
	dueForReview := 0

	for _, word := range words {
		mem := ComputeMemoryState(word.Repetitions, word.StabilityDays, word.LastReviewedAt, now)
		status := ComputeWordStatus(word.CorrectCount, word.Repetitions, word.StabilityDays, mem)
		byStatus[status]++
		if _, ok := byLevel[word.Level]; ok {
			byLevel[word.Level]++
		}
		totalRetention += mem.Retention
		if mem.NeedsReview {
			dueForReview++
		}
	}

	summary := DictionarySummary{
		TotalWords:   len(words),
		ByStatus:     byStatus,
		ByLevel:      byLevel,
		DueForReview: dueForReview,
	}
	if len(words) > 0 {
		avgRet := totalRetention / float64(len(words))
		summary.AverageRetention = round4(avgRet)
		summary.AverageForgettingCoefficient = round4(1.0 - avgRet)
	}
	return summary
}
