package materials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"lingoway/internal/generation"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"
	"lingoway/internal/models/topics"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrInvalidMaterialInput означает, что поля материала или UUID ключа неверны.
	ErrInvalidMaterialInput = errors.New("invalid material input")
	// ErrMaterialIdempotencyConflict возвращается при повторе ключа с другим содержимым.
	ErrMaterialIdempotencyConflict = errors.New("idempotency key already used for different input")
	// ErrResourceNotFound означает отсутствие материала, темы или запроса с указанным ID.
	ErrResourceNotFound = errors.New("resource not found")
	// ErrMaterialPreparationUnavailable означает отсутствие БД или ключей для новой работы.
	ErrMaterialPreparationUnavailable = errors.New("material preparation is not configured")
)

var idempotencyKeyPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// CEFRLevelDetector определяет уровень английского текста по версии инструкции из очереди.
// Интерфейс отделяет подготовку материала от протокола конкретного провайдера.
type CEFRLevelDetector interface {
	HasAPIKeys() bool
	DetectCEFRLevel(ctx context.Context, sourceText, promptVersion string) (models.CEFRLevel, error)
	ProviderName() string
	ModelName() string
}

// CreateTextMaterialInput содержит поля POST /api/materials. Пользователь определяется
// из контекста запроса. Поле SourceText в HTTP-контракте называется text.
type CreateTextMaterialInput struct {
	Title      string              `json:"title"`
	Kind       models.MaterialKind `json:"kind"`
	SourceText string              `json:"text"`
	TopicID    *int64              `json:"topic_id,omitempty"`
	ModulePlan *ModulePlan         `json:"module_plan,omitempty"`
}

type preparationParameters struct {
	ModulePlan *ModulePlan `json:"module_plan,omitempty"`
}

// MaterialService сохраняет материалы и защищает от повторного создания в рамках
// одного владельца. Уровень определяет PreparationWorker.
type MaterialService struct {
	database      *gorm.DB
	levelDetector CEFRLevelDetector
}

// NewMaterialService связывает БД и определитель уровня; фоновая работа здесь не запускается.
func NewMaterialService(database *gorm.DB, levelDetector CEFRLevelDetector) *MaterialService {
	return &MaterialService{database: database, levelDetector: levelDetector}
}

// CreateTextMaterialAndQueuePreparation сохраняет материал и запрос prepare_material
// одной транзакцией. Повтор того же ключа с тем же вводом возвращает прежние записи,
// а другой ввод с прежним ключом — ErrMaterialIdempotencyConflict.
func (service *MaterialService) CreateTextMaterialAndQueuePreparation(ctx context.Context, idempotencyKey string, input CreateTextMaterialInput) (*llm.Material, *llm.LLMRequest, error) {
	if !idempotencyKeyPattern.MatchString(idempotencyKey) {
		return nil, nil, ErrInvalidMaterialInput
	}
	normalizedInput, err := normalizeAndValidateTextMaterialInput(input)
	if err != nil {
		return nil, nil, err
	}
	if service.database == nil {
		return nil, nil, ErrMaterialPreparationUnavailable
	}
	idempotencyKey = strings.ToLower(idempotencyKey)
	var material llm.Material
	var preparationRequest llm.LLMRequest
	err = service.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		ownerUserID := requestUserID(ctx)
		if ownerUserID <= 0 {
			guestID, err := findOrCreateSharedMaterialOwner(transaction)
			if err != nil {
				return err
			}
			ownerUserID = guestID
		}
		if err := lockMaterialCreationByIdempotencyKey(transaction, ownerUserID, idempotencyKey); err != nil {
			return err
		}
		// Воркер завершает подготовку и ставит модуль в очередь вместе. При повторе
		// удерживаем состояние материала до чтения запроса и ссылок на модуль.
		lookupErr := transaction.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("owner_user_id = ? AND request_key = ?", ownerUserID, idempotencyKey).First(&material).Error
		if lookupErr == nil {
			if !materialMatchesCreationInput(material, normalizedInput) {
				return ErrMaterialIdempotencyConflict
			}
			if err := transaction.Where("owner_user_id = ? AND operation = ? AND request_key = ? AND material_id = ?",
				ownerUserID, models.LLMPrepareMaterial, idempotencyKey, material.ID).First(&preparationRequest).Error; err != nil {
				return err
			}
			var previous preparationParameters
			if err := json.Unmarshal(preparationRequest.Parameters, &previous); err != nil {
				return err
			}
			if !reflect.DeepEqual(previous.ModulePlan, normalizedInput.ModulePlan) {
				return ErrMaterialIdempotencyConflict
			}
			return loadPlannedModuleLink(transaction, &material)
		}
		if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return lookupErr
		}
		// Ранее созданную пару можно прочитать повторно даже без ключей LLM.
		// Наличие настроенного клиента требуется только для новой работы.
		if service.levelDetector == nil || !service.levelDetector.HasAPIKeys() {
			return ErrMaterialPreparationUnavailable
		}
		if err := validateMaterialTopicExists(transaction, normalizedInput.TopicID); err != nil {
			return err
		}
		if plan := normalizedInput.ModulePlan; plan != nil {
			if err := validateMaterialTopicExists(transaction, &plan.TopicID); err != nil {
				return err
			}
		}
		parameters, err := json.Marshal(preparationParameters{ModulePlan: normalizedInput.ModulePlan})
		if err != nil {
			return err
		}
		material = llm.Material{
			OwnerUserID: ownerUserID, RequestKey: idempotencyKey, TopicID: normalizedInput.TopicID,
			Title: normalizedInput.Title, Kind: normalizedInput.Kind,
			Status: models.MaterialPending, SourceText: &normalizedInput.SourceText,
		}
		if err := transaction.Create(&material).Error; err != nil {
			return err
		}
		preparationRequest = llm.LLMRequest{
			OwnerUserID: ownerUserID, RequestKey: idempotencyKey, Operation: models.LLMPrepareMaterial,
			MaterialID: &material.ID, Status: models.LLMQueued, Parameters: models.JSON(parameters),
			PromptVersion: generation.CEFRDetectionPromptVersion,
		}
		return transaction.Create(&preparationRequest).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return &material, &preparationRequest, nil
}

