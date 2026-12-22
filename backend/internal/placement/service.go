package placement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	QuestionSourceBank           = "placement_bank"
	QuestionSourceCourseExercise = "course_exercise"

	// Ограничение placement_sessions.total_questions в PostgreSQL.
	maxAnswerIDsInFinish = 30
)

var (
	ErrUserNotFound         = errors.New("user not found")
	ErrAlreadyCompleted     = errors.New("placement test already completed")
	ErrSessionNotStarted    = errors.New("placement test session not started")
	ErrNoQuestionsAvailable = errors.New("no placement questions available")
	ErrAnswerNotFound       = errors.New("answer not found")

	closedCourseExerciseTypes = []string{
		string(models.ExerciseVocabularyGap),
		string(models.ExerciseVocabularyContextChoice),
		string(models.ExerciseGrammarBrackets),
		string(models.ExerciseGrammarTense),
	}
)

// ValidationError описывает ошибку проверки входных данных; Message безопасно показать клиенту.
type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }

func invalid(message string) error { return &ValidationError{Message: message} }

// Status — ответ GET /api/placement-test/status.
type Status struct {
	Completed   bool
	Level       *models.CEFRLevel
	CompletedAt *time.Time
}

// QuestionView — публичное представление вопроса без answer_key и explanation.
type QuestionView struct {
	ID           int64
	Source       string
	Level        models.CEFRLevel
	Type         models.ExerciseType
	Instruction  string
	QuestionText string
	Content      models.JSON
}

// SessionStepView — состояние адаптивной сессии после start или answer.
type SessionStepView struct {
	SessionID      int64
	Status         topics.PlacementSessionStatus
	Step           int
	TotalQuestions int
	AnsweredCount  int
	Question       *QuestionView
	Completed      bool
	Level          *models.CEFRLevel
	Correct        *int
	Total          *int
	CompletedAt    *time.Time
}

// FinishResult — итог завершения Placement Test (совместим с OpenAPI PlacementFinishResult).
type FinishResult struct {
	Completed   bool
	Level       models.CEFRLevel
	Correct     int
	Total       int
	CompletedAt time.Time
}

type loadedQuestion struct {
	ID        int64
	Source    string
	Level     models.CEFRLevel
	Type      models.ExerciseType
	Instr     string
	Text      string
	Content   models.JSON
	AnswerKey models.JSON
}

func (q loadedQuestion) view() *QuestionView {
	return &QuestionView{
		ID:           q.ID,
		Source:       q.Source,
		Level:        q.Level,
		Type:         q.Type,
		Instruction:  q.Instr,
		QuestionText: q.Text,
		Content:      q.Content,
	}
}

// Service управляет сессиями адаптивного Placement Test и финализацией результатов.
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

// GetStatus сообщает, пройден ли Placement Test текущим пользователем.
func (s *Service) GetStatus(ctx context.Context, userID int64) (Status, error) {
	var session topics.PlacementSession
	err := s.db.WithContext(ctx).
		Select("status", "final_level", "completed_at").
		Where("user_id = ?", userID).
		Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Status{Completed: false}, nil
	}
	if err != nil {
		return Status{}, fmt.Errorf("get placement status: %w", err)
	}
	if session.Status != topics.PlacementCompleted {
		return Status{Completed: false}, nil
	}
	return Status{
		Completed:   true,
		Level:       session.FinalLevel,
		CompletedAt: session.CompletedAt,
	}, nil
}

