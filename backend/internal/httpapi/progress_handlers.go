package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"lingoway/internal/models"
	"lingoway/internal/progress"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const progressMaxBodyBytes = 1 << 14

type progressService interface {
	GetProgress(ctx context.Context, userID int64) (progress.ProgressReport, error)
	ListDictionary(ctx context.Context, userID int64, filter progress.DictionaryFilter) ([]progress.WordView, bool, error)
	SaveWord(ctx context.Context, userID int64, input progress.WordInput) (progress.WordView, bool, error)
	RecordFromModuleExercise(ctx context.Context, userID, exerciseID int64, isCorrect bool) ([]progress.WordView, error)
	RecordFromCourseExercise(ctx context.Context, userID, courseExerciseID int64, isCorrect bool) ([]progress.WordView, error)
	ReviewWord(ctx context.Context, userID, wordID int64, isCorrect bool) (progress.WordView, error)
	DeleteWord(ctx context.Context, userID, wordID int64) error
}

type progressHTTPHandler struct {
	service progressService
}

// registerProgressRoutes подключает маршруты прогресса по уровням CEFR
// и личного словаря пользователя. Группа protected уже применяет Auth и ActiveUser.
func registerProgressRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := progressHTTPHandler{service: progress.NewService(database)}

	protected.GET("/me/progress", privateNoStore(), handler.getProgress)

	dict := protected.Group("/me/dictionary", privateNoStore())
	{
		dict.GET("/words", handler.listWords)
		dict.POST("/words", handler.saveWord)
		dict.POST("/words/:id/review", handler.reviewWord)
		dict.DELETE("/words/:id", handler.deleteWord)
		dict.POST("/from-exercise", handler.recordFromExercise)
	}
}

// --- DTO ответов и запросов ---

type progressSummaryResponse struct {
	TotalWords                   int     `json:"total_words"`
	EffectiveWords               float64 `json:"effective_words"`
	AverageRetention             float64 `json:"average_retention"`
	AverageForgettingCoefficient float64 `json:"average_forgetting_coefficient"`
	WordsDueForReview            int     `json:"words_due_for_review"`
}

type levelProgressResponse struct {
	FromLevel             models.CEFRLevel `json:"from_level"`
	ToLevel               models.CEFRLevel `json:"to_level"`
	TargetWords           int              `json:"target_words"`
	WordsTotal            int              `json:"words_total"`
	EffectiveWords        float64          `json:"effective_words"`
	ProgressPercent       float64          `json:"progress_percent"`
	AverageRetention      float64          `json:"average_retention"`
	ForgettingCoefficient float64          `json:"forgetting_coefficient"`
	WordsDueForReview     int              `json:"words_due_for_review"`
}

type forgettingModelResponse struct {
	Formula              string  `json:"formula"`
	InitialStabilityDays float64 `json:"initial_stability_days"`
	ReviewThreshold      float64 `json:"review_threshold"`
}

type progressResponse struct {
	Summary         progressSummaryResponse `json:"summary"`
	Levels          []levelProgressResponse `json:"levels"`
	ForgettingModel forgettingModelResponse `json:"forgetting_model"`
}

type dictionaryWordResponse struct {
	ID                     int64            `json:"id"`
	Word                   string           `json:"word"`
	Translation            *string          `json:"translation"`
	Definition             *string          `json:"definition"`
	Level                  models.CEFRLevel `json:"level"`
	TopicID                *int64           `json:"topic_id"`
	SourceExerciseID       *int64           `json:"source_exercise_id"`
	SourceCourseExerciseID *int64           `json:"source_course_exercise_id"`
	Repetitions            int              `json:"repetitions"`
	CorrectCount           int              `json:"correct_count"`
	WrongCount             int              `json:"wrong_count"`
	StabilityDays          float64          `json:"stability_days"`
	Retention              float64          `json:"retention"`
	ForgettingCoefficient  float64          `json:"forgetting_coefficient"`
	NeedsReview            bool             `json:"needs_review"`
	LastReviewedAt         time.Time        `json:"last_reviewed_at"`
	NextReviewAt           time.Time        `json:"next_review_at"`
	CreatedAt              time.Time        `json:"created_at"`
}

