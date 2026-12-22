package httpapi

import (
	"errors"
	"net/http"
	"time"

	"lingoway/internal/materials"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"

	"github.com/gin-gonic/gin"
)

// materialResponse — явный публичный DTO, то есть разрешённый набор полей ответа.
// Всю GORM-модель сериализовать нельзя: в ней есть владелец, исходный текст,
// адрес источника и служебные метаданные, которых нет в HTTP-контракте.
// Доступ к ExtractedText проверяет сервис по владельцу до формирования ответа.
type materialResponse struct {
	ID              int64                      `json:"id"`
	Title           string                     `json:"title"`
	TopicID         *int64                     `json:"topic_id"`
	Kind            models.MaterialKind        `json:"kind"`
	Status          models.MaterialStatus      `json:"status"`
	Level           *models.CEFRLevel          `json:"level"`
	ExtractedText   *string                    `json:"extracted_text"`
	ModuleID        *int64                     `json:"module_id,omitempty"`
	ModuleRequestID *int64                     `json:"module_request_id,omitempty"`
	CreatedAt       time.Time                  `json:"created_at"`
	Error           *llmRequestFailureResponse `json:"error,omitempty"`
}

func newMaterialResponse(material *llm.Material) materialResponse {
	response := materialResponse{
		ID:              material.ID,
		Title:           material.Title,
		TopicID:         material.TopicID,
		Kind:            material.Kind,
		Status:          material.Status,
		Level:           material.Level,
		ExtractedText:   material.ExtractedText,
		ModuleID:        material.ModuleID,
		ModuleRequestID: material.ModuleRequestID,
		CreatedAt:       material.CreatedAt,
	}
	if material.Status == models.MaterialFailed {
		response.Error = describeLLMRequestFailure(models.LLMPrepareMaterial, material.ErrorCode)
	}
	return response
}

// llmRequestFailureResponse описывает результат неудачной фоновой обработки. Retryable
// отличает временный сбой провайдера от ошибки, которую простой повтор не исправит.
type llmRequestFailureResponse struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// llmRequestResponse раскрывает состояние очереди и ID связанных ресурсов.
// Промпт, параметры, модель, результат провайдера и токен аренды остаются на сервере.
type llmRequestResponse struct {
	ID         int64                      `json:"id"`
	Operation  models.LLMOperation        `json:"operation"`
	Status     models.LLMStatus           `json:"status"`
	MaterialID *int64                     `json:"material_id"`
	ModuleID   *int64                     `json:"module_id"`
	AnswerID   *int64                     `json:"answer_id"`
	Error      *llmRequestFailureResponse `json:"error"`
	CreatedAt  time.Time                  `json:"created_at"`
	FinishedAt *time.Time                 `json:"finished_at"`
}

func newLLMRequestResponse(llmRequest *llm.LLMRequest) llmRequestResponse {
	response := llmRequestResponse{
		ID:         llmRequest.ID,
		Operation:  llmRequest.Operation,
		Status:     llmRequest.Status,
		MaterialID: llmRequest.MaterialID,
		ModuleID:   llmRequest.ModuleID,
		AnswerID:   llmRequest.AnswerID,
		CreatedAt:  llmRequest.CreatedAt,
		FinishedAt: llmRequest.FinishedAt,
	}
	// Сообщение из ErrorMessage не используем: оно может содержать внутренние
	// сведения. Только известные коды получают заранее заданное безопасное описание.
	if llmRequest.Status == models.LLMFailed {
		response.Error = describeLLMRequestFailure(llmRequest.Operation, llmRequest.ErrorCode)
	}
	return response
}

