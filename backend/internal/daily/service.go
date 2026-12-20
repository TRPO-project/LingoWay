package daily

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/placement"
	"lingoway/internal/progress"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUserNotFound          = errors.New("user not found")
	ErrItemNotFound          = errors.New("daily task item not found")
	ErrItemAlreadyAnswered   = errors.New("daily task item already answered")
	ErrNoDailyItemsAvailable = errors.New("no items available to build daily task")
)

// TaskSummary описывает краткую сводку задания дня (для истории и метаданных).
type TaskSummary struct {
	ID                   int64
	Date                 string
	Status               topics.DailyTaskStatus
	TotalItems           int
	CompletedItems       int
	CorrectItems         int
	DictionaryWordsCount int
	CreatedAt            time.Time
	CompletedAt          *time.Time
}

// ItemView — публичное представление пункта задания дня.
// Explanation отдаётся только после ответа (AnsweredAt != nil), answer_key не отдаётся никогда.
type ItemView struct {
	ID                  int64
	Position            int
	Source              topics.DailyTaskItemSource
	DictionaryWordID    *int64
	CourseExerciseID    *int64
	PlacementQuestionID *int64
	Level               models.CEFRLevel
	Type                string
	Instruction         string
	QuestionText        string
	Content             models.JSON
	Answered            bool
	IsCorrect           *bool
	Explanation         *string
	AnsweredAt          *time.Time
}

// TaskView — полное задание дня на сегодня с пунктами.
type TaskView struct {
	TaskSummary
	Items []ItemView
}

// AnswerOutcome возвращается после проверки ответа на пункт задания дня.
type AnswerOutcome struct {
	Item                   ItemView
	DailyTask              TaskSummary
	DictionaryReviewSynced bool
}

// Service управляет генерацией, прохождением и историей задания дня.
type Service struct {
	db       *gorm.DB
	progress *progress.Service
	now      func() time.Time
}

func NewService(db *gorm.DB) *Service {
	return &Service{
		db:       db,
		progress: progress.NewService(db),
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// GetOrCreateToday возвращает задание дня на текущую UTC-дату; если его ещё нет —
// генерирует его в транзакции под блокировкой строки пользователя.
func (s *Service) GetOrCreateToday(ctx context.Context, userID int64) (TaskView, error) {
	now := s.now()
	today := utcDateOnly(now)
	var view TaskView

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}

		var existing topics.DailyTask
		err := tx.Where("user_id = ? AND task_date = ?", userID, today).Take(&existing).Error
		if err == nil {
			loaded, loadErr := loadTaskViewTx(tx, existing)
			if loadErr != nil {
				return loadErr
			}
			view = loaded
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("load today daily task: %w", err)
		}

		items, err := buildDailyItemsTx(tx, userID, DefaultTaskSize, now)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrNoDailyItemsAvailable
		}

		task := topics.DailyTask{
			UserID:         userID,
			TaskDate:       today,
			Status:         topics.DailyTaskPending,
			TotalItems:     len(items),
			CompletedItems: 0,
			CorrectItems:   0,
			CreatedAt:      now,
		}
		if err := tx.Create(&task).Error; err != nil {
			return fmt.Errorf("create daily task: %w", err)
		}
		for i := range items {
			items[i].DailyTaskID = task.ID
			items[i].Position = i + 1
		}
		if err := tx.Create(&items).Error; err != nil {
			return fmt.Errorf("create daily task items: %w", err)
		}
		view = taskViewFromModels(task, items)
		return nil
	})
	if err != nil {
		return TaskView{}, err
	}
	return view, nil
}