// StartOrResume начинает новую адаптивную сессию Placement Test или возвращает
// текущий неотвеченный вопрос незавершённой сессии.
func (s *Service) StartOrResume(ctx context.Context, userID int64) (SessionStepView, bool, error) {
	var view SessionStepView
	var created bool

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}

		var session topics.PlacementSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", userID).
			Take(&session).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("load placement session: %w", err)
		}

		if err == nil {
			if session.Status == topics.PlacementCompleted {
				return ErrAlreadyCompleted
			}
			question, loadErr := loadCurrentQuestionTx(tx, session)
			if loadErr != nil {
				return loadErr
			}
			if question == nil {
				usedBank, usedCourse, usedErr := loadUsedQuestionIDsTx(tx, session.ID)
				if usedErr != nil {
					return usedErr
				}
				question, loadErr = pickNextQuestionTx(tx, session.CurrentLevel, usedBank, usedCourse)
				if loadErr != nil {
					return loadErr
				}
				if question == nil {
					return ErrNoQuestionsAvailable
				}
				setSessionCurrentQuestion(&session, question)
				if saveErr := tx.Model(&topics.PlacementSession{}).Where("id = ?", session.ID).Updates(map[string]any{
					"current_level":              session.CurrentLevel,
					"current_question_id":        session.CurrentQuestionID,
					"current_course_exercise_id": session.CurrentCourseExerciseID,
				}).Error; saveErr != nil {
					return fmt.Errorf("update placement current question: %w", saveErr)
				}
			}
			view = inProgressStepView(session, question)
			return nil
		}

		availableCount, countErr := countAvailableQuestionsTx(tx)
		if countErr != nil {
			return countErr
		}
		if availableCount == 0 {
			return ErrNoQuestionsAvailable
		}
		totalQuestions := DefaultTotalQuestions
		if int(availableCount) < totalQuestions {
			totalQuestions = int(availableCount)
		}

		firstQuestion, pickErr := pickNextQuestionTx(tx, TargetLevelForAbility(InitialAbility), nil, nil)
		if pickErr != nil {
			return pickErr
		}
		if firstQuestion == nil {
			return ErrNoQuestionsAvailable
		}

		now := s.now()
		session = topics.PlacementSession{
			UserID:         userID,
			Status:         topics.PlacementInProgress,
			CurrentLevel:   firstQuestion.Level,
			AbilityScore:   InitialAbility,
			TotalQuestions: totalQuestions,
			AnsweredCount:  0,
			CorrectCount:   0,
			StartedAt:      now,
		}
		setSessionCurrentQuestion(&session, firstQuestion)

		if createErr := tx.Create(&session).Error; createErr != nil {
			return fmt.Errorf("create placement session: %w", createErr)
		}
		created = true
		view = inProgressStepView(session, firstQuestion)
		return nil
	})
	if err != nil {
		return SessionStepView{}, false, err
	}
	return view, created, nil
}

