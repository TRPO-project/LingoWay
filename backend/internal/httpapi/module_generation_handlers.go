package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"lingoway/internal/materials"
	"lingoway/internal/models/llm"
	"lingoway/internal/models/topics"

	"github.com/gin-gonic/gin"
)

// ModuleGenerationService ставит генерацию в очередь, выдаёт задания готового
// модуля и проверяет ответы. Сервис ограничивает чтение модулями из этого потока.
type ModuleGenerationService interface {
	CreateGeneratedModule(ctx context.Context, materialID int64, idempotencyKey string, input materials.CreateGeneratedModuleInput) (*materials.GeneratedModuleDetails, *llm.LLMRequest, error)
	GetGeneratedModuleByID(ctx context.Context, moduleID int64) (*materials.GeneratedModuleDetails, error)
	ListGeneratedModuleExercises(ctx context.Context, moduleID int64, limit, offset int) (*topics.Module, []topics.Exercise, error)
	CheckGeneratedModuleAnswers(ctx context.Context, moduleID int64, answers []materials.ModuleAnswer) ([]materials.ExerciseReview, error)
}

type moduleGenerationHTTPHandler struct {
	service ModuleGenerationService
}

// В запросе передаются только название, тема, уровень, число и типы упражнений.
// Лимит учитывает JSON-представление названия и поддерживаемых типов упражнений.
const maxCreateGeneratedModuleJSONBytes int64 = 8 << 10