// SubmitItemAnswer проверяет ответ на пункт задания дня, обновляет прогресс дня
// и синхронизирует коэффициент забывчивости / личный словарь пользователя.
func (s *Service) SubmitItemAnswer(ctx context.Context, userID, itemID int64, rawResponse json.RawMessage) (AnswerOutcome, error) {
	now := s.now()
	var outcome AnswerOutcome
	var courseExerciseIDToRecord *int64
	var itemIsCorrect bool

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item topics.DailyTaskItem
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Table("public.daily_task_items AS i").
			Select("i.*").
			Joins("JOIN public.daily_tasks AS t ON t.id = i.daily_task_id").
			Where("i.id = ? AND t.user_id = ?", itemID, userID).
			Take(&item).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrItemNotFound
		}
		if err != nil {
			return fmt.Errorf("load daily task item: %w", err)
		}
		if item.AnsweredAt != nil {
			return ErrItemAlreadyAnswered
		}

		var task topics.DailyTask
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = ?", item.DailyTaskID, userID).
			Take(&task).Error; err != nil {
			return fmt.Errorf("lock daily task: %w", err)
		}

		correct, err := CheckItemAnswer(item, rawResponse)
		if err != nil {
			return err
		}

		item.Response = models.JSON(append([]byte(nil), rawResponse...))
		item.IsCorrect = &correct
		item.AnsweredAt = &now

		if err := tx.Model(&topics.DailyTaskItem{}).
			Where("id = ?", item.ID).
			Updates(map[string]any{
				"response":    item.Response,
				"is_correct":  correct,
				"answered_at": now,
			}).Error; err != nil {
			return fmt.Errorf("save daily task item answer: %w", err)
		}

		task.CompletedItems++
		if correct {
			task.CorrectItems++
		}
		if task.CompletedItems >= task.TotalItems {
			task.Status = topics.DailyTaskCompleted
			task.CompletedAt = &now
		} else {
			task.Status = topics.DailyTaskInProgress
		}
		if err := tx.Model(&topics.DailyTask{}).
			Where("id = ?", task.ID).
			Updates(map[string]any{
				"status":          task.Status,
				"completed_items": task.CompletedItems,
				"correct_items":   task.CorrectItems,
				"completed_at":    task.CompletedAt,
			}).Error; err != nil {
			return fmt.Errorf("update daily task progress: %w", err)
		}

		synced := false
		if item.Source == topics.DailySourceDictionaryReview && item.DictionaryWordID != nil {
			syncErr := syncDictionaryWordReviewTx(tx, userID, *item.DictionaryWordID, correct, now)
			if syncErr != nil && !errors.Is(syncErr, progress.ErrWordNotFound) {
				return syncErr
			}
			synced = syncErr == nil
		}
		if item.Source == topics.DailySourceCourseExercise && item.CourseExerciseID != nil {
			id := *item.CourseExerciseID
			courseExerciseIDToRecord = &id
		}
		itemIsCorrect = correct

		var dictCount int64
		if err := tx.Model(&topics.DailyTaskItem{}).
			Where("daily_task_id = ? AND source = ?", task.ID, string(topics.DailySourceDictionaryReview)).
			Count(&dictCount).Error; err != nil {
			return fmt.Errorf("count daily dictionary items: %w", err)
		}

		summary := summaryFromModel(task, int(dictCount))
		outcome = AnswerOutcome{
			Item:                   itemViewFromModel(item),
			DailyTask:              summary,
			DictionaryReviewSynced: synced,
		}
		return nil
	})
	if err != nil {
		return AnswerOutcome{}, err
	}

	// Для заданий курса дополнительно сохраняем целевые слова в личный словарь пользователя.
	if courseExerciseIDToRecord != nil && s.progress != nil {
		if _, recErr := s.progress.RecordFromCourseExercise(ctx, userID, *courseExerciseIDToRecord, itemIsCorrect); recErr != nil && !errors.Is(recErr, progress.ErrExerciseNotFound) {
			log.Printf("daily task record course words: %v", recErr)
		}
	}

	return outcome, nil
}