// SubmitAnswer принимает ответ на текущий вопрос адаптивной сессии, пересчитывает
// оценку способности и возвращает следующий вопрос либо итоговый результат.
func (s *Service) SubmitAnswer(ctx context.Context, userID, questionID int64, response SingleChoiceResponse) (SessionStepView, error) {
	if questionID < 1 {
		return SessionStepView{}, invalid("question_id должно быть положительным числом.")
	}

	var view SessionStepView
	now := s.now()

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}

		var session topics.PlacementSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", userID).
			Take(&session).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSessionNotStarted
		}
		if err != nil {
			return fmt.Errorf("load placement session: %w", err)
		}
		if session.Status == topics.PlacementCompleted {
			return ErrAlreadyCompleted
		}

		question, err := loadCurrentQuestionTx(tx, session)
		if err != nil {
			return err
		}
		if question == nil {
			return ErrNoQuestionsAvailable
		}
		if question.ID != questionID {
			return invalid("question_id не соответствует текущему вопросу сессии.")
		}

		isCorrect, err := CheckSingleChoiceAnswer(question.Content, question.AnswerKey, response)
		if err != nil {
			return err
		}

		encodedResponse, err := json.Marshal(SingleChoiceResponse{
			Format:   "single_choice",
			ChoiceID: response.ChoiceID,
		})
		if err != nil {
			return fmt.Errorf("encode placement answer: %w", err)
		}

		step := session.AnsweredCount + 1
		nextAbility := NextAbility(session.AbilityScore, question.Level, step, isCorrect)

		answerRow := topics.PlacementSessionAnswer{
			SessionID:    session.ID,
			Step:         step,
			Level:        question.Level,
			Response:     models.JSON(encodedResponse),
			IsCorrect:    isCorrect,
			AbilityAfter: nextAbility,
			CreatedAt:    now,
		}
		if question.Source == QuestionSourceBank {
			id := question.ID
			answerRow.PlacementQuestionID = &id
		} else {
			id := question.ID
			answerRow.CourseExerciseID = &id
		}
		if err := tx.Create(&answerRow).Error; err != nil {
			return fmt.Errorf("save placement answer: %w", err)
		}

		session.AnsweredCount = step
		if isCorrect {
			session.CorrectCount++
		}
		session.AbilityScore = nextAbility

		var nextQuestion *loadedQuestion
		if session.AnsweredCount < session.TotalQuestions {
			usedBank, usedCourse, usedErr := loadUsedQuestionIDsTx(tx, session.ID)
			if usedErr != nil {
				return usedErr
			}
			targetLevel := TargetLevelForAbility(nextAbility)
			nextQuestion, err = pickNextQuestionTx(tx, targetLevel, usedBank, usedCourse)
			if err != nil {
				return err
			}
		}

		if nextQuestion == nil {
			finalLevel := FinalLevelForAbility(session.AbilityScore)
			session.Status = topics.PlacementCompleted
			session.CurrentLevel = finalLevel
			session.CurrentQuestionID = nil
			session.CurrentCourseExerciseID = nil
			session.TotalQuestions = session.AnsweredCount
			session.FinalLevel = &finalLevel
			session.CompletedAt = &now

			if err := tx.Model(&topics.PlacementSession{}).Where("id = ?", session.ID).Updates(map[string]any{
				"status":                     session.Status,
				"current_level":              session.CurrentLevel,
				"ability_score":              session.AbilityScore,
				"current_question_id":        nil,
				"current_course_exercise_id": nil,
				"total_questions":            session.TotalQuestions,
				"answered_count":             session.AnsweredCount,
				"correct_count":              session.CorrectCount,
				"final_level":                session.FinalLevel,
				"completed_at":               session.CompletedAt,
			}).Error; err != nil {
				return fmt.Errorf("complete placement session: %w", err)
			}
			if err := setUserLevelTx(tx, userID, finalLevel); err != nil {
				return fmt.Errorf("save placement level: %w", err)
			}
			view = completedStepView(session)
			return nil
		}

		setSessionCurrentQuestion(&session, nextQuestion)
		if err := tx.Model(&topics.PlacementSession{}).Where("id = ?", session.ID).Updates(map[string]any{
			"current_level":              session.CurrentLevel,
			"ability_score":              session.AbilityScore,
			"current_question_id":        session.CurrentQuestionID,
			"current_course_exercise_id": session.CurrentCourseExerciseID,
			"answered_count":             session.AnsweredCount,
			"correct_count":              session.CorrectCount,
		}).Error; err != nil {
			return fmt.Errorf("advance placement session: %w", err)
		}

		view = inProgressStepView(session, nextQuestion)
		return nil
	})
	if err != nil {
		return SessionStepView{}, err
	}
	return view, nil
}

// FinishAdaptiveSession досрочно завершает активную адаптивную сессию (если дан хотя бы один ответ).
func (s *Service) FinishAdaptiveSession(ctx context.Context, userID int64) (FinishResult, error) {
	now := s.now()
	var result FinishResult

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}

		var session topics.PlacementSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", userID).
			Take(&session).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrSessionNotStarted
		}
		if err != nil {
			return fmt.Errorf("load placement session: %w", err)
		}
		if session.Status == topics.PlacementCompleted {
			return ErrAlreadyCompleted
		}
		if session.AnsweredCount == 0 {
			return invalid("Нужно ответить хотя бы на один вопрос Placement Test.")
		}

		finalLevel := FinalLevelForAbility(session.AbilityScore)
		session.Status = topics.PlacementCompleted
		session.CurrentLevel = finalLevel
		session.CurrentQuestionID = nil
		session.CurrentCourseExerciseID = nil
		session.TotalQuestions = session.AnsweredCount
		session.FinalLevel = &finalLevel
		session.CompletedAt = &now

		if err := tx.Model(&topics.PlacementSession{}).Where("id = ?", session.ID).Updates(map[string]any{
			"status":                     session.Status,
			"current_level":              session.CurrentLevel,
			"current_question_id":        nil,
			"current_course_exercise_id": nil,
			"total_questions":            session.TotalQuestions,
			"final_level":                session.FinalLevel,
			"completed_at":               session.CompletedAt,
		}).Error; err != nil {
			return fmt.Errorf("finish adaptive placement session: %w", err)
		}
		if err := setUserLevelTx(tx, userID, finalLevel); err != nil {
			return fmt.Errorf("save placement level: %w", err)
		}

		result = FinishResult{
			Completed:   true,
			Level:       finalLevel,
			Correct:     session.CorrectCount,
			Total:       session.AnsweredCount,
			CompletedAt: now,
		}
		return nil
	})
	if err != nil {
		return FinishResult{}, err
	}
	return result, nil
}

