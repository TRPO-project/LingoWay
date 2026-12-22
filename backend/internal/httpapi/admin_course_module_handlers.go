package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"lingoway/internal/course"
	"lingoway/internal/models"

	"github.com/gin-gonic/gin"
)

// В теле до 3 тем и 99 заданий, достаточно небольшого лимита.
const adminCourseModuleMaxBodyBytes = 1 << 16

// courseModuleRequest — тело создания и полной замены. Неизвестные поля запрещены.
type courseModuleRequest struct {
	Title       string           `json:"title"`
	LevelFrom   models.CEFRLevel `json:"level_from"`
	LevelTo     models.CEFRLevel `json:"level_to"`
	TopicIDs    []int64          `json:"topic_ids"`
	ExerciseIDs []int64          `json:"exercise_ids"`
}

type courseModuleItemResponse struct {
	ID             int64            `json:"id"`
	Title          string           `json:"title"`
	LevelFrom      models.CEFRLevel `json:"level_from"`
	LevelTo        models.CEFRLevel `json:"level_to"`
	TopicIDs       []int64          `json:"topic_ids"`
	ExercisesCount int              `json:"exercises_count"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

type courseModuleExerciseResponse struct {
	ID           int64               `json:"id"`
	TopicID      int64               `json:"topic_id"`
	Level        models.CEFRLevel    `json:"level"`
	Type         models.ExerciseType `json:"type"`
	QuestionText string              `json:"question_text"`
}

// courseModuleResponse — модуль с заданиями по порядку. Ключей ответов здесь нет.
type courseModuleResponse struct {
	courseModuleItemResponse
	Exercises []courseModuleExerciseResponse `json:"exercises"`
}

func newCourseModuleResponse(detail *course.ModuleDetail) courseModuleResponse {
	module := detail.Module
	exercises := make([]courseModuleExerciseResponse, 0, len(detail.Exercises))
	for _, e := range detail.Exercises {
		exercises = append(exercises, courseModuleExerciseResponse{
			ID: e.ID, TopicID: e.TopicID, Level: e.Level, Type: e.Type, QuestionText: e.QuestionText,
		})
	}
	return courseModuleResponse{
		courseModuleItemResponse: courseModuleItemResponse{
			ID: module.ID, Title: module.Title, LevelFrom: module.LevelFrom, LevelTo: module.LevelTo,
			TopicIDs: detail.TopicIDs, ExercisesCount: len(exercises),
			CreatedAt: module.CreatedAt, UpdatedAt: module.UpdatedAt,
		},
		Exercises: exercises,
	}
}

func (h adminCourseHTTPHandler) listModules(c *gin.Context) {
	filter, ok := parseCourseModuleFilter(c)
	if !ok {
		return
	}
	items, hasMore, err := h.modules.List(c.Request.Context(), filter)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	response := make([]courseModuleItemResponse, 0, len(items))
	for _, item := range items {
		response = append(response, courseModuleItemResponse{
			ID: item.ID, Title: item.Title, LevelFrom: item.LevelFrom, LevelTo: item.LevelTo,
			TopicIDs: item.TopicIDs, ExercisesCount: item.ExercisesCount,
			CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		})
	}
	c.JSON(http.StatusOK, catalogPage[courseModuleItemResponse]{
		Items: response, Limit: filter.Limit, Offset: filter.Offset, HasMore: hasMore,
	})
}

func (h adminCourseHTTPHandler) getModule(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	detail, err := h.modules.Get(c.Request.Context(), id)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusOK, newCourseModuleResponse(detail))
}

func (h adminCourseHTTPHandler) createModule(c *gin.Context) {
	input, ok := decodeCourseModuleInput(c)
	if !ok {
		return
	}
	detail, err := h.modules.Create(c.Request.Context(), input)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusCreated, newCourseModuleResponse(detail))
}

func (h adminCourseHTTPHandler) replaceModule(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	input, ok := decodeCourseModuleInput(c)
	if !ok {
		return
	}
	detail, err := h.modules.Replace(c.Request.Context(), id, input)
	if err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.JSON(http.StatusOK, newCourseModuleResponse(detail))
}

func (h adminCourseHTTPHandler) removeModule(c *gin.Context) {
	id, ok := parseCatalogID(c)
	if !ok {
		return
	}
	if err := h.modules.Delete(c.Request.Context(), id); err != nil {
		writeAdminCourseError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func decodeCourseModuleInput(c *gin.Context) (course.ModuleInput, bool) {
	var request courseModuleRequest
	if !decodeStrictJSON(c, &request, adminCourseModuleMaxBodyBytes) {
		return course.ModuleInput{}, false
	}
	return course.ModuleInput{
		Title: request.Title, LevelFrom: request.LevelFrom, LevelTo: request.LevelTo,
		TopicIDs: request.TopicIDs, ExerciseIDs: request.ExerciseIDs,
	}, true
}

func parseCourseModuleFilter(c *gin.Context) (course.ModuleFilter, bool) {
	var filter course.ModuleFilter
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
	filter.Search = strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(filter.Search) > catalogMaxSearchLength {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Поисковый запрос не длиннее 100 символов.")
		return filter, false
	}
	return filter, true
}