func describeLLMRequestFailure(operation models.LLMOperation, errorCode *string) *llmRequestFailureResponse {
	failedMessage := "Не удалось подготовить материал."
	invalidInputMessage := "Материал не подходит для обработки."
	cancelledMessage := "Обработка материала отменена."
	if operation == models.LLMGenerateModule {
		failedMessage = "Не удалось сгенерировать упражнения."
		invalidInputMessage = "Материал или параметры не подходят для генерации упражнений."
		cancelledMessage = "Генерация упражнений отменена."
	}
	if errorCode == nil {
		return &llmRequestFailureResponse{Code: "PROCESSING_FAILED", Message: failedMessage}
	}
	switch *errorCode {
	case "LLM_TIMEOUT", "LLM_RATE_LIMITED", "LLM_UNAVAILABLE":
		return &llmRequestFailureResponse{Code: *errorCode, Message: "Сервис модели временно недоступен.", Retryable: true}
	case "LLM_NOT_CONFIGURED":
		return &llmRequestFailureResponse{Code: *errorCode, Message: "Подключение к модели не настроено."}
	case "LLM_INVALID_RESPONSE":
		return &llmRequestFailureResponse{Code: *errorCode, Message: "Модель вернула некорректный ответ."}
	case "LLM_PROVIDER_ERROR":
		return &llmRequestFailureResponse{Code: *errorCode, Message: "Сервис модели отклонил запрос."}
	case "LLM_INVALID_INPUT":
		return &llmRequestFailureResponse{Code: *errorCode, Message: invalidInputMessage}
	case "LLM_CANCELLED":
		return &llmRequestFailureResponse{Code: *errorCode, Message: cancelledMessage}
	default:
		return &llmRequestFailureResponse{Code: "PROCESSING_FAILED", Message: failedMessage}
	}
}

func writeAPIError(requestContext *gin.Context, status int, code, message string) {
	requestContext.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}

func writeInvalidJSONError(requestContext *gin.Context, err error) {
	var bodySizeLimitError *http.MaxBytesError
	switch {
	case errors.Is(err, errUnsupportedJSONMediaType):
		writeAPIError(requestContext, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Ожидается application/json.")
	case errors.Is(err, errInvalidJSONEncoding):
		writeAPIError(requestContext, http.StatusBadRequest, "INVALID_JSON", "JSON должен быть в кодировке UTF-8.")
	case errors.As(err, &bodySizeLimitError):
		writeTextImportError(requestContext, materials.ErrMaterialSizeLimitExceeded)
	default:
		writeAPIError(requestContext, http.StatusBadRequest, "INVALID_JSON", "Проверьте JSON и набор полей запроса.")
	}
}

func writeTextImportError(requestContext *gin.Context, err error) {
	switch {
	case errors.Is(err, materials.ErrMaterialSizeLimitExceeded):
		writeAPIError(requestContext, http.StatusRequestEntityTooLarge, "MATERIAL_TOO_LARGE", "Материал превышает допустимый размер.")
	case errors.Is(err, materials.ErrUnsupportedTextFileFormat):
		writeAPIError(requestContext, http.StatusUnsupportedMediaType, "UNSUPPORTED_FILE_FORMAT", "Поддерживаются файлы TXT, MD и DOCX.")
	case errors.Is(err, materials.ErrInvalidTextFile):
		writeAPIError(requestContext, http.StatusUnprocessableEntity, "INVALID_FILE", "Файл повреждён или имеет неверный формат.")
	default:
		writeAPIError(requestContext, http.StatusUnprocessableEntity, "INVALID_TEXT", "Укажите непустой текст в UTF-8 без управляющих символов.")
	}
}

// writeMaterialServiceError переводит бизнес-ошибки в стабильный HTTP-контракт. Неизвестная
// ошибка БД или другого внутреннего слоя не должна попасть к клиенту через err.Error().
func writeMaterialServiceError(requestContext *gin.Context, err error) {
	switch {
	case errors.Is(err, materials.ErrInvalidMaterialInput):
		writeAPIError(requestContext, http.StatusUnprocessableEntity, "INVALID_INPUT", "Проверьте данные материала, тему и параметры упражнений.")
	case errors.Is(err, materials.ErrMaterialIdempotencyConflict):
		writeAPIError(requestContext, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Этот Idempotency-Key уже использован с другими данными.")
	case errors.Is(err, materials.ErrResourceNotFound):
		writeAPIError(requestContext, http.StatusNotFound, "NOT_FOUND", "Ресурс не найден.")
	case errors.Is(err, materials.ErrMaterialPreparationUnavailable):
		writeAPIError(requestContext, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Подготовка материалов временно недоступна.")
	default:
		writeAPIError(requestContext, http.StatusInternalServerError, "INTERNAL_ERROR", "Не удалось выполнить запрос.")
	}
}