func (handler moduleGenerationHTTPHandler) createGeneratedModule(requestContext *gin.Context) {
	if handler.service == nil {
		writeModuleGenerationServiceError(requestContext, materials.ErrMaterialPreparationUnavailable)
		return
	}
	materialID, valid := parsePositiveResourceID(requestContext, "material_id")
	if !valid {
		return
	}
	idempotencyKey := requestContext.GetHeader("Idempotency-Key")
	if !idempotencyKeyPattern.MatchString(idempotencyKey) {
		writeAPIError(requestContext, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Укажите UUID в заголовке Idempotency-Key.")
		return
	}
	var input materials.CreateGeneratedModuleInput
	if err := decodeJSONRequest(requestContext, maxCreateGeneratedModuleJSONBytes, &input); err != nil {
		writeModuleJSONError(requestContext, err)
		return
	}
	module, llmRequest, err := handler.service.CreateGeneratedModule(requestContext.Request.Context(), materialID, idempotencyKey, input)
	if err != nil {
		writeModuleGenerationServiceError(requestContext, err)
		return
	}
	requestContext.Header("Location", "/api/modules/"+strconv.FormatInt(module.ID, 10))
	requestContext.JSON(http.StatusAccepted, gin.H{"module": newGeneratedModuleResponse(module), "llm_request": newLLMRequestResponse(llmRequest)})
}

func (handler moduleGenerationHTTPHandler) getGeneratedModuleByID(requestContext *gin.Context) {
	if handler.service == nil {
		writeModuleGenerationServiceError(requestContext, materials.ErrMaterialPreparationUnavailable)
		return
	}
	moduleID, valid := parsePositiveResourceID(requestContext, "module_id")
	if !valid {
		return
	}
	details, err := handler.service.GetGeneratedModuleByID(requestContext.Request.Context(), moduleID)
	if err != nil {
		writeModuleGenerationServiceError(requestContext, err)
		return
	}
	requestContext.JSON(http.StatusOK, newGeneratedModuleResponse(details))
}

func (handler moduleGenerationHTTPHandler) listGeneratedModuleExercises(requestContext *gin.Context) {
	if handler.service == nil {
		writeModuleGenerationServiceError(requestContext, materials.ErrMaterialPreparationUnavailable)
		return
	}
	moduleID, valid := parsePositiveResourceID(requestContext, "module_id")
	if !valid {
		return
	}
	limit, offset, valid := parseExercisePage(requestContext)
	if !valid {
		return
	}
	// Дополнительная строка показывает, есть ли следующая страница.
	module, exercises, err := handler.service.ListGeneratedModuleExercises(requestContext.Request.Context(), moduleID, limit+1, offset)
	if err != nil {
		writeModuleGenerationServiceError(requestContext, err)
		return
	}
	hasMore := len(exercises) > limit
	if hasMore {
		exercises = exercises[:limit]
	}
	items := make([]generatedExerciseResponse, 0, len(exercises))
	for _, exercise := range exercises {
		items = append(items, newGeneratedExerciseResponse(module, exercise))
	}
	requestContext.JSON(http.StatusOK, gin.H{"items": items, "limit": limit, "offset": offset, "has_more": hasMore})
}

func (handler moduleGenerationHTTPHandler) checkGeneratedModuleAnswers(requestContext *gin.Context) {
	if handler.service == nil {
		writeModuleGenerationServiceError(requestContext, materials.ErrMaterialPreparationUnavailable)
		return
	}
	moduleID, valid := parsePositiveResourceID(requestContext, "module_id")
	if !valid {
		return
	}
	var input struct {
		Answers []materials.ModuleAnswer `json:"answers"`
	}
	// До 30 открытых ответов по 10 000 символов с учётом экранирования JSON.
	const maxAttemptBytes = 4 << 20
	if err := decodeJSONRequest(requestContext, maxAttemptBytes, &input); err != nil {
		writeModuleJSONError(requestContext, err)
		return
	}
	ctx := requestContext.Request.Context()
	if key := requestContext.GetHeader("Idempotency-Key"); key != "" {
		if !idempotencyKeyPattern.MatchString(key) {
			writeAPIError(requestContext, http.StatusBadRequest, "INVALID_IDEMPOTENCY_KEY", "Укажите UUID в заголовке Idempotency-Key.")
			return
		}
		ctx = materials.WithAttemptKey(ctx, key)
	}
	items, err := handler.service.CheckGeneratedModuleAnswers(ctx, moduleID, input.Answers)
	if err != nil {
		writeModuleGenerationServiceError(requestContext, err)
		return
	}
	requestContext.JSON(http.StatusOK, gin.H{"items": items})
}

func writeModuleJSONError(requestContext *gin.Context, err error) {
	var sizeError *http.MaxBytesError
	if errors.As(err, &sizeError) {
		writeAPIError(requestContext, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "Тело запроса превышает допустимый размер.")
		return
	}
	writeInvalidJSONError(requestContext, err)
}

func parseExercisePage(requestContext *gin.Context) (limit, offset int, valid bool) {
	limit = 20
	if rawLimit, exists := requestContext.GetQuery("limit"); exists {
		parsedLimit, err := strconv.Atoi(rawLimit)
		if err != nil || parsedLimit < 1 || parsedLimit > 100 {
			writeAPIError(requestContext, http.StatusBadRequest, "INVALID_PAGINATION", "Параметр limit должен быть целым числом от 1 до 100.")
			return 0, 0, false
		}
		limit = parsedLimit
	}
	if rawOffset, exists := requestContext.GetQuery("offset"); exists {
		parsedOffset, err := strconv.Atoi(rawOffset)
		if err != nil || parsedOffset < 0 {
			writeAPIError(requestContext, http.StatusBadRequest, "INVALID_PAGINATION", "Параметр offset должен быть неотрицательным целым числом.")
			return 0, 0, false
		}
		offset = parsedOffset
	}
	return limit, offset, true
}

func writeModuleGenerationServiceError(requestContext *gin.Context, err error) {
	switch {
	case errors.Is(err, materials.ErrInvalidModuleAnswers):
		writeAPIError(requestContext, http.StatusUnprocessableEntity, "INVALID_ANSWERS", "Проверьте номера заданий и формат ответов.")
	case errors.Is(err, materials.ErrMaterialNotReady):
		writeAPIError(requestContext, http.StatusConflict, "MATERIAL_NOT_READY", "Материал ещё не готов для создания модуля.")
	case errors.Is(err, materials.ErrGeneratedModuleNotReady):
		writeAPIError(requestContext, http.StatusConflict, "MODULE_NOT_READY", "Упражнения модуля ещё недоступны.")
	case errors.Is(err, materials.ErrInvalidMaterialInput):
		writeAPIError(requestContext, http.StatusUnprocessableEntity, "INVALID_INPUT", "Проверьте тему, название, уровень и параметры упражнений.")
	case errors.Is(err, materials.ErrMaterialPreparationUnavailable):
		writeAPIError(requestContext, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Создание или чтение модуля временно недоступно.")
	default:
		writeMaterialServiceError(requestContext, err)
	}
}