// GetMaterialByID возвращает материал владельцу. Для чужого и отсутствующего
// материала клиент получает одинаковый ответ.
func (service *MaterialService) GetMaterialByID(ctx context.Context, materialID int64) (*llm.Material, error) {
	if materialID <= 0 {
		return nil, ErrResourceNotFound
	}
	if service.database == nil {
		return nil, ErrMaterialPreparationUnavailable
	}
	var material llm.Material
	db := service.database.WithContext(ctx)
	if err := restrictOwner(db, "owner_user_id").First(&material, materialID).Error; err != nil {
		return nil, mapDatabaseNotFoundError(err)
	}
	if err := loadPlannedModuleLink(db, &material); err != nil {
		return nil, err
	}
	return &material, nil
}

// Ссылка ведёт именно к работе, поставленной при подготовке. Более поздние
// ручные генерации по тому же тексту не должны её подменять. Оба ID из result
// сверяем с реальными строками, владельцем и источником модуля.
func loadPlannedModuleLink(db *gorm.DB, material *llm.Material) error {
	if material.Status != models.MaterialReady {
		return nil
	}
	var link struct{ ModuleID, ModuleRequestID *int64 }
	err := db.Table("llm_requests AS p").
		Select("g.module_id, g.id AS module_request_id").
		Joins(`JOIN llm_requests AS g ON g.id = (p.result->>'module_request_id')::bigint
			AND g.owner_user_id = p.owner_user_id AND g.operation = ?`, models.LLMGenerateModule).
		Joins(`JOIN modules AS m ON m.id = g.module_id AND m.id = (p.result->>'module_id')::bigint
			AND m.material_id = p.material_id AND m.created_by_user_id = p.owner_user_id`).
		Where("p.owner_user_id = ? AND p.request_key = ? AND p.material_id = ? AND p.operation = ? AND p.status = ?",
			material.OwnerUserID, material.RequestKey, material.ID, models.LLMPrepareMaterial, models.LLMSucceeded).
		Scan(&link).Error
	if err != nil {
		return err
	}
	material.ModuleID, material.ModuleRequestID = link.ModuleID, link.ModuleRequestID
	return nil
}

// GetLLMRequestByID читает состояние запроса владельца. HTTP-слой исключает
// внутренние параметры, аренду и ответ провайдера.
func (service *MaterialService) GetLLMRequestByID(ctx context.Context, requestID int64) (*llm.LLMRequest, error) {
	if requestID <= 0 {
		return nil, ErrResourceNotFound
	}
	if service.database == nil {
		return nil, ErrMaterialPreparationUnavailable
	}
	var request llm.LLMRequest
	if err := restrictOwner(service.database.WithContext(ctx), "owner_user_id").First(&request, requestID).Error; err != nil {
		return nil, mapDatabaseNotFoundError(err)
	}
	return &request, nil
}

func normalizeAndValidateTextMaterialInput(input CreateTextMaterialInput) (CreateTextMaterialInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	titleCharacters := utf8.RuneCountInString(input.Title)
	if !utf8.ValidString(input.Title) || strings.ContainsRune(input.Title, 0) ||
		titleCharacters < 1 || titleCharacters > 200 || input.Kind != models.MaterialText ||
		(input.TopicID != nil && *input.TopicID <= 0) || (input.ModulePlan != nil && !input.ModulePlan.valid()) {
		return CreateTextMaterialInput{}, ErrInvalidMaterialInput
	}
	normalizedText, err := NormalizeAndValidateText(input.SourceText)
	if err != nil {
		return CreateTextMaterialInput{}, fmt.Errorf("%w: %w", ErrInvalidMaterialInput, err)
	}
	input.SourceText = normalizedText
	return input, nil
}

// Блокировка нужна ещё до появления записей: второй одновременный запрос ждёт
// завершения первого и затем получает ту же пару вместо создания дубля.
func lockMaterialCreationByIdempotencyKey(transaction *gorm.DB, ownerUserID int64, idempotencyKey string) error {
	lockKey := fmt.Sprintf("material:%d:%s", ownerUserID, idempotencyKey)
	return transaction.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", lockKey).Error
}

func materialMatchesCreationInput(material llm.Material, input CreateTextMaterialInput) bool {
	return material.Kind == input.Kind && material.Title == input.Title &&
		material.SourceText != nil && *material.SourceText == input.SourceText &&
		sameOptionalTopicID(material.TopicID, input.TopicID)
}

func validateMaterialTopicExists(transaction *gorm.DB, topicID *int64) error {
	if topicID != nil {
		if err := transaction.Clauses(clause.Locking{Strength: "KEY SHARE"}).Select("id").First(&topics.Topic{}, *topicID).Error; err != nil {
			return mapDatabaseNotFoundError(err)
		}
	}
	return nil
}

func sameOptionalTopicID(first, second *int64) bool {
	return first == nil && second == nil || first != nil && second != nil && *first == *second
}

func mapDatabaseNotFoundError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrResourceNotFound
	}
	return err
}
