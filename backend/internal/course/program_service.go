package course

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/progress"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MaxProgramModules — сколько модулей попадает в программу при генерации.
const MaxProgramModules = 10

var (
	// ErrPlacementRequired: у пользователя нет уровня, нужно пройти Placement Test.
	ErrPlacementRequired = errors.New("user level is not set")
	// ErrLessonNotFound: модуля нет в программе пользователя или его не существует.
	ErrLessonNotFound = errors.New("lesson not found in user program")
)

const levelOrderSQL = "(ARRAY['A1','A2','B1','B2','C1','C2'])"

// nextLevel возвращает следующий уровень CEFR; для C2 это C2.
func nextLevel(level models.CEFRLevel) models.CEFRLevel {
	for index, candidate := range levelOrder {
		if candidate == level && index+1 < len(levelOrder) {
			return levelOrder[index+1]
		}
	}
	return level
}

// levelPosition возвращает номер уровня с 1 (A1) до 6 (C2) для array_position в SQL.
func levelPosition(level models.CEFRLevel) int {
	return levelIndex(level) + 1
}

// ProgramService собирает программу пользователя и считает прогресс. HTTP не знает.
type ProgramService struct{ db *gorm.DB }

func NewProgramService(db *gorm.DB) *ProgramService { return &ProgramService{db: db} }

// Unit — модуль в программе с прогрессом. Status: done, in_progress или locked.
type Unit struct {
	ID             int64  `gorm:"column:id"`
	Position       int    `gorm:"-"`
	Title          string `gorm:"column:title"`
	Status         string `gorm:"-"`
	CompletedCount int    `gorm:"column:done"`
	TotalCount     int    `gorm:"column:total"`
}

// Program — программа пользователя. GeneratedAt == nil, если её ещё не генерировали.
type Program struct {
	FromLevel       models.CEFRLevel
	ToLevel         models.CEFRLevel
	ProgressPercent int
	GeneratedAt     *time.Time
	Units           []Unit
}

func (s *ProgramService) userLevel(db *gorm.DB, userID int64) (models.CEFRLevel, error) {
	var user users.User
	if err := db.Select("id", "level").First(&user, userID).Error; err != nil {
		return "", err
	}
	if user.Level == nil {
		return "", ErrPlacementRequired
	}
	return *user.Level, nil
}

// Get возвращает программу. Без уровня пользователя ErrPlacementRequired.
// Если программу не генерировали, список пустой и GeneratedAt == nil.
func (s *ProgramService) Get(ctx context.Context, userID int64) (*Program, error) {
	return getProgram(s.db.WithContext(ctx), s, userID)
}

func getProgram(db *gorm.DB, s *ProgramService, userID int64) (*Program, error) {
	userLevel, err := s.userLevel(db, userID)
	if err != nil {
		return nil, err
	}
	program := &Program{FromLevel: userLevel, ToLevel: nextLevel(userLevel), Units: []Unit{}}
	var saved topics.UserProgram
	err = db.Where("user_id = ?", userID).First(&saved).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return program, nil
	}
	if err != nil {
		return nil, err
	}
	program.FromLevel, program.ToLevel, program.GeneratedAt = saved.Level, nextLevel(saved.Level), &saved.GeneratedAt

	if err := db.Raw(`
		SELECT pm.module_id AS id, m.title,
			(SELECT COUNT(*) FROM public.course_module_exercises e WHERE e.module_id = pm.module_id) AS total,
			(SELECT COUNT(*) FROM public.course_module_exercises e
				WHERE e.module_id = pm.module_id AND EXISTS (
					SELECT 1 FROM public.course_exercise_attempts a
					WHERE a.user_id = pm.user_id AND a.module_id = pm.module_id AND a.exercise_id = e.exercise_id)) AS done
		FROM public.user_program_modules pm
		JOIN public.course_modules m ON m.id = pm.module_id
		WHERE pm.user_id = ?
		ORDER BY pm.position, pm.module_id`, userID).Scan(&program.Units).Error; err != nil {
		return nil, err
	}
	var done, total int
	current := false
	for index := range program.Units {
		unit := &program.Units[index]
		unit.Position = index + 1 // позиции могут иметь разрывы после удаления модулей
		done, total = done+unit.CompletedCount, total+unit.TotalCount
		switch {
		case unit.CompletedCount >= unit.TotalCount:
			unit.Status = "done"
		case !current:
			unit.Status, current = "in_progress", true
		default:
			unit.Status = "locked"
		}
	}
	if total > 0 {
		program.ProgressPercent = (done*100 + total/2) / total
	}
	return program, nil
}

