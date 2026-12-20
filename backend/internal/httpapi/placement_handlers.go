package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/placement"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const placementMaxBodyBytes = 1 << 14

type placementService interface {
	GetStatus(ctx context.Context, userID int64) (placement.Status, error)
	StartOrResume(ctx context.Context, userID int64) (placement.SessionStepView, bool, error)
	SubmitAnswer(ctx context.Context, userID, questionID int64, response placement.SingleChoiceResponse) (placement.SessionStepView, error)
	FinishAdaptiveSession(ctx context.Context, userID int64) (placement.FinishResult, error)
	FinishWithAnswerIDs(ctx context.Context, userID int64, answerIDs []int64) (placement.FinishResult, error)
}

type placementHTTPHandler struct {
	service placementService
}

// registerPlacementRoutes подключает маршруты Placement Test.
// Группа protected уже применяет middleware.Auth и middleware.ActiveUser.
func registerPlacementRoutes(protected *gin.RouterGroup, database *gorm.DB) {
	handler := placementHTTPHandler{service: placement.NewService(database)}

	group := protected.Group("/placement-test", privateNoStore())
	{
		group.GET("/status", handler.getStatus)
		group.POST("/start", handler.start)
		group.POST("/answer", handler.submitAnswer)
		group.POST("/finish", handler.finish)
	}
}

// --- DTO ответов и запросов ---

type placementStatusResponse struct {
	Completed   bool              `json:"completed"`
	Level       *models.CEFRLevel `json:"level"`
	CompletedAt *time.Time        `json:"completed_at"`
}

type placementQuestionResponse struct {
	ID           int64               `json:"id"`
	Source       string              `json:"source"`
	Level        models.CEFRLevel    `json:"level"`
	Type         models.ExerciseType `json:"type"`
	Instruction  string              `json:"instruction"`
	QuestionText string              `json:"question_text"`
	Content      models.JSON         `json:"content"`
}

type placementSessionStepResponse struct {
	SessionID      int64                         `json:"session_id"`
	Status         topics.PlacementSessionStatus `json:"status"`
	Step           int                           `json:"step"`
	TotalQuestions int                           `json:"total_questions"`
	AnsweredCount  int                           `json:"answered_count"`
	Completed      bool                          `json:"completed"`
	Question       *placementQuestionResponse    `json:"question"`
	Level          *models.CEFRLevel             `json:"level,omitempty"`
	Correct        *int                          `json:"correct,omitempty"`
	Total          *int                          `json:"total,omitempty"`
	CompletedAt    *time.Time                    `json:"completed_at,omitempty"`
}

type placementFinishResponse struct {
	Completed   bool             `json:"completed"`
	Level       models.CEFRLevel `json:"level"`
	Correct     int              `json:"correct"`
	Total       int              `json:"total"`
	CompletedAt time.Time        `json:"completed_at"`
}

type placementAnswerRequest struct {
	QuestionID int64                           `json:"question_id"`
	Response   *placement.SingleChoiceResponse `json:"response"`
}

type placementFinishRequest struct {
	AnswerIDs *[]int64 `json:"answer_ids"`
}

func newPlacementStepResponse(view placement.SessionStepView) placementSessionStepResponse {
	var question *placementQuestionResponse
	if view.Question != nil {
		question = &placementQuestionResponse{
			ID:           view.Question.ID,
			Source:       view.Question.Source,
			Level:        view.Question.Level,
			Type:         view.Question.Type,
			Instruction:  view.Question.Instruction,
			QuestionText: view.Question.QuestionText,
			Content:      view.Question.Content,
		}
	}
	return placementSessionStepResponse{
		SessionID:      view.SessionID,
		Status:         view.Status,
		Step:           view.Step,
		TotalQuestions: view.TotalQuestions,
		AnsweredCount:  view.AnsweredCount,
		Completed:      view.Completed,
		Question:       question,
		Level:          view.Level,
		Correct:        view.Correct,
		Total:          view.Total,
		CompletedAt:    view.CompletedAt,
	}
}