// FinishWithAnswerIDs реализует контракт OpenAPI POST /api/placement-test/finish:
// проверяет ID проверенных ответов из таблицы answers, вычисляет уровень CEFR и сохраняет итог.
func (s *Service) FinishWithAnswerIDs(ctx context.Context, userID int64, answerIDs []int64) (FinishResult, error) {
	if len(answerIDs) == 0 {
		return FinishResult{}, invalid("answer_ids: передайте ID ответов на все вопросы.")
	}
	if len(answerIDs) > maxAnswerIDsInFinish {
		return FinishResult{}, invalid("answer_ids: слишком много значений.")
	}
	seenIDs := make(map[int64]bool, len(answerIDs))
	for _, id := range answerIDs {
		if id < 1 || seenIDs[id] {
			return FinishResult{}, invalid("answer_ids: должны быть уникальными положительными числами.")
		}
		seenIDs[id] = true
	}

	now := s.now()
	var result FinishResult

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUserTx(tx, userID); err != nil {
			return err
		}

		var existing topics.PlacementSession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ?", userID).
			Take(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("check placement session: %w", err)
		}
		hasExisting := err == nil
		if hasExisting && existing.Status == topics.PlacementCompleted {
			return ErrAlreadyCompleted
		}

		type answerRow struct {
			ID         int64               `gorm:"column:id"`
			UserID     int64               `gorm:"column:user_id"`
			ExerciseID int64               `gorm:"column:exercise_id"`
			ModuleID   int64               `gorm:"column:module_id"`
			Status     models.AnswerStatus `gorm:"column:status"`
			IsCorrect  *bool               `gorm:"column:is_correct"`
			Difficulty models.CEFRLevel    `gorm:"column:difficulty"`
		}
		var rows []answerRow
		if err := tx.Table("answers AS a").
			Select("a.id, a.user_id, a.exercise_id, e.module_id, a.status, a.is_correct, m.difficulty").
			Joins("JOIN exercises AS e ON e.id = a.exercise_id").
			Joins("JOIN modules AS m ON m.id = e.module_id").
			// Старый контракт допускает только системный модуль теста. Свои
			// упражнения ученик может проходить повторно с открытым разбором.
			Where("a.user_id = ? AND a.id IN ?", userID, answerIDs).
			Where("m.created_by_user_id IS NULL AND m.material_id IS NULL").
			Where("m.visibility = ? AND m.status = ?", models.VisibilityPublic, models.ModuleReady).
			Scan(&rows).Error; err != nil {
			return fmt.Errorf("load placement answers: %w", err)
		}
		if len(rows) != len(answerIDs) {
			return ErrAnswerNotFound
		}

		byID := make(map[int64]answerRow, len(rows))
		for _, row := range rows {
			if row.UserID != userID {
				return ErrAnswerNotFound
			}
			byID[row.ID] = row
		}

		seenExercises := make(map[int64]bool, len(answerIDs))
		scored := make([]ScoredAnswer, 0, len(answerIDs))
		var moduleID int64
		correct := 0

		for _, id := range answerIDs {
			row := byID[id]
			if row.Status != models.AnswerChecked {
				return invalid("Все ответы должны быть проверены перед завершением теста.")
			}
			if moduleID == 0 {
				moduleID = row.ModuleID
			} else if row.ModuleID != moduleID {
				return invalid("Ответы должны относиться к одному модулю Placement Test.")
			}
			if seenExercises[row.ExerciseID] {
				return invalid("На один вопрос отправлено несколько ответов.")
			}
			seenExercises[row.ExerciseID] = true
			ok := row.IsCorrect != nil && *row.IsCorrect
			if ok {
				correct++
			}
			scored = append(scored, ScoredAnswer{Level: row.Difficulty, IsCorrect: ok})
		}

		var totalModuleExercises int64
		if err := tx.Model(&topics.Exercise{}).Where("module_id = ?", moduleID).Count(&totalModuleExercises).Error; err != nil {
			return fmt.Errorf("count placement module exercises: %w", err)
		}
		if int64(len(seenExercises)) != totalModuleExercises {
			return invalid("Нужно ответить на все вопросы Placement Test.")
		}

		finalLevel := DetermineLevelFromAnswers(scored)
		total := len(scored)
		ability := float64(LevelIndex(finalLevel))

		if hasExisting {
			if err := tx.Model(&topics.PlacementSession{}).Where("id = ?", existing.ID).Updates(map[string]any{
				"status":                     topics.PlacementCompleted,
				"current_level":              finalLevel,
				"ability_score":              ability,
				"current_question_id":        nil,
				"current_course_exercise_id": nil,
				"total_questions":            total,
				"answered_count":             total,
				"correct_count":              correct,
				"final_level":                finalLevel,
				"completed_at":               now,
			}).Error; err != nil {
				return fmt.Errorf("complete placement session from answers: %w", err)
			}
		} else {
			session := topics.PlacementSession{
				UserID:         userID,
				Status:         topics.PlacementCompleted,
				CurrentLevel:   finalLevel,
				AbilityScore:   ability,
				TotalQuestions: total,
				AnsweredCount:  total,
				CorrectCount:   correct,
				FinalLevel:     &finalLevel,
				StartedAt:      now,
				CompletedAt:    &now,
			}
			if err := tx.Create(&session).Error; err != nil {
				return fmt.Errorf("save placement result: %w", err)
			}
		}
		if err := setUserLevelTx(tx, userID, finalLevel); err != nil {
			return fmt.Errorf("save placement level: %w", err)
		}

		result = FinishResult{
			Completed:   true,
			Level:       finalLevel,
			Correct:     correct,
			Total:       total,
			CompletedAt: now,
		}
		return nil
	})
	if err != nil {
		return FinishResult{}, err
	}
	return result, nil
}