type dictionaryBatchResponse struct {
	Items          []dictionaryWordResponse `json:"items"`
	ExtractedCount int                      `json:"extracted_count"`
}

type saveDictionaryWordRequest struct {
	Word        string           `json:"word"`
	Translation *string          `json:"translation"`
	Definition  *string          `json:"definition"`
	Level       models.CEFRLevel `json:"level"`
	TopicID     *int64           `json:"topic_id"`
	IsCorrect   *bool            `json:"is_correct"`
}

type recordExerciseWordsRequest struct {
	ExerciseID       *int64 `json:"exercise_id"`
	CourseExerciseID *int64 `json:"course_exercise_id"`
	IsCorrect        *bool  `json:"is_correct"`
}

type reviewWordRequest struct {
	IsCorrect *bool `json:"is_correct"`
}

func newProgressResponse(report progress.ProgressReport) progressResponse {
	levels := make([]levelProgressResponse, 0, len(report.Levels))
	for _, item := range report.Levels {
		levels = append(levels, levelProgressResponse{
			FromLevel:             item.FromLevel,
			ToLevel:               item.ToLevel,
			TargetWords:           item.TargetWords,
			WordsTotal:            item.WordsTotal,
			EffectiveWords:        item.EffectiveWords,
			ProgressPercent:       item.ProgressPercent,
			AverageRetention:      item.AverageRetention,
			ForgettingCoefficient: item.ForgettingCoefficient,
			WordsDueForReview:     item.WordsDueForReview,
		})
	}
	return progressResponse{
		Summary: progressSummaryResponse{
			TotalWords:                   report.Summary.TotalWords,
			EffectiveWords:               report.Summary.EffectiveWords,
			AverageRetention:             report.Summary.AverageRetention,
			AverageForgettingCoefficient: report.Summary.AverageForgettingCoefficient,
			WordsDueForReview:            report.Summary.WordsDueForReview,
		},
		Levels: levels,
		ForgettingModel: forgettingModelResponse{
			Formula:              progress.ForgettingFormula,
			InitialStabilityDays: progress.InitialStabilityDays,
			ReviewThreshold:      progress.ReviewThreshold,
		},
	}
}

func newDictionaryWordResponse(view progress.WordView) dictionaryWordResponse {
	return dictionaryWordResponse{
		ID:                     view.ID,
		Word:                   view.Word,
		Translation:            view.Translation,
		Definition:             view.Definition,
		Level:                  view.Level,
		TopicID:                view.TopicID,
		SourceExerciseID:       view.SourceExerciseID,
		SourceCourseExerciseID: view.SourceCourseExerciseID,
		Repetitions:            view.Repetitions,
		CorrectCount:           view.CorrectCount,
		WrongCount:             view.WrongCount,
		StabilityDays:          view.StabilityDays,
		Retention:              view.Retention,
		ForgettingCoefficient:  view.ForgettingCoefficient,
		NeedsReview:            view.NeedsReview,
		LastReviewedAt:         view.LastReviewedAt,
		NextReviewAt:           view.NextReviewAt,
		CreatedAt:              view.CreatedAt,
	}
}

// --- обработчики ---

func (h progressHTTPHandler) getProgress(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	report, err := h.service.GetProgress(c.Request.Context(), userID)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	c.JSON(http.StatusOK, newProgressResponse(report))
}

func (h progressHTTPHandler) listWords(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	filter, ok := parseDictionaryFilter(c)
	if !ok {
		return
	}
	items, hasMore, err := h.service.ListDictionary(c.Request.Context(), userID, filter)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	response := make([]dictionaryWordResponse, 0, len(items))
	for _, item := range items {
		response = append(response, newDictionaryWordResponse(item))
	}
	c.JSON(http.StatusOK, catalogPage[dictionaryWordResponse]{
		Items:   response,
		Limit:   filter.Limit,
		Offset:  filter.Offset,
		HasMore: hasMore,
	})
}

func (h progressHTTPHandler) saveWord(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var request saveDictionaryWordRequest
	if !decodeStrictJSON(c, &request, progressMaxBodyBytes) {
		return
	}
	isCorrect := true
	if request.IsCorrect != nil {
		isCorrect = *request.IsCorrect
	}
	input := progress.WordInput{
		Word:        request.Word,
		Translation: request.Translation,
		Definition:  request.Definition,
		Level:       request.Level,
		TopicID:     request.TopicID,
		IsCorrect:   isCorrect,
	}
	saved, created, err := h.service.SaveWord(c.Request.Context(), userID, input)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, newDictionaryWordResponse(saved))
}

