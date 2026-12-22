package dashboard

import (
	"context"
	"errors"
	"fmt"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/profile"
	"lingoway/internal/progress"

	"gorm.io/gorm"
)

// Service собирает данные дашборда из реальных таблиц профиля, программы, попыток и словаря.
type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service {
	return &Service{
		db:  db,
		now: func() time.Time { return time.Now().UTC() },
	}
}

// GetOverview возвращает сводку дашборда для текущего пользователя.
// Работает и для нового пользователя без выбранных тем, программы и пройденного Placement Test.
func (s *Service) GetOverview(ctx context.Context, userID int64) (Overview, error) {
	db := s.db.WithContext(ctx)
	now := s.now()
	weekStart := StartOfISOWeek(now)
	dayStart := StartOfUTCDay(now)

	dailyGoal, weeklyGoal, err := loadGoals(db, userID)
	if err != nil {
		return Overview{}, err
	}

	timestamps, err := loadActivityTimestamps(db, userID)
	if err != nil {
		return Overview{}, err
	}
	var weekTimestamps, todayTimestamps []time.Time
	for _, ts := range timestamps {
		if !ts.Before(weekStart) {
			weekTimestamps = append(weekTimestamps, ts)
		}
		if !ts.Before(dayStart) {
			todayTimestamps = append(todayTimestamps, ts)
		}
	}

	streak := CalculateStreak(timestamps, now)
	minutesTotal := EstimateMinutes(timestamps)
	minutesThisWeek := EstimateMinutes(weekTimestamps)
	minutesToday := EstimateMinutes(todayTimestamps)
	weeklyProgress := CalculateWeeklyProgress(minutesThisWeek, weeklyGoal, now)

	wordsLearned, dueWords, err := loadDictionaryStats(db, userID, weekStart, now)
	if err != nil {
		return Overview{}, err
	}

	continueLearning, err := loadContinueLearning(db, userID)
	if err != nil {
		return Overview{}, err
	}

	var topicCount int64
	if err := db.Model(&topics.UserTopic{}).Where("user_id = ?", userID).Count(&topicCount).Error; err != nil {
		return Overview{}, fmt.Errorf("count user topics: %w", err)
	}

	var completedDailyCount int64
	if err := db.Model(&topics.DailyTask{}).
		Where("user_id = ? AND task_date = ? AND status = ?", userID, dayStart, string(topics.DailyTaskCompleted)).
		Count(&completedDailyCount).Error; err != nil {
		return Overview{}, fmt.Errorf("check daily task completion: %w", err)
	}

	todayActions := BuildTodayActions(TodayActionsInput{
		ContinueLearning:   continueLearning,
		DailyTaskCompleted: completedDailyCount > 0,
		DueWordsCount:      dueWords,
		MinutesToday:       minutesToday,
		DailyGoalMinutes:   dailyGoal,
		HasTopics:          topicCount > 0,
	})

	return Overview{
		Streak:           streak,
		WeeklyProgress:   weeklyProgress,
		WordsLearned:     wordsLearned,
		Minutes:          Minutes{Total: minutesTotal, ThisWeek: minutesThisWeek},
		ContinueLearning: continueLearning,
		TodayActions:     todayActions,
	}, nil
}

func loadGoals(db *gorm.DB, userID int64) (dailyGoal, weeklyGoal int, err error) {
	var row users.UserProfile
	err = db.Select("daily_goal_minutes", "weekly_goal_minutes").
		Where("user_id = ?", userID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return profile.DefaultDailyGoalMinutes, profile.DefaultWeeklyGoalMinutes, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("load dashboard goals: %w", err)
	}
	return row.DailyGoalMinutes, row.WeeklyGoalMinutes, nil
}

func loadActivityTimestamps(db *gorm.DB, userID int64) ([]time.Time, error) {
	var rows []struct {
		TS time.Time `gorm:"column:ts"`
	}
	err := db.Raw(`
		SELECT created_at AS ts FROM public.course_exercise_attempts WHERE user_id = @user
		UNION ALL
		SELECT created_at AS ts FROM public.answers WHERE user_id = @user AND status <> 'skipped'
		UNION ALL
		SELECT last_reviewed_at AS ts FROM public.user_dictionary_words WHERE user_id = @user
		UNION ALL
		SELECT pa.created_at AS ts
		FROM public.placement_session_answers pa
		JOIN public.placement_sessions ps ON ps.id = pa.session_id
		WHERE ps.user_id = @user
		UNION ALL
		SELECT dti.answered_at AS ts
		FROM public.daily_task_items dti
		JOIN public.daily_tasks dt ON dt.id = dti.daily_task_id
		WHERE dt.user_id = @user AND dti.answered_at IS NOT NULL`,
		map[string]any{"user": userID},
	).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load dashboard activity: %w", err)
	}
	result := make([]time.Time, 0, len(rows))
	for _, row := range rows {
		result = append(result, row.TS)
	}
	return result, nil
}

