package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"lingoway/internal/course"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Тело ответа: объект response с форматом, зависящим от типа задания.
const lessonAnswerMaxBodyBytes = 1 << 14

type programHTTPHandler struct {
	service *course.ProgramService
}

// registerProgramRoutes подключает программу обучения и прохождение заданий курса.
// «Урок» равен модулю из программы пользователя: id урока совпадает с id модуля.
// Имя параметра lesson_id совпадает с моками, иначе мок и реальный маршрут конфликтуют.
func registerProgramRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := programHTTPHandler{service: course.NewProgramService(database)}

	program := protected.Group("/me/program", privateNoStore())
	{
		program.GET("", handler.getProgram)
		program.POST("", handler.generateProgram)
	}
	lessons := protected.Group("/lessons", privateNoStore())
	{
		lessons.GET("", handler.listLessons)
		lessons.GET("/:lesson_id", handler.getLesson)
		lessons.GET("/:lesson_id/exercises", handler.listLessonExercises)
		lessons.POST("/:lesson_id/exercises/:exercise_id/answers", handler.submitAnswer)
	}
}

type programUnitResponse struct {
	ID               int64  `json:"id"`
	Position         int    `json:"position"`
	Title            string `json:"title"`
	Status           string `json:"status"`
	CompletedLessons int    `json:"completed_lessons"` // выполнено заданий
	TotalLessons     int    `json:"total_lessons"`     // всего заданий
	LessonID         int64  `json:"lesson_id"`
}

type programResponse struct {
	FromLevel       models.CEFRLevel      `json:"from_level"`
	ToLevel         models.CEFRLevel      `json:"to_level"`
	ProgressPercent int                   `json:"progress_percent"`
	GeneratedAt     *time.Time            `json:"generated_at"`
	Units           []programUnitResponse `json:"units"`
}

func newProgramResponse(program *course.Program) programResponse {
	units := make([]programUnitResponse, 0, len(program.Units))
	for _, unit := range program.Units {
		units = append(units, programUnitResponse{
			ID: unit.ID, Position: unit.Position, Title: unit.Title, Status: unit.Status,
			CompletedLessons: unit.CompletedCount, TotalLessons: unit.TotalCount, LessonID: unit.ID,
		})
	}
	return programResponse{
		FromLevel: program.FromLevel, ToLevel: program.ToLevel, ProgressPercent: program.ProgressPercent,
		GeneratedAt: program.GeneratedAt, Units: units,
	}
}

func (h programHTTPHandler) getProgram(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	program, err := h.service.Get(c.Request.Context(), userID)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	c.JSON(http.StatusOK, newProgramResponse(program))
}

func (h programHTTPHandler) generateProgram(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	program, err := h.service.Generate(c.Request.Context(), userID)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	c.JSON(http.StatusOK, newProgramResponse(program))
}

type lessonSummaryResponse struct {
	ID            int64            `json:"id"`
	Title         string           `json:"title"`
	TopicID       int64            `json:"topic_id"`
	TopicName     string           `json:"topic_name"`
	Difficulty    models.CEFRLevel `json:"difficulty"`
	ModuleID      int64            `json:"module_id"`
	QuestionCount int              `json:"question_count"`
}

// lessonResponse: теории и словаря у модулей курса нет, поля приходят пустыми.
type lessonResponse struct {
	lessonSummaryResponse
	Theory     []string `json:"theory"`
	Vocabulary []string `json:"vocabulary"`
}

func newLessonSummary(lesson course.Lesson) lessonSummaryResponse {
	return lessonSummaryResponse{
		ID: lesson.ID, Title: lesson.Title, TopicID: lesson.TopicID, TopicName: lesson.TopicName,
		Difficulty: lesson.Difficulty, ModuleID: lesson.ID, QuestionCount: lesson.QuestionCount,
	}
}

func parseLessonID(c *gin.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id < 1 {
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Урок не найден.")
		return 0, false
	}
	return id, true
}

