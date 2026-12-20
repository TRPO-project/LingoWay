package httpapi

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"lingoway/internal/course"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Самое большое задание (контекст 5000 символов, до 4 байт на символ) помещается с запасом.
const adminCourseMaxBodyBytes = 1 << 18

type adminCourseHTTPHandler struct {
	exercises *course.ExerciseService
	modules   *course.ModuleService
}

// registerAdminCourseRoutes подключает управление курсом к группе администратора
// (Auth, ActiveUser и RequireRole уже применены в router.go).
func registerAdminCourseRoutes(adminGroup *gin.RouterGroup, database *gorm.DB) {
	handler := adminCourseHTTPHandler{
		exercises: course.NewExerciseService(database),
		modules:   course.NewModuleService(database),
	}

	group := adminGroup.Group("/course", privateNoStore())
	{
		group.GET("/exercises", handler.listExercises)
		group.POST("/exercises", handler.createExercise)
		group.GET("/exercises/:id", handler.getExercise)
		group.PUT("/exercises/:id", handler.replaceExercise)
		group.DELETE("/exercises/:id", handler.removeExercise)

		group.GET("/modules", handler.listModules)
		group.POST("/modules", handler.createModule)
		group.GET("/modules/:id", handler.getModule)
		group.PUT("/modules/:id", handler.replaceModule)
		group.DELETE("/modules/:id", handler.removeModule)
	}
}

// --- запросы и ответы ---

// courseExerciseRequest — тело создания и полной замены. Неизвестные поля запрещены.
type courseExerciseRequest struct {
	TopicID      int64               `json:"topic_id"`
	Level        models.CEFRLevel    `json:"level"`
	Type         models.ExerciseType `json:"type"`
	Instruction  string              `json:"instruction"`
	QuestionText string              `json:"question_text"`
	Content      models.JSON         `json:"content"`
	AnswerKey    models.JSON         `json:"answer_key"`
	Explanation  string              `json:"explanation"`
}

type courseExerciseItemResponse struct {
	ID           int64               `json:"id"`
	TopicID      int64               `json:"topic_id"`
	Level        models.CEFRLevel    `json:"level"`
	Type         models.ExerciseType `json:"type"`
	QuestionText string              `json:"question_text"`
	ModulesCount int                 `json:"modules_count"`
	CreatedAt    time.Time           `json:"created_at"`
	UpdatedAt    time.Time           `json:"updated_at"`
}

type courseModuleRefResponse struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// courseExerciseResponse — полное задание для админа, с ключом ответа и объяснением.
// Пользователям задания нужно отдавать другим DTO без этих полей.
type courseExerciseResponse struct {
	courseExerciseItemResponse
	Instruction string                    `json:"instruction"`
	Content     models.JSON               `json:"content"`
	AnswerKey   models.JSON               `json:"answer_key"`
	Explanation string                    `json:"explanation"`
	Modules     []courseModuleRefResponse `json:"modules"`
}

func newCourseModuleRefs(modules []course.ModuleRef) []courseModuleRefResponse {
	response := make([]courseModuleRefResponse, 0, len(modules))
	for _, module := range modules {
		response = append(response, courseModuleRefResponse{ID: module.ID, Title: module.Title})
	}
	return response
}

func newCourseExerciseResponse(detail *course.ExerciseDetail) courseExerciseResponse {
	e := detail.Exercise
	return courseExerciseResponse{
		courseExerciseItemResponse: courseExerciseItemResponse{
			ID: e.ID, TopicID: e.TopicID, Level: e.Level, Type: e.Type, QuestionText: e.QuestionText,
			ModulesCount: len(detail.Modules), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		},
		Instruction: e.Instruction, Content: e.Content, AnswerKey: e.AnswerKey,
		Explanation: e.Explanation, Modules: newCourseModuleRefs(detail.Modules),
	}
}

// --- обработчики ---

func (h adminCourseHTTPHandler) listExercises(c *gin.Context) {
	filter, ok := parseCourseExerciseFilter(c)
	if !ok {
		return
	}
	items, hasMore, err := h.exercises.List(c.Request.Context(), filter)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	response := make([]courseExerciseItemResponse, 0, len(items))
	for _, item := range items {
		response = append(response, courseExerciseItemResponse{
			ID: item.ID, TopicID: item.TopicID, Level: item.Level, Type: item.Type,
			QuestionText: item.QuestionText, ModulesCount: item.ModulesCount,
			CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		})
	}
	c.JSON(http.StatusOK, catalogPage[courseExerciseItemResponse]{
		Items: response, Limit: filter.Limit, Offset: filter.Offset, HasMore: hasMore,
	})
}

func (h adminCourseHTTPHandler) getExercise(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	detail, err := h.exercises.Get(c.Request.Context(), id)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusOK, newCourseExerciseResponse(detail))
}

func (h adminCourseHTTPHandler) createExercise(c *gin.Context) {
	input, ok := decodeCourseExerciseInput(c)
	if !ok {
		return
	}
	detail, err := h.exercises.Create(c.Request.Context(), input)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusCreated, newCourseExerciseResponse(detail))
}