// Generate создаёт программу заново: до MaxProgramModules модулей, подходящих по уровню
// (уровень пользователя или следующий) и по выбранным темам. Если темы не выбраны,
// фильтра по темам нет. Уже пройденные модули пропускаются, история попыток остаётся.
func (s *ProgramService) Generate(ctx context.Context, userID int64) (*Program, error) {
	var result *Program
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Блокировка строки пользователя не даёт двум генерациям идти одновременно.
		var user users.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "level").First(&user, userID).Error; err != nil {
			return err
		}
		if user.Level == nil {
			return ErrPlacementRequired
		}
		var topicCount int64
		if err := tx.Model(&topics.UserTopic{}).Where("user_id = ?", userID).Count(&topicCount).Error; err != nil {
			return err
		}
		var moduleIDs []int64
		if err := tx.Raw(`
			SELECT m.id
			FROM public.course_modules m
			JOIN public.course_module_topics mt ON mt.module_id = m.id
			LEFT JOIN public.user_topics ut ON ut.topic_id = mt.topic_id AND ut.user_id = @user
			WHERE array_position(`+levelOrderSQL+`, m.level_from) <= @next
			  AND array_position(`+levelOrderSQL+`, m.level_to) >= @current
			  AND EXISTS (
				SELECT 1 FROM public.course_module_exercises e
				WHERE e.module_id = m.id AND NOT EXISTS (
					SELECT 1 FROM public.course_exercise_attempts a
					WHERE a.user_id = @user AND a.module_id = m.id AND a.exercise_id = e.exercise_id))
			GROUP BY m.id, m.level_from
			HAVING (@topics = 0 OR MIN(ut.position) IS NOT NULL)
			ORDER BY COALESCE(MIN(ut.position), 0), array_position(`+levelOrderSQL+`, m.level_from), m.id
			LIMIT @limit`,
			map[string]any{
				"user": userID, "current": levelPosition(*user.Level), "next": levelPosition(nextLevel(*user.Level)),
				"topics": topicCount, "limit": MaxProgramModules,
			}).Scan(&moduleIDs).Error; err != nil {
			return err
		}

		saved := topics.UserProgram{UserID: userID, Level: *user.Level, GeneratedAt: time.Now().UTC()}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"level", "generated_at"}),
		}).Create(&saved).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&topics.UserProgramModule{}).Error; err != nil {
			return err
		}
		if len(moduleIDs) > 0 {
			rows := make([]topics.UserProgramModule, 0, len(moduleIDs))
			for index, id := range moduleIDs {
				rows = append(rows, topics.UserProgramModule{UserID: userID, ModuleID: id, Position: index + 1})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		program, err := getProgram(tx, s, userID)
		result = program
		return err
	})
	return result, err
}

// Lesson — модуль из программы пользователя: «урок» для экрана прохождения.
type Lesson struct {
	ID            int64            `gorm:"column:id"`
	Title         string           `gorm:"column:title"`
	TopicID       int64            `gorm:"column:topic_id"`
	TopicName     string           `gorm:"column:topic_name"`
	Difficulty    models.CEFRLevel `gorm:"column:difficulty"`
	QuestionCount int              `gorm:"column:question_count"`
}

const lessonSelect = `
	SELECT m.id, m.title, m.level_from AS difficulty,
		COALESCE(t.id, 0) AS topic_id, COALESCE(t.name, '') AS topic_name,
		(SELECT COUNT(*) FROM public.course_module_exercises e WHERE e.module_id = m.id) AS question_count
	FROM public.user_program_modules pm
	JOIN public.course_modules m ON m.id = pm.module_id
	LEFT JOIN LATERAL (
		SELECT t.id, t.name FROM public.course_module_topics mt
		JOIN public.topics t ON t.id = mt.topic_id
		WHERE mt.module_id = m.id ORDER BY t.id LIMIT 1) t ON true
	WHERE pm.user_id = @user`

// ListLessons возвращает модули программы по порядку. Уровень пользователя не нужен.
func (s *ProgramService) ListLessons(ctx context.Context, userID int64, limit, offset int) ([]Lesson, bool, error) {
	var items []Lesson
	err := s.db.WithContext(ctx).Raw(lessonSelect+` ORDER BY pm.position, m.id LIMIT @limit OFFSET @offset`,
		map[string]any{"user": userID, "limit": limit + 1, "offset": offset}).Scan(&items).Error
	if err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// GetLesson возвращает модуль из программы или ErrLessonNotFound.
func (s *ProgramService) GetLesson(ctx context.Context, userID, moduleID int64) (*Lesson, error) {
	var items []Lesson
	err := s.db.WithContext(ctx).Raw(lessonSelect+` AND pm.module_id = @module`,
		map[string]any{"user": userID, "module": moduleID}).Scan(&items).Error
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, ErrLessonNotFound
	}
	return &items[0], nil
}