func (h programHTTPHandler) listLessons(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	limit, offset, ok := parsePagination(c)
	if !ok {
		return
	}
	lessons, hasMore, err := h.service.ListLessons(c.Request.Context(), userID, limit, offset)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	items := make([]lessonSummaryResponse, 0, len(lessons))
	for _, lesson := range lessons {
		items = append(items, newLessonSummary(lesson))
	}
	c.JSON(http.StatusOK, catalogPage[lessonSummaryResponse]{Items: items, Limit: limit, Offset: offset, HasMore: hasMore})
}

func (h programHTTPHandler) getLesson(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	lessonID, ok := parseLessonID(c, "lesson_id")
	if !ok {
		return
	}
	lesson, err := h.service.GetLesson(c.Request.Context(), userID, lessonID)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	c.JSON(http.StatusOK, lessonResponse{
		lessonSummaryResponse: newLessonSummary(*lesson), Theory: []string{}, Vocabulary: []string{},
	})
}

// lessonExerciseResponse повторяет формат заданий BE3 (GET /api/modules/{id}/exercises),
// чтобы экран прохождения работал без изменений. Ключа ответа и объяснения здесь нет.
type lessonExerciseResponse struct {
	ID           int64               `json:"id"`
	ModuleID     int64               `json:"module_id"`
	Position     int                 `json:"position"`
	Type         models.ExerciseType `json:"type"`
	Instruction  string              `json:"instruction"`
	QuestionText string              `json:"question_text"`
	Content      models.JSON         `json:"content"`
	Level        models.CEFRLevel    `json:"level"`
	TopicID      int64               `json:"topic_id"`
}

func (h programHTTPHandler) listLessonExercises(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	lessonID, ok := parseLessonID(c, "lesson_id")
	if !ok {
		return
	}
	limit, offset, ok := parseExercisePage(c)
	if !ok {
		return
	}
	exercises, hasMore, err := h.service.ListLessonExercises(c.Request.Context(), userID, lessonID, limit, offset)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	items := make([]lessonExerciseResponse, 0, len(exercises))
	for _, e := range exercises {
		items = append(items, lessonExerciseResponse{
			ID: e.ID, ModuleID: e.ModuleID, Position: e.Position, Type: e.Type,
			Instruction: e.Instruction, QuestionText: e.QuestionText, Content: e.Content,
			Level: e.Level, TopicID: e.TopicID,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset, "has_more": hasMore})
}

type lessonAnswerRequest struct {
	Response json.RawMessage `json:"response"`
}

// submitAnswer проверяет ответ сразу и отвечает 201 в формате ответа из моков.
func (h programHTTPHandler) submitAnswer(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	lessonID, ok := parseLessonID(c, "lesson_id")
	if !ok {
		return
	}
	exerciseID, err := strconv.ParseInt(c.Param("exercise_id"), 10, 64)
	if err != nil || exerciseID < 1 {
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
		return
	}
	var request lessonAnswerRequest
	if !decodeStrictJSON(c, &request, lessonAnswerMaxBodyBytes) {
		return
	}
	if len(request.Response) == 0 {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Нужно поле response.")
		return
	}
	result, err := h.service.SubmitAnswer(c.Request.Context(), userID, lessonID, exerciseID, request.Response)
	if err != nil {
		writeProgramError(c, err)
		return
	}
	score := 0
	if result.IsCorrect {
		score = 1
	}
	c.JSON(http.StatusCreated, gin.H{
		"id":          result.AttemptID,
		"exercise_id": result.ExerciseID,
		"response":    request.Response,
		"status":      models.AnswerChecked,
		"score":       score,
		"is_correct":  result.IsCorrect,
		"feedback":    result.Explanation,
		"error":       nil,
		"created_at":  result.CreatedAt,
		"checked_at":  result.CreatedAt,
	})
}

func writeProgramError(c *gin.Context, err error) {
	var validation *course.ValidationError
	switch {
	case errors.Is(err, course.ErrPlacementRequired):
		writeAPIError(c, http.StatusConflict, "PLACEMENT_REQUIRED", "Сначала пройдите тест уровня.")
	case errors.Is(err, course.ErrLessonNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Урок не найден.")
	case errors.Is(err, course.ErrExerciseNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, gorm.ErrRecordNotFound):
		writeAPIError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не найден. Войдите заново.")
	default:
		log.Printf("program: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