func (h adminCourseHTTPHandler) replaceExercise(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	input, ok := decodeCourseExerciseInput(c)
	if !ok {
		return
	}
	detail, err := h.exercises.Replace(c.Request.Context(), id, input)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusOK, newCourseExerciseResponse(detail))
}

func (h adminCourseHTTPHandler) removeExercise(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	if err := h.exercises.Delete(c.Request.Context(), id); err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- разбор запроса и ошибки ---

func decodeCourseExerciseInput(c *gin.Context) (course.ExerciseInput, bool) {
	var request courseExerciseRequest
	if !decodeStrictJSON(c, &request, adminCourseMaxBodyBytes) {
		return course.ExerciseInput{}, false
	}
	return course.ExerciseInput{
		TopicID: request.TopicID, Level: request.Level, Type: request.Type,
		Instruction: request.Instruction, QuestionText: request.QuestionText,
		Content: request.Content, AnswerKey: request.AnswerKey, Explanation: request.Explanation,
	}, true
}

// queryList разбирает «a,b» или повторы параметра; каждое значение проверяет valid.
func queryList(c *gin.Context, name string, valid func(string) bool) ([]string, bool) {
	parts := splitQueryValues(c.QueryArray(name))
	if len(parts) > catalogMaxFilterValues {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Слишком много значений в "+name+".")
		return nil, false
	}
	for _, part := range parts {
		if !valid(part) {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Недопустимое значение в "+name+".")
			return nil, false
		}
	}
	return parts, true
}

func parseCourseExerciseFilter(c *gin.Context) (course.ExerciseFilter, bool) {
	var filter course.ExerciseFilter
	var ok bool
	if filter.Limit, filter.Offset, ok = parsePagination(c); !ok {
		return filter, false
	}
	topicParts, ok := queryList(c, "topic_id", func(value string) bool {
		id, err := strconv.ParseInt(value, 10, 64)
		return err == nil && id > 0
	})
	if !ok {
		return filter, false
	}
	for _, part := range topicParts {
		id, _ := strconv.ParseInt(part, 10, 64)
		filter.TopicIDs = append(filter.TopicIDs, id)
	}
	levels, ok := queryList(c, "level", func(value string) bool { return catalogLevels[strings.ToUpper(value)] })
	if !ok {
		return filter, false
	}
	for _, level := range levels {
		filter.Levels = append(filter.Levels, strings.ToUpper(level))
	}
	if filter.Types, ok = queryList(c, "type", course.IsExerciseType); !ok {
		return filter, false
	}
	switch c.Query("unused") {
	case "":
	case "true", "false":
		value := c.Query("unused") == "true"
		filter.Unused = &value
	default:
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "unused допускает значения true и false.")
		return filter, false
	}
	filter.Search = strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(filter.Search) > catalogMaxSearchLength {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Поисковый запрос не длиннее 100 символов.")
		return filter, false
	}
	return filter, true
}

// writeCourseConflict отвечает 409 и перечисляет модули, из-за которых действие запрещено.
func writeCourseConflict(c *gin.Context, code, message string, modules []course.ModuleRef) {
	c.JSON(http.StatusConflict, gin.H{"error": gin.H{
		"code": code, "message": message, "modules": newCourseModuleRefs(modules),
	}})
}

// writeAdminCourseError не отдаёт клиенту внутренние ошибки, только пишет их в лог.
func writeAdminCourseError(c *gin.Context, err error) {
	var validation *course.ValidationError
	var inUse *course.ExerciseInUseError
	var conflict *course.ExerciseConflictError
	var missing *course.ExercisesNotFoundError
	var incompatible *course.IncompatibleExercisesError
	switch {
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, course.ErrTopicNotFound):
		writeAPIError(c, http.StatusUnprocessableEntity, "TOPIC_NOT_FOUND", "Тема не найдена.")
	case errors.Is(err, course.ErrExerciseNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
	case errors.As(err, &inUse):
		writeCourseConflict(c, "EXERCISE_IN_USE",
			"Задание входит в модули. Уберите его из модулей, затем удалите.", inUse.Modules)
	case errors.As(err, &conflict):
		writeCourseConflict(c, "EXERCISE_MODULE_CONFLICT",
			"Новые тема или уровень не подходят модулям, в которые входит задание.", conflict.Modules)
	case errors.Is(err, course.ErrModuleNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Модуль не найден.")
	case errors.As(err, &missing):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
			"code": "EXERCISE_NOT_FOUND", "message": "Некоторых заданий не существует.",
			"exercise_ids": missing.IDs,
		}})
	case errors.As(err, &incompatible):
		items := make([]gin.H, 0, len(incompatible.Items))
		for _, item := range incompatible.Items {
			items = append(items, gin.H{"id": item.ID, "reason": item.Reason})
		}
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": gin.H{
			"code":      "EXERCISE_INCOMPATIBLE",
			"message":   "Тема или уровень некоторых заданий не подходят модулю.",
			"exercises": items,
		}})
	default:
		log.Printf("admin course: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