// --- вспомогательные функции выборки вопросов ---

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

// setUserLevelTx сохраняет итоговый уровень пользователя, чтобы его видели
// последующие запросы профиля и генерация программы.
func setUserLevelTx(tx *gorm.DB, userID int64, level models.CEFRLevel) error {
	return tx.Model(&users.User{}).Where("id = ?", userID).Update("level", level).Error
}

func countAvailableQuestionsTx(tx *gorm.DB) (int64, error) {
	var bankCount int64
	if err := tx.Model(&topics.PlacementQuestion{}).Where("is_active = ?", true).Count(&bankCount).Error; err != nil {
		return 0, fmt.Errorf("count placement bank questions: %w", err)
	}
	var courseCount int64
	if err := tx.Model(&topics.CourseExercise{}).
		Where("type IN ?", closedCourseExerciseTypes).
		Count(&courseCount).Error; err != nil {
		return 0, fmt.Errorf("count closed course exercises: %w", err)
	}
	return bankCount + courseCount, nil
}

func loadUsedQuestionIDsTx(tx *gorm.DB, sessionID int64) ([]int64, []int64, error) {
	var rows []topics.PlacementSessionAnswer
	if err := tx.Select("placement_question_id", "course_exercise_id").
		Where("session_id = ?", sessionID).
		Find(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("load answered placement questions: %w", err)
	}
	var usedBank, usedCourse []int64
	for _, row := range rows {
		if row.PlacementQuestionID != nil {
			usedBank = append(usedBank, *row.PlacementQuestionID)
		}
		if row.CourseExerciseID != nil {
			usedCourse = append(usedCourse, *row.CourseExerciseID)
		}
	}
	return usedBank, usedCourse, nil
}