// LessonExercise — задание для ученика: без ключа и объяснения, элементы перемешаны.
type LessonExercise struct {
	ID           int64
	ModuleID     int64
	Position     int
	Type         models.ExerciseType
	Instruction  string
	QuestionText string
	Content      models.JSON
	Level        models.CEFRLevel
	TopicID      int64
}

type lessonExerciseRow struct {
	topics.CourseExercise
	Position int `gorm:"column:position"`
}

func (s *ProgramService) requireLesson(db *gorm.DB, userID, moduleID int64) error {
	var count int64
	if err := db.Model(&topics.UserProgramModule{}).
		Where("user_id = ? AND module_id = ?", userID, moduleID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return ErrLessonNotFound
	}
	return nil
}

// ListLessonExercises возвращает страницу заданий модуля по порядку прохождения.
func (s *ProgramService) ListLessonExercises(ctx context.Context, userID, moduleID int64, limit, offset int) ([]LessonExercise, bool, error) {
	db := s.db.WithContext(ctx)
	if err := s.requireLesson(db, userID, moduleID); err != nil {
		return nil, false, err
	}
	var rows []lessonExerciseRow
	if err := db.Table("public.course_module_exercises AS me").
		Select("e.*, me.position AS position").
		Joins("JOIN public.course_exercises e ON e.id = me.exercise_id").
		Where("me.module_id = ?", moduleID).
		Order("me.position").Limit(limit + 1).Offset(offset).Scan(&rows).Error; err != nil {
		return nil, false, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]LessonExercise, 0, len(rows))
	for _, row := range rows {
		items = append(items, LessonExercise{
			ID: row.ID, ModuleID: moduleID, Position: row.Position, Type: row.Type,
			Instruction: row.Instruction, QuestionText: row.QuestionText,
			Content: shuffleContent(row.Type, row.Content), Level: row.Level, TopicID: row.TopicID,
		})
	}
	return items, hasMore, nil
}

// shuffleContent перемешивает варианты, правую колонку сопоставления и банк слов,
// чтобы порядок в базе не выдавал ответ. При ошибке разбора отдаёт content как есть.
func shuffleContent(exerciseType models.ExerciseType, raw models.JSON) models.JSON {
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return raw
	}
	key := ""
	switch formatByType[exerciseType] {
	case "single_choice":
		key = "options"
	case "matching":
		key = "right_items"
	case "word_order":
		key = "word_bank"
	}
	if list, ok := fields[key].([]any); ok {
		rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		if encoded, err := json.Marshal(fields); err == nil {
			return encoded
		}
	}
	return raw
}

// AnswerResult — итог проверки ответа.
type AnswerResult struct {
	AttemptID   int64
	ExerciseID  int64
	IsCorrect   bool
	Explanation string
	CreatedAt   time.Time
}

// SubmitAnswer проверяет ответ и сохраняет попытку. Задание должно входить в модуль
// из программы пользователя, иначе ErrLessonNotFound или ErrExerciseNotFound.
func (s *ProgramService) SubmitAnswer(ctx context.Context, userID, moduleID, exerciseID int64, response []byte) (*AnswerResult, error) {
	db := s.db.WithContext(ctx)
	if err := s.requireLesson(db, userID, moduleID); err != nil {
		return nil, err
	}
	var exercise topics.CourseExercise
	err := db.Table("public.course_exercises AS e").Select("e.*").
		Joins("JOIN public.course_module_exercises me ON me.exercise_id = e.id").
		Where("me.module_id = ? AND e.id = ?", moduleID, exerciseID).Take(&exercise).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrExerciseNotFound
	}
	if err != nil {
		return nil, err
	}
	correct, err := CheckAnswer(exercise, response)
	if err != nil {
		return nil, err
	}
	attempt := topics.CourseExerciseAttempt{
		UserID: userID, ModuleID: moduleID, ExerciseID: exerciseID,
		Response: response, IsCorrect: correct, CreatedAt: time.Now().UTC(),
	}
	// Попытка и повторение целевых слов должны сохраниться вместе.
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&attempt).Error; err != nil {
			return err
		}
		_, err := progress.NewService(tx).RecordExerciseResult(ctx, userID, progress.ExerciseRecordInput{
			ExerciseType: exercise.Type, Level: exercise.Level, TopicID: &exercise.TopicID,
			SourceCourseExerciseID: &exercise.ID, Content: exercise.Content,
			AnswerKey: exercise.AnswerKey, IsCorrect: correct,
		})
		return err
	}); err != nil {
		return nil, err
	}
	return &AnswerResult{
		AttemptID: attempt.ID, ExerciseID: exerciseID, IsCorrect: correct,
		Explanation: exercise.Explanation, CreatedAt: attempt.CreatedAt,
	}, nil
}
