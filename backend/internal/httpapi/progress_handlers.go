package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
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
	GetWord(ctx context.Context, userID, wordID int64) (progress.WordView, error)
	SaveWord(ctx context.Context, userID int64, input progress.WordInput) (progress.WordView, bool, error)
	UpdateWord(ctx context.Context, userID, wordID int64, patch progress.WordPatch) (progress.WordView, error)
	GetDictionarySummary(ctx context.Context, userID int64) (progress.DictionarySummary, error)
	GetReviewQueue(ctx context.Context, userID int64, filter progress.ReviewQueueFilter) (progress.ReviewQueueResult, error)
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
		dict.GET("/summary", handler.getSummary)
		dict.GET("/review-queue", handler.getReviewQueue)
		dict.GET("/words", handler.listWords)
		dict.POST("/words", handler.saveWord)
		dict.GET("/words/:id", handler.getWord)
		dict.PATCH("/words/:id", handler.updateWord)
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
	ID                     int64               `json:"id"`
	Word                   string              `json:"word"`
	Translation            *string             `json:"translation"`
	Definition             *string             `json:"definition"`
	ExampleSentence        *string             `json:"example_sentence"`
	Note                   *string             `json:"note"`
	Level                  models.CEFRLevel    `json:"level"`
	TopicID                *int64              `json:"topic_id"`
	SourceExerciseID       *int64              `json:"source_exercise_id"`
	SourceCourseExerciseID *int64              `json:"source_course_exercise_id"`
	Status                 progress.WordStatus `json:"status"`
	Repetitions            int                 `json:"repetitions"`
	CorrectCount           int                 `json:"correct_count"`
	WrongCount             int                 `json:"wrong_count"`
	StabilityDays          float64             `json:"stability_days"`
	Retention              float64             `json:"retention"`
	ForgettingCoefficient  float64             `json:"forgetting_coefficient"`
	NeedsReview            bool                `json:"needs_review"`
	LastReviewedAt         time.Time           `json:"last_reviewed_at"`
	NextReviewAt           time.Time           `json:"next_review_at"`
	CreatedAt              time.Time           `json:"created_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
}

type dictionaryBatchResponse struct {
	Items          []dictionaryWordResponse `json:"items"`
	ExtractedCount int                      `json:"extracted_count"`
}

type dictionarySummaryResponse struct {
	TotalWords                   int                          `json:"total_words"`
	ByStatus                     map[progress.WordStatus]int  `json:"by_status"`
	ByLevel                      map[models.CEFRLevel]int     `json:"by_level"`
	DueForReview                 int                          `json:"due_for_review"`
	AverageRetention             float64                      `json:"average_retention"`
	AverageForgettingCoefficient float64                      `json:"average_forgetting_coefficient"`
}

type reviewQueueResponse struct {
	Items    []dictionaryWordResponse `json:"items"`
	TotalDue int                      `json:"total_due"`
}

type saveDictionaryWordRequest struct {
	Word            string           `json:"word"`
	Translation     *string          `json:"translation"`
	Definition      *string          `json:"definition"`
	ExampleSentence *string          `json:"example_sentence"`
	Note            *string          `json:"note"`
	Level           models.CEFRLevel `json:"level"`
	TopicID         *int64           `json:"topic_id"`
	IsCorrect       *bool            `json:"is_correct"`
}

// optionalField различает отсутствие поля в JSON и явную передачу null (очистку).
type optionalField[T any] struct {
	Set   bool
	Value *T
}

func (f *optionalField[T]) UnmarshalJSON(data []byte) error {
	f.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Value = nil
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	f.Value = &value
	return nil
}

type updateDictionaryWordRequest struct {
	Translation     optionalField[string]           `json:"translation"`
	Definition      optionalField[string]           `json:"definition"`
	ExampleSentence optionalField[string]           `json:"example_sentence"`
	Note            optionalField[string]           `json:"note"`
	Level           optionalField[models.CEFRLevel] `json:"level"`
	TopicID         optionalField[int64]            `json:"topic_id"`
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
		ExampleSentence:        view.ExampleSentence,
		Note:                   view.Note,
		Level:                  view.Level,
		TopicID:                view.TopicID,
		SourceExerciseID:       view.SourceExerciseID,
		SourceCourseExerciseID: view.SourceCourseExerciseID,
		Status:                 view.Status,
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
		UpdatedAt:              view.UpdatedAt,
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

func (h progressHTTPHandler) getSummary(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	summary, err := h.service.GetDictionarySummary(c.Request.Context(), userID)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	c.JSON(http.StatusOK, dictionarySummaryResponse{
		TotalWords:                   summary.TotalWords,
		ByStatus:                     summary.ByStatus,
		ByLevel:                      summary.ByLevel,
		DueForReview:                 summary.DueForReview,
		AverageRetention:             summary.AverageRetention,
		AverageForgettingCoefficient: summary.AverageForgettingCoefficient,
	})
}

func (h progressHTTPHandler) getReviewQueue(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	filter, ok := parseReviewQueueFilter(c)
	if !ok {
		return
	}
	result, err := h.service.GetReviewQueue(c.Request.Context(), userID, filter)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	items := make([]dictionaryWordResponse, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, newDictionaryWordResponse(item))
	}
	c.JSON(http.StatusOK, reviewQueueResponse{
		Items:    items,
		TotalDue: result.TotalDue,
	})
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

func (h progressHTTPHandler) getWord(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wordID, ok := parseCatalogID(c)
	if !ok {
		return
	}
	word, err := h.service.GetWord(c.Request.Context(), userID, wordID)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	c.JSON(http.StatusOK, newDictionaryWordResponse(word))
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
		Word:            request.Word,
		Translation:     request.Translation,
		Definition:      request.Definition,
		ExampleSentence: request.ExampleSentence,
		Note:            request.Note,
		Level:           request.Level,
		TopicID:         request.TopicID,
		IsCorrect:       isCorrect,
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

func (h progressHTTPHandler) updateWord(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	wordID, ok := parseCatalogID(c)
	if !ok {
		return
	}
	var request updateDictionaryWordRequest
	if !decodeStrictJSON(c, &request, progressMaxBodyBytes) {
		return
	}
	patch := progress.WordPatch{
		TranslationSet:     request.Translation.Set,
		Translation:        request.Translation.Value,
		DefinitionSet:      request.Definition.Set,
		Definition:         request.Definition.Value,
		ExampleSentenceSet: request.ExampleSentence.Set,
		ExampleSentence:    request.ExampleSentence.Value,
		NoteSet:            request.Note.Set,
		Note:               request.Note.Value,
		LevelSet:           request.Level.Set,
		TopicIDSet:         request.TopicID.Set,
		TopicID:            request.TopicID.Value,
	}
	if request.Level.Set {
		if request.Level.Value == nil {
			writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "level не может быть null.")
			return
		}
		patch.Level = *request.Level.Value
	}
	updated, err := h.service.UpdateWord(c.Request.Context(), userID, wordID, patch)
	if err != nil {
		writeProgressError(c, err)
		return
	}
	c.JSON(http.StatusOK, newDictionaryWordResponse(updated))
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

func parseDictionaryLevels(c *gin.Context) ([]models.CEFRLevel, bool) {
	parts := splitQueryValues(c.QueryArray("level"))
	if len(parts) > catalogMaxFilterValues {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Слишком много значений в level.")
		return nil, false
	}
	levels := make([]models.CEFRLevel, 0, len(parts))
	for _, part := range parts {
		level := strings.ToUpper(part)
		if !catalogLevels[level] {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "level допускает значения A1, A2, B1, B2, C1, C2.")
			return nil, false
		}
		levels = append(levels, models.CEFRLevel(level))
	}
	return levels, true
}

func parseDictionaryTopicIDs(c *gin.Context) ([]int64, bool) {
	parts := splitQueryValues(c.QueryArray("topic_id"))
	if len(parts) > catalogMaxFilterValues {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Слишком много значений в topic_id.")
		return nil, false
	}
	ids := make([]int64, 0, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "topic_id должен быть списком положительных чисел.")
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

func parseDictionaryFilter(c *gin.Context) (progress.DictionaryFilter, bool) {
	var filter progress.DictionaryFilter
	var ok bool
	if filter.Limit, filter.Offset, ok = parsePagination(c); !ok {
		return filter, false
	}
	if filter.Levels, ok = parseDictionaryLevels(c); !ok {
		return filter, false
	}
	if filter.TopicIDs, ok = parseDictionaryTopicIDs(c); !ok {
		return filter, false
	}

	statusParts := splitQueryValues(c.QueryArray("status"))
	if len(statusParts) > catalogMaxFilterValues {
		writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Слишком много значений в status.")
		return filter, false
	}
	for _, part := range statusParts {
		st := progress.WordStatus(strings.ToLower(part))
		if !progress.IsValidWordStatus(st) {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "status допускает значения new, learning, mastered, needs_review.")
			return filter, false
		}
		filter.Statuses = append(filter.Statuses, st)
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

func parseReviewQueueFilter(c *gin.Context) (progress.ReviewQueueFilter, bool) {
	var filter progress.ReviewQueueFilter
	var ok bool
	if filter.Levels, ok = parseDictionaryLevels(c); !ok {
		return filter, false
	}
	if filter.TopicIDs, ok = parseDictionaryTopicIDs(c); !ok {
		return filter, false
	}
	filter.Limit = progress.DefaultReviewQueueLimit
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > progress.MaxReviewQueueLimit {
			writeAPIError(c, http.StatusBadRequest, "INVALID_QUERY", "Параметр limit должен быть числом от 1 до 50.")
			return filter, false
		}
		filter.Limit = value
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