func loadDictionaryStats(db *gorm.DB, userID int64, weekStart, now time.Time) (WordsLearned, int, error) {
	var words []users.UserDictionaryWord
	err := db.Select("correct_count", "repetitions", "stability_days", "last_reviewed_at", "created_at").
		Where("user_id = ?", userID).
		Find(&words).Error
	if err != nil {
		return WordsLearned{}, 0, fmt.Errorf("load dashboard dictionary stats: %w", err)
	}

	var stats WordsLearned
	dueCount := 0
	for _, w := range words {
		if w.CorrectCount > 0 {
			stats.Total++
			if !w.CreatedAt.Before(weekStart) {
				stats.ThisWeek++
			}
		}
		if progress.ComputeMemoryState(w.Repetitions, w.StabilityDays, w.LastReviewedAt, now).NeedsReview {
			dueCount++
		}
	}
	return stats, dueCount, nil
}

func loadContinueLearning(db *gorm.DB, userID int64) (*ContinueLearning, error) {
	type unitRow struct {
		ID        int64            `gorm:"column:id"`
		Title     string           `gorm:"column:title"`
		LevelFrom models.CEFRLevel `gorm:"column:level_from"`
		LevelTo   models.CEFRLevel `gorm:"column:level_to"`
		TopicName string           `gorm:"column:topic_name"`
		Total     int              `gorm:"column:total"`
		Done      int              `gorm:"column:done"`
	}
	var units []unitRow
	err := db.Raw(`
		SELECT pm.module_id AS id, m.title, m.level_from, m.level_to,
			COALESCE(t.name, '') AS topic_name,
			(SELECT COUNT(*) FROM public.course_module_exercises e WHERE e.module_id = pm.module_id) AS total,
			(SELECT COUNT(*) FROM public.course_module_exercises e
				WHERE e.module_id = pm.module_id AND EXISTS (
					SELECT 1 FROM public.course_exercise_attempts a
					WHERE a.user_id = pm.user_id AND a.module_id = pm.module_id AND a.exercise_id = e.exercise_id)) AS done
		FROM public.user_program_modules pm
		JOIN public.course_modules m ON m.id = pm.module_id
		LEFT JOIN LATERAL (
			SELECT t.name FROM public.course_module_topics mt
			JOIN public.topics t ON t.id = mt.topic_id
			WHERE mt.module_id = m.id ORDER BY t.id LIMIT 1) t ON true
		WHERE pm.user_id = ?
		ORDER BY pm.position, pm.module_id`, userID).Scan(&units).Error
	if err != nil {
		return nil, fmt.Errorf("load dashboard program units: %w", err)
	}

	for index, unit := range units {
		if unit.Total > 0 && unit.Done < unit.Total {
			var exerciseTypes []models.ExerciseType
			if err := db.Table("public.course_module_exercises AS me").
				Select("DISTINCT e.type").
				Joins("JOIN public.course_exercises AS e ON e.id = me.exercise_id").
				Where("me.module_id = ?", unit.ID).
				Pluck("e.type", &exerciseTypes).Error; err != nil {
				return nil, fmt.Errorf("load dashboard lesson skills: %w", err)
			}
			unitTitle := unit.TopicName
			if unitTitle == "" {
				if unit.LevelFrom == unit.LevelTo {
					unitTitle = string(unit.LevelFrom)
				} else {
					unitTitle = fmt.Sprintf("%s–%s", unit.LevelFrom, unit.LevelTo)
				}
			}
			return &ContinueLearning{
				LessonID:     unit.ID,
				Unit:         fmt.Sprintf("Юнит %d", index+1),
				UnitTitle:    unitTitle,
				LessonNumber: index + 1,
				LessonCount:  len(units),
				Title:        unit.Title,
				Skills:       SkillsFromExerciseTypes(exerciseTypes),
			}, nil
		}
	}
	return nil, nil
}