func loadCurrentQuestionTx(tx *gorm.DB, session topics.PlacementSession) (*loadedQuestion, error) {
	if session.CurrentQuestionID != nil {
		var q topics.PlacementQuestion
		err := tx.Where("id = ?", *session.CurrentQuestionID).Take(&q).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("load current placement question: %w", err)
		}
		return &loadedQuestion{
			ID:        q.ID,
			Source:    QuestionSourceBank,
			Level:     q.Level,
			Type:      q.Type,
			Instr:     q.Instruction,
			Text:      q.QuestionText,
			Content:   q.Content,
			AnswerKey: q.AnswerKey,
		}, nil
	}
	if session.CurrentCourseExerciseID != nil {
		var ce topics.CourseExercise
		err := tx.Where("id = ?", *session.CurrentCourseExerciseID).Take(&ce).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("load current course exercise: %w", err)
		}
		return &loadedQuestion{
			ID:        ce.ID,
			Source:    QuestionSourceCourseExercise,
			Level:     ce.Level,
			Type:      ce.Type,
			Instr:     ce.Instruction,
			Text:      ce.QuestionText,
			Content:   ce.Content,
			AnswerKey: ce.AnswerKey,
		}, nil
	}
	return nil, nil
}

// pickNextQuestionTx ищет неотвеченный вопрос для целевого уровня (или ближайшего соседнего):
// сначала из встроенного банка placement_questions, затем из закрытых course_exercises.
func pickNextQuestionTx(tx *gorm.DB, target models.CEFRLevel, usedBank, usedCourse []int64) (*loadedQuestion, error) {
	for _, level := range CandidateLevelsOrder(target) {
		var q topics.PlacementQuestion
		bankQuery := tx.Where("is_active = ? AND level = ?", true, string(level))
		if len(usedBank) > 0 {
			bankQuery = bankQuery.Where("id NOT IN ?", usedBank)
		}
		err := bankQuery.Order("id ASC").Take(&q).Error
		if err == nil {
			return &loadedQuestion{
				ID:        q.ID,
				Source:    QuestionSourceBank,
				Level:     q.Level,
				Type:      q.Type,
				Instr:     q.Instruction,
				Text:      q.QuestionText,
				Content:   q.Content,
				AnswerKey: q.AnswerKey,
			}, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("pick placement bank question: %w", err)
		}

		var ce topics.CourseExercise
		courseQuery := tx.Where("level = ? AND type IN ?", string(level), closedCourseExerciseTypes)
		if len(usedCourse) > 0 {
			courseQuery = courseQuery.Where("id NOT IN ?", usedCourse)
		}
		err = courseQuery.Order("id ASC").Take(&ce).Error
		if err == nil {
			return &loadedQuestion{
				ID:        ce.ID,
				Source:    QuestionSourceCourseExercise,
				Level:     ce.Level,
				Type:      ce.Type,
				Instr:     ce.Instruction,
				Text:      ce.QuestionText,
				Content:   ce.Content,
				AnswerKey: ce.AnswerKey,
			}, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("pick course exercise for placement: %w", err)
		}
	}
	return nil, nil
}

func setSessionCurrentQuestion(session *topics.PlacementSession, q *loadedQuestion) {
	session.CurrentLevel = q.Level
	if q.Source == QuestionSourceBank {
		id := q.ID
		session.CurrentQuestionID = &id
		session.CurrentCourseExerciseID = nil
	} else {
		id := q.ID
		session.CurrentQuestionID = nil
		session.CurrentCourseExerciseID = &id
	}
}

func inProgressStepView(session topics.PlacementSession, q *loadedQuestion) SessionStepView {
	return SessionStepView{
		SessionID:      session.ID,
		Status:         topics.PlacementInProgress,
		Step:           session.AnsweredCount + 1,
		TotalQuestions: session.TotalQuestions,
		AnsweredCount:  session.AnsweredCount,
		Question:       q.view(),
		Completed:      false,
	}
}

func completedStepView(session topics.PlacementSession) SessionStepView {
	correct := session.CorrectCount
	total := session.AnsweredCount
	return SessionStepView{
		SessionID:      session.ID,
		Status:         topics.PlacementCompleted,
		Step:           session.AnsweredCount,
		TotalQuestions: session.TotalQuestions,
		AnsweredCount:  session.AnsweredCount,
		Question:       nil,
		Completed:      true,
		Level:          session.FinalLevel,
		Correct:        &correct,
		Total:          &total,
		CompletedAt:    session.CompletedAt,
	}
}
