// Package progress реализует личный словарь пользователя, расчёт коэффициента
// забывчивости (кривая Эббингауза) и прогресс по переходам уровней CEFR.
package progress

import (
	"math"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
)

const (
	// InitialStabilityDays — начальная сила памяти (в днях) после первого правильного ответа.
	// Через stability * ln(2) ≈ 2.08 дня сохранность R(t) опускается до порога повторения 0.5.
	InitialStabilityDays = 3.0
	// MinStabilityDays — минимальная сила памяти после ошибки.
	MinStabilityDays = 0.5
	// MaxStabilityDays — верхняя граница силы памяти (1 год).
	MaxStabilityDays = 365.0
	// StabilityGrowthFactor — множитель роста силы памяти при каждом верном повторении.
	StabilityGrowthFactor = 2.0
	// StabilityDecayFactor — множитель снижения силы памяти при ошибке.
	StabilityDecayFactor = 0.5
	// ReviewThreshold — порог сохранности R(t), ниже которого слово помечается к повторению.
	ReviewThreshold = 0.5

	// ForgettingFormula описывает формулу сохранности в памяти для ответа API.
	ForgettingFormula = "R(t) = exp(-t / stability_days)"
)

// LevelTransition описывает один переход между уровнями CEFR и целевое число слов.
type LevelTransition struct {
	FromLevel   models.CEFRLevel
	ToLevel     models.CEFRLevel
	TargetWords int
}

// LevelTransitions задаёт приближенные к CEFR пороги слов для каждого перехода.
// Слова уровня C2 дополнительно засчитываются в финальный переход C1 -> C2.
var LevelTransitions = []LevelTransition{
	{FromLevel: models.LevelA1, ToLevel: models.LevelA2, TargetWords: 500},
	{FromLevel: models.LevelA2, ToLevel: models.LevelB1, TargetWords: 1000},
	{FromLevel: models.LevelB1, ToLevel: models.LevelB2, TargetWords: 1500},
	{FromLevel: models.LevelB2, ToLevel: models.LevelC1, TargetWords: 2000},
	{FromLevel: models.LevelC1, ToLevel: models.LevelC2, TargetWords: 2500},
}

// MemoryState содержит вычисленное на момент now состояние памяти для слова.
type MemoryState struct {
	Retention             float64
	ForgettingCoefficient float64
	NeedsReview           bool
	NextReviewAt          time.Time
}

// ReviewState содержит обновлённые счётчики и параметры памяти после повторения/встречи со словом.
type ReviewState struct {
	Repetitions    int
	CorrectCount   int
	WrongCount     int
	StabilityDays  float64
	LastReviewedAt time.Time
}

// LevelProgress — прогресс по одному переходу (например, A1 -> A2).
type LevelProgress struct {
	FromLevel             models.CEFRLevel
	ToLevel               models.CEFRLevel
	TargetWords           int
	WordsTotal            int
	EffectiveWords        float64
	ProgressPercent       float64
	AverageRetention      float64
	ForgettingCoefficient float64
	WordsDueForReview     int
}

// ProgressSummary — общая сводка по личному словарю пользователя.
type ProgressSummary struct {
	TotalWords                   int
	EffectiveWords               float64
	AverageRetention             float64
	AverageForgettingCoefficient float64
	WordsDueForReview            int
}

// ProgressReport — полный результат расчёта прогресса по уровням.
type ProgressReport struct {
	Summary ProgressSummary
	Levels  []LevelProgress
}

// ComputeMemoryState вычисляет сохранность слова R(t) = exp(-t / S) и коэффициент забывчивости 1 - R(t).
// Если слово ещё не было отвечено верно (или последний ответ был неверным, repetitions == 0),
// его вклад в выученные слова равен 0, а слово сразу требует повторения.
func ComputeMemoryState(repetitions int, stabilityDays float64, lastReviewedAt, now time.Time) MemoryState {
	if repetitions <= 0 {
		return MemoryState{
			Retention:             0,
			ForgettingCoefficient: 1,
			NeedsReview:           true,
			NextReviewAt:          now.UTC(),
		}
	}
	if stabilityDays <= 0 {
		stabilityDays = MinStabilityDays
	}
	elapsedDays := now.Sub(lastReviewedAt).Hours() / 24.0
	if elapsedDays < 0 {
		elapsedDays = 0
	}
	retention := math.Exp(-elapsedDays / stabilityDays)
	if retention > 1 {
		retention = 1
	} else if retention < 0 {
		retention = 0
	}
	forgetting := 1.0 - retention
	if forgetting < 0 {
		forgetting = 0
	} else if forgetting > 1 {
		forgetting = 1
	}
	halfLifeDuration := time.Duration(stabilityDays * math.Ln2 * 24.0 * float64(time.Hour))
	return MemoryState{
		Retention:             retention,
		ForgettingCoefficient: forgetting,
		NeedsReview:           retention < ReviewThreshold,
		NextReviewAt:          lastReviewedAt.UTC().Add(halfLifeDuration),
	}
}