// ListHistory возвращает историю заданий дня пользователя (сначала свежие).
func (s *Service) ListHistory(ctx context.Context, userID int64, limit, offset int) ([]TaskSummary, bool, error) {
	type historyRow struct {
		topics.DailyTask
		DictionaryWordsCount int `gorm:"column:dictionary_words_count"`
	}
	var rows []historyRow
	err := s.db.WithContext(ctx).
		Table("public.daily_tasks AS t").
		Select(`t.*, (SELECT COUNT(*) FROM public.daily_task_items i WHERE i.daily_task_id = t.id AND i.source = ?) AS dictionary_words_count`,
			string(topics.DailySourceDictionaryReview)).
		Where("t.user_id = ?", userID).
		Order("t.task_date DESC, t.id DESC").
		Limit(limit + 1).
		Offset(offset).
		Scan(&rows).Error
	if err != nil {
		return nil, false, fmt.Errorf("list daily task history: %w", err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	result := make([]TaskSummary, 0, len(rows))
	for _, row := range rows {
		result = append(result, summaryFromModel(row.DailyTask, row.DictionaryWordsCount))
	}
	return result, hasMore, nil
}

// --- построение набора задания дня ---

func buildDailyItemsTx(tx *gorm.DB, userID int64, targetSize int, now time.Time) ([]topics.DailyTaskItem, error) {
	items := make([]topics.DailyTaskItem, 0, targetSize)

	// 1. Приоритет: забывающиеся слова из личного словаря пользователя.
	var dictWords []users.UserDictionaryWord
	if err := tx.Where("user_id = ?", userID).Find(&dictWords).Error; err != nil {
		return nil, fmt.Errorf("load dictionary for daily task: %w", err)
	}
	forgetting := SelectForgettingWords(dictWords, targetSize, now)
	for _, word := range forgetting {
		items = append(items, BuildDictionaryCard(word, dictWords))
	}

	remaining := targetSize - len(items)
	if remaining <= 0 {
		return items, nil
	}

	userLevel, err := resolveUserLevelTx(tx, userID)
	if err != nil {
		return nil, err
	}

	// 2. Добираем слоты заданиями курса (предпочитая уровень и темы пользователя).
	courseItems, err := pickCourseExercisesTx(tx, userID, userLevel, remaining)
	if err != nil {
		return nil, err
	}
	items = append(items, courseItems...)

	remaining = targetSize - len(items)
	if remaining <= 0 {
		return items, nil
	}

	// 3. Фолбэк: стартовый банк placement_questions (если заданий курса в БД ещё не хватает).
	bankItems, err := pickPlacementBankItemsTx(tx, userID, userLevel, remaining)
	if err != nil {
		return nil, err
	}
	items = append(items, bankItems...)
	return items, nil
}

func resolveUserLevelTx(tx *gorm.DB, userID int64) (models.CEFRLevel, error) {
	var user users.User
	if err := tx.Select("level").Where("id = ?", userID).Take(&user).Error; err != nil {
		return "", fmt.Errorf("load user level: %w", err)
	}
	if user.Level != nil {
		return *user.Level, nil
	}
	var session topics.PlacementSession
	err := tx.Select("final_level").
		Where("user_id = ? AND status = ?", userID, string(topics.PlacementCompleted)).
		Take(&session).Error
	if err == nil && session.FinalLevel != nil {
		return *session.FinalLevel, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", fmt.Errorf("load placement level: %w", err)
	}
	return models.LevelB1, nil
}

func pickCourseExercisesTx(tx *gorm.DB, userID int64, targetLevel models.CEFRLevel, limit int) ([]topics.DailyTaskItem, error) {
	var recentIDs []int64
	if err := tx.Table("public.daily_task_items AS i").
		Joins("JOIN public.daily_tasks AS t ON t.id = i.daily_task_id").
		Where("t.user_id = ? AND i.course_exercise_id IS NOT NULL", userID).
		Order("t.task_date DESC, i.id DESC").
		Limit(30).
		Pluck("i.course_exercise_id", &recentIDs).Error; err != nil {
		return nil, fmt.Errorf("load recent daily course exercises: %w", err)
	}

	var topicIDs []int64
	if err := tx.Model(&topics.UserTopic{}).
		Where("user_id = ?", userID).
		Order(`"position" ASC`).
		Pluck("topic_id", &topicIDs).Error; err != nil {
		return nil, fmt.Errorf("load user topics for daily task: %w", err)
	}

	picked := make([]topics.CourseExercise, 0, limit)
	pickedSet := make(map[int64]bool, limit)

	collect := func(excludeRecent bool, requireTopics bool) error {
		for _, level := range placement.CandidateLevelsOrder(targetLevel) {
			if len(picked) >= limit {
				return nil
			}
			q := tx.Model(&topics.CourseExercise{}).Where("level = ?", string(level))
			if requireTopics && len(topicIDs) > 0 {
				q = q.Where("topic_id IN ?", topicIDs)
			}
			var exclude []int64
			for id := range pickedSet {
				exclude = append(exclude, id)
			}
			if excludeRecent {
				exclude = append(exclude, recentIDs...)
			}
			if len(exclude) > 0 {
				q = q.Where("id NOT IN ?", exclude)
			}
			var batch []topics.CourseExercise
			if err := q.Order("id ASC").Limit(limit - len(picked)).Find(&batch).Error; err != nil {
				return fmt.Errorf("pick course exercises for daily task: %w", err)
			}
			for _, ex := range batch {
				if !pickedSet[ex.ID] {
					pickedSet[ex.ID] = true
					picked = append(picked, ex)
				}
			}
		}
		return nil
	}

	// Сначала свежие по выбранным темам, затем свежие любые, затем повторно доступные.
	if len(topicIDs) > 0 {
		if err := collect(true, true); err != nil {
			return nil, err
		}
	}
	if len(picked) < limit {
		if err := collect(true, false); err != nil {
			return nil, err
		}
	}
	if len(picked) < limit && len(recentIDs) > 0 {
		if err := collect(false, false); err != nil {
			return nil, err
		}
	}

	items := make([]topics.DailyTaskItem, 0, len(picked))
	for _, ex := range picked {
		exID := ex.ID
		items = append(items, topics.DailyTaskItem{
			Source:           topics.DailySourceCourseExercise,
			CourseExerciseID: &exID,
			Level:            ex.Level,
			Type:             string(ex.Type),
			Instruction:      ex.Instruction,
			QuestionText:     ex.QuestionText,
			Content:          ex.Content,
			AnswerKey:        ex.AnswerKey,
			Explanation:      ex.Explanation,
		})
	}
	return items, nil
}

func pickPlacementBankItemsTx(tx *gorm.DB, userID int64, targetLevel models.CEFRLevel, limit int) ([]topics.DailyTaskItem, error) {
	var recentIDs []int64
	if err := tx.Table("public.daily_task_items AS i").
		Joins("JOIN public.daily_tasks AS t ON t.id = i.daily_task_id").
		Where("t.user_id = ? AND i.placement_question_id IS NOT NULL", userID).
		Order("t.task_date DESC, i.id DESC").
		Limit(30).
		Pluck("i.placement_question_id", &recentIDs).Error; err != nil {
		return nil, fmt.Errorf("load recent daily placement questions: %w", err)
	}

	picked := make([]topics.PlacementQuestion, 0, limit)
	pickedSet := make(map[int64]bool, limit)

	collect := func(excludeRecent bool) error {
		for _, level := range placement.CandidateLevelsOrder(targetLevel) {
			if len(picked) >= limit {
				return nil
			}
			q := tx.Model(&topics.PlacementQuestion{}).Where("is_active = ? AND level = ?", true, string(level))
			var exclude []int64
			for id := range pickedSet {
				exclude = append(exclude, id)
			}
			if excludeRecent {
				exclude = append(exclude, recentIDs...)
			}
			if len(exclude) > 0 {
				q = q.Where("id NOT IN ?", exclude)
			}
			var batch []topics.PlacementQuestion
			if err := q.Order("id ASC").Limit(limit - len(picked)).Find(&batch).Error; err != nil {
				return fmt.Errorf("pick placement bank questions for daily task: %w", err)
			}
			for _, pq := range batch {
				if !pickedSet[pq.ID] {
					pickedSet[pq.ID] = true
					picked = append(picked, pq)
				}
			}
		}
		return nil
	}

	if err := collect(true); err != nil {
		return nil, err
	}
	if len(picked) < limit && len(recentIDs) > 0 {
		if err := collect(false); err != nil {
			return nil, err
		}
	}

	items := make([]topics.DailyTaskItem, 0, len(picked))
	for _, pq := range picked {
		pqID := pq.ID
		items = append(items, topics.DailyTaskItem{
			Source:              topics.DailySourcePlacementBank,
			PlacementQuestionID: &pqID,
			Level:               pq.Level,
			Type:                string(pq.Type),
			Instruction:         pq.Instruction,
			QuestionText:        pq.QuestionText,
			Content:             pq.Content,
			AnswerKey:           pq.AnswerKey,
			Explanation:         pq.Explanation,
		})
	}
	return items, nil
}

func syncDictionaryWordReviewTx(tx *gorm.DB, userID, wordID int64, isCorrect bool, now time.Time) error {
	var row users.UserDictionaryWord
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", wordID, userID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return progress.ErrWordNotFound
	}
	if err != nil {
		return fmt.Errorf("lock dictionary word from daily task: %w", err)
	}

	next := progress.ApplyReview(progress.ReviewState{
		Repetitions:    row.Repetitions,
		CorrectCount:   row.CorrectCount,
		WrongCount:     row.WrongCount,
		StabilityDays:  row.StabilityDays,
		LastReviewedAt: row.LastReviewedAt,
	}, isCorrect, now)

	if err := tx.Model(&users.UserDictionaryWord{}).
		Where("id = ? AND user_id = ?", wordID, userID).
		Updates(map[string]any{
			"repetitions":      next.Repetitions,
			"correct_count":    next.CorrectCount,
			"wrong_count":      next.WrongCount,
			"stability_days":   next.StabilityDays,
			"last_reviewed_at": next.LastReviewedAt,
			"updated_at":       now,
		}).Error; err != nil {
		return fmt.Errorf("sync dictionary word review from daily task: %w", err)
	}
	return nil
}

func lockUserTx(tx *gorm.DB, userID int64) error {
	var locked []int64
	if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).
		Table("users").Where("id = ?", userID).Pluck("id", &locked).Error; err != nil {
		return fmt.Errorf("lock user: %w", err)
	}
	if len(locked) == 0 {
		return ErrUserNotFound
	}
	return nil
}

