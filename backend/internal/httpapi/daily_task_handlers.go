package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"lingoway/internal/daily"
	"lingoway/internal/models"
	"lingoway/internal/models/topics"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const dailyTaskMaxBodyBytes = 1 << 14

type dailyTaskService interface {
	GetOrCreateToday(ctx context.Context, userID int64) (daily.TaskView, error)
	SubmitItemAnswer(ctx context.Context, userID, itemID int64, rawResponse json.RawMessage) (daily.AnswerOutcome, error)
	ListHistory(ctx context.Context, userID int64, limit, offset int) ([]daily.TaskSummary, bool, error)
}

type dailyTaskHTTPHandler struct {
	service dailyTaskService
}

// registerDailyTaskRoutes подключает маршруты «Задания дня».
// Группа protected уже применяет middleware.Auth и middleware.ActiveUser.
func registerDailyTaskRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := dailyTaskHTTPHandler{service: daily.NewService(database)}

	group := protected.Group("/me/daily-task", privateNoStore())
	{
		group.GET("", handler.getToday)
		group.POST("/items/:id/answer", handler.submitItemAnswer)
		group.GET("/history", handler.listHistory)
	}
}

// --- DTO ответов и запросов ---

type dailyTaskSummaryResponse struct {
	ID                   int64                  `json:"id"`
	Date                 string                 `json:"date"`
	Status               topics.DailyTaskStatus `json:"status"`
	TotalItems           int                    `json:"total_items"`
	CompletedItems       int                    `json:"completed_items"`
	CorrectItems         int                    `json:"correct_items"`
	DictionaryWordsCount int                    `json:"dictionary_words_count"`
	CreatedAt            time.Time              `json:"created_at"`
	CompletedAt          *time.Time             `json:"completed_at"`
}

type dailyTaskItemResponse struct {
	ID                  int64                      `json:"id"`
	Position            int                        `json:"position"`
	Source              topics.DailyTaskItemSource `json:"source"`
	DictionaryWordID    *int64                     `json:"dictionary_word_id"`
	CourseExerciseID    *int64                     `json:"course_exercise_id"`
	PlacementQuestionID *int64                     `json:"placement_question_id"`
	Level               models.CEFRLevel           `json:"level"`
	Type                string                     `json:"type"`
	Instruction         string                     `json:"instruction"`
	QuestionText        string                     `json:"question_text"`
	Content             models.JSON                `json:"content"`
	Answered            bool                       `json:"answered"`
	IsCorrect           *bool                      `json:"is_correct"`
	Explanation         *string                    `json:"explanation"`
	AnsweredAt          *time.Time                 `json:"answered_at"`
}

type dailyTaskResponse struct {
	dailyTaskSummaryResponse
	Items []dailyTaskItemResponse `json:"items"`
}

type dailyTaskAnswerRequest struct {
	Response json.RawMessage `json:"response"`
}

type dailyTaskAnswerResponse struct {
	Item                   dailyTaskItemResponse    `json:"item"`
	DailyTask              dailyTaskSummaryResponse `json:"daily_task"`
	DictionaryReviewSynced bool                     `json:"dictionary_review_synced"`
}

func newDailyTaskSummaryResponse(s daily.TaskSummary) dailyTaskSummaryResponse {
	return dailyTaskSummaryResponse{
		ID:                   s.ID,
		Date:                 s.Date,
		Status:               s.Status,
		TotalItems:           s.TotalItems,
		CompletedItems:       s.CompletedItems,
		CorrectItems:         s.CorrectItems,
		DictionaryWordsCount: s.DictionaryWordsCount,
		CreatedAt:            s.CreatedAt,
		CompletedAt:          s.CompletedAt,
	}
}

func newDailyTaskItemResponse(item daily.ItemView) dailyTaskItemResponse {
	return dailyTaskItemResponse{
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
		Answered:            item.Answered,
		IsCorrect:           item.IsCorrect,
		Explanation:         item.Explanation,
		AnsweredAt:          item.AnsweredAt,
	}
}

func newDailyTaskResponse(view daily.TaskView) dailyTaskResponse {
	items := make([]dailyTaskItemResponse, 0, len(view.Items))
	for _, item := range view.Items {
		items = append(items, newDailyTaskItemResponse(item))
	}
	return dailyTaskResponse{
		dailyTaskSummaryResponse: newDailyTaskSummaryResponse(view.TaskSummary),
		Items:                    items,
	}
}

// --- обработчики ---

func (h dailyTaskHTTPHandler) getToday(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	view, err := h.service.GetOrCreateToday(c.Request.Context(), userID)
	if err != nil {
		writeDailyTaskError(c, err)
		return
	}
	c.JSON(http.StatusOK, newDailyTaskResponse(view))
}

func (h dailyTaskHTTPHandler) submitItemAnswer(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	itemID, ok := parseCatalogID(c)
	if !ok {
		return
	}
	var request dailyTaskAnswerRequest
	if !decodeStrictJSON(c, &request, dailyTaskMaxBodyBytes) {
		return
	}
	if len(request.Response) == 0 {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Поле response обязательно.")
		return
	}
	outcome, err := h.service.SubmitItemAnswer(c.Request.Context(), userID, itemID, request.Response)
	if err != nil {
		writeDailyTaskError(c, err)
		return
	}
	c.JSON(http.StatusOK, dailyTaskAnswerResponse{
		Item:                   newDailyTaskItemResponse(outcome.Item),
		DailyTask:              newDailyTaskSummaryResponse(outcome.DailyTask),
		DictionaryReviewSynced: outcome.DictionaryReviewSynced,
	})
}

func (h dailyTaskHTTPHandler) listHistory(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	limit, offset, ok := parsePagination(c)
	if !ok {
		return
	}
	items, hasMore, err := h.service.ListHistory(c.Request.Context(), userID, limit, offset)
	if err != nil {
		writeDailyTaskError(c, err)
		return
	}
	response := make([]dailyTaskSummaryResponse, 0, len(items))
	for _, item := range items {
		response = append(response, newDailyTaskSummaryResponse(item))
	}
	c.JSON(http.StatusOK, catalogPage[dailyTaskSummaryResponse]{
		Items:   response,
		Limit:   limit,
		Offset:  offset,
		HasMore: hasMore,
	})
}

func writeDailyTaskError(c *gin.Context, err error) {
	var validation *daily.ValidationError
	switch {
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, daily.ErrUserNotFound):
		writeAPIError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не найден. Войдите заново.")
	case errors.Is(err, daily.ErrItemNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Пункт задания дня не найден.")
	case errors.Is(err, daily.ErrItemAlreadyAnswered):
		writeAPIError(c, http.StatusConflict, "ITEM_ALREADY_ANSWERED", "Ответ на этот пункт задания дня уже отправлен.")
	case errors.Is(err, daily.ErrNoDailyItemsAvailable):
		writeAPIError(c, http.StatusServiceUnavailable, "DAILY_TASK_UNAVAILABLE", "Нет доступных заданий для формирования задания дня.")
	default:
		log.Printf("daily task: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