// NewReviewState создаёт начальное состояние памяти при первом добавлении слова.
func NewReviewState(isCorrect bool, now time.Time) ReviewState {
	ts := now.UTC()
	if isCorrect {
		return ReviewState{
			Repetitions:    1,
			CorrectCount:   1,
			WrongCount:     0,
			StabilityDays:  InitialStabilityDays,
			LastReviewedAt: ts,
		}
	}
	return ReviewState{
		Repetitions:    0,
		CorrectCount:   0,
		WrongCount:     1,
		StabilityDays:  MinStabilityDays,
		LastReviewedAt: ts,
	}
}

// ApplyReview пересчитывает счётчики и силу памяти существующего слова после повторения.
func ApplyReview(current ReviewState, isCorrect bool, now time.Time) ReviewState {
	next := current
	next.LastReviewedAt = now.UTC()
	if next.StabilityDays <= 0 {
		next.StabilityDays = MinStabilityDays
	}
	if isCorrect {
		next.CorrectCount++
		if next.Repetitions <= 0 {
			next.Repetitions = 1
			next.StabilityDays = math.Max(InitialStabilityDays, next.StabilityDays*StabilityGrowthFactor)
		} else {
			next.Repetitions++
			next.StabilityDays = math.Min(MaxStabilityDays, next.StabilityDays*StabilityGrowthFactor)
		}
		if next.StabilityDays > MaxStabilityDays {
			next.StabilityDays = MaxStabilityDays
		}
		return next
	}

	next.WrongCount++
	next.Repetitions = 0
	next.StabilityDays = math.Max(MinStabilityDays, next.StabilityDays*StabilityDecayFactor)
	return next
}

// transitionIndexForLevel определяет, в какой переход CEFR засчитывается слово данного уровня.
func transitionIndexForLevel(level models.CEFRLevel) int {
	switch level {
	case models.LevelA1:
		return 0
	case models.LevelA2:
		return 1
	case models.LevelB1:
		return 2
	case models.LevelB2:
		return 3
	case models.LevelC1, models.LevelC2:
		return 4
	default:
		return -1
	}
}

// CalculateLevelProgress агрегирует слова личного словаря по переходам A1-A2 .. C1-C2
// с учётом текущей сохранности R(t) каждого слова.
func CalculateLevelProgress(words []users.UserDictionaryWord, now time.Time) ProgressReport {
	type bucket struct {
		total      int
		retention  float64
		dueForRev  int
	}
	buckets := make([]bucket, len(LevelTransitions))
	var totalWords int
	var totalRetention float64
	var totalDue int

	for _, word := range words {
		idx := transitionIndexForLevel(word.Level)
		if idx < 0 {
			continue
		}
		mem := ComputeMemoryState(word.Repetitions, word.StabilityDays, word.LastReviewedAt, now)
		buckets[idx].total++
		buckets[idx].retention += mem.Retention
		if mem.NeedsReview {
			buckets[idx].dueForRev++
		}
		totalWords++
		totalRetention += mem.Retention
		if mem.NeedsReview {
			totalDue++
		}
	}

	levels := make([]LevelProgress, len(LevelTransitions))
	for i, tr := range LevelTransitions {
		b := buckets[i]
		pct := 0.0
		if tr.TargetWords > 0 && b.retention > 0 {
			pct = (b.retention / float64(tr.TargetWords)) * 100.0
			if pct > 100.0 {
				pct = 100.0
			}
		}
		avgRet := 0.0
		avgForget := 0.0
		if b.total > 0 {
			avgRet = b.retention / float64(b.total)
			avgForget = 1.0 - avgRet
		}
		levels[i] = LevelProgress{
			FromLevel:             tr.FromLevel,
			ToLevel:               tr.ToLevel,
			TargetWords:           tr.TargetWords,
			WordsTotal:            b.total,
			EffectiveWords:        round2(b.retention),
			ProgressPercent:       round2(pct),
			AverageRetention:      round4(avgRet),
			ForgettingCoefficient: round4(avgForget),
			WordsDueForReview:     b.dueForRev,
		}
	}

	summary := ProgressSummary{
		TotalWords:        totalWords,
		EffectiveWords:    round2(totalRetention),
		WordsDueForReview: totalDue,
	}
	if totalWords > 0 {
		avgRet := totalRetention / float64(totalWords)
		summary.AverageRetention = round4(avgRet)
		summary.AverageForgettingCoefficient = round4(1.0 - avgRet)
	}

	return ProgressReport{
		Summary: summary,
		Levels:  levels,
	}
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}