func loadTaskViewTx(tx *gorm.DB, task topics.DailyTask) (TaskView, error) {
	var items []topics.DailyTaskItem
	if err := tx.Where("daily_task_id = ?", task.ID).Order(`"position" ASC`).Find(&items).Error; err != nil {
		return TaskView{}, fmt.Errorf("load daily task items: %w", err)
	}
	return taskViewFromModels(task, items), nil
}

func taskViewFromModels(task topics.DailyTask, items []topics.DailyTaskItem) TaskView {
	dictCount := 0
	views := make([]ItemView, 0, len(items))
	for _, item := range items {
		if item.Source == topics.DailySourceDictionaryReview {
			dictCount++
		}
		views = append(views, itemViewFromModel(item))
	}
	return TaskView{
		TaskSummary: summaryFromModel(task, dictCount),
		Items:       views,
	}
}

func summaryFromModel(task topics.DailyTask, dictCount int) TaskSummary {
	return TaskSummary{
		ID:                   task.ID,
		Date:                 task.TaskDate.UTC().Format("2006-01-02"),
		Status:               task.Status,
		TotalItems:           task.TotalItems,
		CompletedItems:       task.CompletedItems,
		CorrectItems:         task.CorrectItems,
		DictionaryWordsCount: dictCount,
		CreatedAt:            task.CreatedAt,
		CompletedAt:          task.CompletedAt,
	}
}

func itemViewFromModel(item topics.DailyTaskItem) ItemView {
	answered := item.AnsweredAt != nil
	var explanation *string
	if answered && item.Explanation != "" {
		text := item.Explanation
		explanation = &text
	}
	return ItemView{
		ID:                  item.ID,
		Position:            item.Position,
		Source:              item.Source,
		DictionaryWordID:    item.DictionaryWordID,
		CourseExerciseID:    item.CourseExerciseID,
		PlacementQuestionID: item.PlacementQuestionID,
		Level:               item.Level,
		Type:                item.Type,
		Instruction:         item.Instruction,
		QuestionText:        item.QuestionText,
		Content:             item.Content,
		Answered:            answered,
		IsCorrect:           item.IsCorrect,
		Explanation:         explanation,
		AnsweredAt:          item.AnsweredAt,
	}
}

func utcDateOnly(ts time.Time) time.Time {
	u := ts.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