func newPlacementFinishResponse(result placement.FinishResult) placementFinishResponse {
	return placementFinishResponse{
		Completed:   result.Completed,
		Level:       result.Level,
		Correct:     result.Correct,
		Total:       result.Total,
		CompletedAt: result.CompletedAt,
	}
}

// --- обработчики ---

func (h placementHTTPHandler) getStatus(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	status, err := h.service.GetStatus(c.Request.Context(), userID)
	if err != nil {
		writePlacementError(c, err)
		return
	}
	c.JSON(http.StatusOK, placementStatusResponse{
		Completed:   status.Completed,
		Level:       status.Level,
		CompletedAt: status.CompletedAt,
	})
}

func (h placementHTTPHandler) start(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	view, created, err := h.service.StartOrResume(c.Request.Context(), userID)
	if err != nil {
		writePlacementError(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	c.JSON(status, newPlacementStepResponse(view))
}

func (h placementHTTPHandler) submitAnswer(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var request placementAnswerRequest
	if !decodeStrictJSON(c, &request, placementMaxBodyBytes) {
		return
	}
	if request.Response == nil {
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", "Поле response обязательно.")
		return
	}
	view, err := h.service.SubmitAnswer(c.Request.Context(), userID, request.QuestionID, *request.Response)
	if err != nil {
		writePlacementError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPlacementStepResponse(view))
}

func (h placementHTTPHandler) finish(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	request, ok := decodeOptionalFinishJSON(c)
	if !ok {
		return
	}

	var result placement.FinishResult
	var err error
	if request.AnswerIDs != nil {
		result, err = h.service.FinishWithAnswerIDs(c.Request.Context(), userID, *request.AnswerIDs)
	} else {
		result, err = h.service.FinishAdaptiveSession(c.Request.Context(), userID)
	}
	if err != nil {
		writePlacementError(c, err)
		return
	}
	c.JSON(http.StatusOK, newPlacementFinishResponse(result))
}

// decodeOptionalFinishJSON принимает либо пустое тело / {} (завершение адаптивной сессии),
// либо строгий JSON с {"answer_ids": [...]} (контракт OpenAPI).
func decodeOptionalFinishJSON(c *gin.Context) (placementFinishRequest, bool) {
	var request placementFinishRequest
	if c.Request.Body == nil {
		return request, true
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, placementMaxBodyBytes)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&request)
	if errors.Is(err, io.EOF) {
		return request, true
	}
	if err == nil {
		if extra := decoder.Decode(&struct{}{}); !errors.Is(extra, io.EOF) {
			err = errors.New("unexpected data after JSON object")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeAPIError(c, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "Тело запроса слишком большое.")
		} else {
			writeAPIError(c, http.StatusBadRequest, "INVALID_JSON", "Проверьте JSON и набор полей запроса.")
		}
		return placementFinishRequest{}, false
	}
	return request, true
}

func writePlacementError(c *gin.Context, err error) {
	var validation *placement.ValidationError
	switch {
	case errors.As(err, &validation):
		writeAPIError(c, http.StatusUnprocessableEntity, "INVALID_INPUT", validation.Message)
	case errors.Is(err, placement.ErrAlreadyCompleted):
		writeAPIError(c, http.StatusConflict, "PLACEMENT_ALREADY_COMPLETED", "Placement-тест уже пройден.")
	case errors.Is(err, placement.ErrSessionNotStarted):
		writeAPIError(c, http.StatusConflict, "PLACEMENT_NOT_STARTED", "Сессия Placement Test ещё не начата.")
	case errors.Is(err, placement.ErrAnswerNotFound):
		writeAPIError(c, http.StatusNotFound, "NOT_FOUND", "Ответ не найден.")
	case errors.Is(err, placement.ErrUserNotFound):
		writeAPIError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Пользователь не найден. Войдите заново.")
	case errors.Is(err, placement.ErrNoQuestionsAvailable):
		writeAPIError(c, http.StatusServiceUnavailable, "PLACEMENT_UNAVAILABLE", "Вопросы для Placement Test временно недоступны.")
	default:
		log.Printf("placement: %v", err)
		writeAPIError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