func (h progressHTTPHandler) recordFromExercise(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var request recordExerciseWordsRequest
	if !decodeStrictJSON(c, &request, progressMaxBodyBytes) {
		return
	}
	hasExercise := request.ExerciseID != nil
	hasCourseExercise := request.CourseExerciseID != nil
	if hasExercise == hasCourseExercise {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Укажите ровно одно поле: exercise_id или course_exercise_id.")
		return
	}
	if request.IsCorrect == nil {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Поле is_correct обязательно.")
		return
	}

	var items []progress.WordView
	var err error
	if hasExercise {
		if *request.ExerciseID < 1 {
			writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "exercise_id должно быть положительным числом.")
			return
		}
		items, err = h.service.RecordFromModuleExercise(c.Request.Context(), userID, *request.ExerciseID, *request.IsCorrect)
	} else {
		if *request.CourseExerciseID < 1 {
			writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "course_exercise_id должно быть положительным числом.")
			return
		}
		items, err = h.service.RecordFromCourseExercise(c.Request.Context(), userID, *request.CourseExerciseID, *request.IsCorrect)
	}
	if err != nil {
		writeProgressError(c, err)
		return
	}

	response := make([]dictionaryWordResponse, 0, len(items))
	for _, item := range items {
		response = append(response, newDictionaryWordResponse(item))
	}
	c.JSON(http.StatusOK, dictionaryBatchResponse{
		Items:          response,
		ExtractedCount: len(response),
	})
}

func (h progressHTTPHandler) reviewWord(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wordID, ok := parseCatalogID(c)
	if !ok {
		return
	}
	var request reviewWordRequest
	if !decodeStrictJSON(c, &request, progressMaxBodyBytes) {
		return
	}
	if request.IsCorrect == nil {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Поле is_correct обязательно.")
		return
	}
	updated, err := h.service.ReviewWord(c.Request.Context(), userID, wordID, *request.IsCorrect)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	c.JSON(http.StatusOK, newDictionaryWordResponse(updated))
}

func (h progressHTTPHandler) deleteWord(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wordID, ok := parseCatalogID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteWord(c.Request.Context(), userID, wordID); err != nil {
		writeProgressError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- разбор параметров и ошибки ---

func parseDictionaryFilter(c *gin.Context) (progress.DictionaryFilter, bool) {
	var filter progress.DictionaryFilter
	var ok bool
	if filter.Limit, filter.Offset, ok = parsePagination(c); !ok {
		return filter, false
	}

	levelParts := splitQueryValues(c.QueryArray("level"))
	if len(levelParts) > catalogMaxFilterValues {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Слишком много значений в level.")
		return filter, false
	}
	for _, part := range levelParts {
		level := strings.ToUpper(part)
		if !catalogLevels[level] {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "level допускает значения A1, A2, B1, B2, C1, C2.")
			return filter, false
		}
		filter.Levels = append(filter.Levels, models.CEFRLevel(level))
	}

	switch c.Query("needs_review") {
	case "":
	case "true":
		value := true
		filter.NeedsReview = &value
	case "false":
		value := false
		filter.NeedsReview = &value
	default:
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "needs_review допускает значения true и false.")
		return filter, false
	}

	filter.Search = strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(filter.Search) > catalogMaxSearchLength {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Поисковый запрос не длиннее 100 символов.")
		return filter, false
	}
	return filter, true
}

func writeProgressError(c *gin.Context, err error) {
	var validation *progress.ValidationError
	switch {
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, progress.ErrUserNotFound):
		writeAPIError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не найден. Войдите заново.")
	case errors.Is(err, progress.ErrTopicNotFound):
		writeAPIError(c, http.StatusUnprocessableEntity, "TOPIC_NOT_FOUND", "Тема не найдена.")
	case errors.Is(err, progress.ErrWordNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Слово не найдено в словаре.")
	case errors.Is(err, progress.ErrExerciseNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Задание не найдено.")
	default:
		log.Printf("progress: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
