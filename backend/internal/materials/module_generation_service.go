package materials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	// ErrMaterialNotReady означает, что источник ещё нельзя передать на генерацию.
	ErrMaterialNotReady = errors.New("material is not ready")
	// ErrGeneratedModuleNotReady означает, что опубликованные задания пока недоступны.
	ErrGeneratedModuleNotReady = errors.New("generated module is not ready")
)

// ExerciseGenerator создаёт и проверяет упражнения по подготовленному тексту.
type ExerciseGenerator interface {
	HasAPIKeys() bool
	ProviderName() string
	ModelName() string
	GenerateExercises(context.Context, generation.ExerciseGenerationInput, string) ([]generation.GeneratedExercise, error)
}

// CreateGeneratedModuleInput задаёт тему, уровень и состав нового модуля.
type CreateGeneratedModuleInput struct {
	Title      string                `json:"title"`
	TopicID    int64                 `json:"topic_id"`
	Difficulty models.CEFRLevel      `json:"difficulty"`
	Count      int                   `json:"count"`
	Types      []models.ExerciseType `json:"types"`
}

// ModulePlan сохраняется в задании подготовки материала. В отличие от явного
// POST создания модуля заголовок берётся из материала, а уровень может быть auto.
type ModulePlan struct {
	TopicID    int64                 `json:"topic_id"`
	Difficulty models.CEFRLevel      `json:"difficulty"`
	Count      int                   `json:"count"`
	Types      []models.ExerciseType `json:"types"`
}

func (plan ModulePlan) moduleInput(title string, detectedLevel models.CEFRLevel) CreateGeneratedModuleInput {
	level := plan.Difficulty
	if level == "auto" {
		level = detectedLevel
	}
	return CreateGeneratedModuleInput{
		Title: title, TopicID: plan.TopicID, Difficulty: level, Count: plan.Count, Types: plan.Types,
	}
}

func (input CreateGeneratedModuleInput) valid() bool {
	if input.Title == "" || !utf8.ValidString(input.Title) || strings.ContainsRune(input.Title, 0) ||
		utf8.RuneCountInString(input.Title) > 200 || input.Difficulty == "auto" {
		return false
	}
	return ModulePlan{TopicID: input.TopicID, Difficulty: input.Difficulty, Count: input.Count, Types: input.Types}.valid()
}

func (plan ModulePlan) valid() bool {
	if plan.TopicID <= 0 || (plan.Difficulty != "auto" && !isSupportedCEFRLevel(plan.Difficulty)) {
		return false
	}
	_, err := generation.PlanExerciseCounts(plan.Count, plan.Types)
	return err == nil
}

type moduleGenerationParameters struct {
	Count int                   `json:"count"`
	Types []models.ExerciseType `json:"types"`
}

// GeneratedModuleDetails объединяет модуль, количество готовых упражнений и код сбоя генерации.
type GeneratedModuleDetails struct {
	topics.Module
	ExerciseCount int64
	ErrorCode     *string
}

// ModuleGenerationService принимает запросы генерации и выдаёт готовые упражнения.
type ModuleGenerationService struct {
	database  *gorm.DB
	generator ExerciseGenerator
}

func NewModuleGenerationService(database *gorm.DB, exerciseGenerator ExerciseGenerator) *ModuleGenerationService {
	return &ModuleGenerationService{database: database, generator: exerciseGenerator}
}

// CreateGeneratedModule сохраняет модуль и работу очереди в одной транзакции.
// Повтор прежнего ключа с теми же данными возвращает уже созданную пару.
func (service *ModuleGenerationService) CreateGeneratedModule(ctx context.Context, materialID int64, idempotencyKey string, input CreateGeneratedModuleInput) (*GeneratedModuleDetails, *llm.LLMRequest, error) {
	if materialID <= 0 {
		return nil, nil, ErrResourceNotFound
	}
	input.Title = strings.TrimSpace(input.Title)
	if !idempotencyKeyPattern.MatchString(idempotencyKey) || !input.valid() {
		return nil, nil, ErrInvalidMaterialInput
	}
	if service.database == nil {
		return nil, nil, ErrMaterialPreparationUnavailable
	}
	idempotencyKey = strings.ToLower(idempotencyKey)
	var module GeneratedModuleDetails
	var generationRequest llm.LLMRequest
	err := service.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		var material llm.Material
		// Готовность источника и владелец должны сохраняться до записи связанных строк.
		if err := restrictOwner(transaction, "owner_user_id").Clauses(clause.Locking{Strength: "SHARE"}).
			Select("id", "owner_user_id", "status").First(&material, materialID).Error; err != nil {
			return mapDatabaseNotFoundError(err)
		}
		lockKey := fmt.Sprintf("generate-module:%d:%s", material.OwnerUserID, idempotencyKey)
		if err := transaction.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", lockKey).Error; err != nil {
			return err
		}
		// Воркер завершает модуль и работу очереди вместе. Блокировка запроса
		// удерживает согласованное состояние пары до чтения модуля.
		lookupErr := transaction.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("owner_user_id = ? AND operation = ? AND request_key = ?",
				material.OwnerUserID, models.LLMGenerateModule, idempotencyKey).First(&generationRequest).Error
		if lookupErr == nil {
			return loadGeneratedModuleReplay(transaction, materialID, input, &generationRequest, &module)
		}
		if !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
			return lookupErr
		}
		if material.Status != models.MaterialReady {
			return ErrMaterialNotReady
		}
		if service.generator == nil || !service.generator.HasAPIKeys() {
			return ErrMaterialPreparationUnavailable
		}
		if err := validateMaterialTopicExists(transaction, &input.TopicID); err != nil {
			return err
		}
		var err error
		module.Module, generationRequest, err = enqueueGeneratedModule(transaction, material, input, idempotencyKey)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	module.ErrorCode = generationRequest.ErrorCode
	return &module, &generationRequest, nil
}

// enqueueGeneratedModule вызывается внутри транзакции подготовившего материал
// воркера или отдельного POST. Для автоматического запуска БД назначает свой UUID.
func enqueueGeneratedModule(tx *gorm.DB, material llm.Material, input CreateGeneratedModuleInput, key string) (topics.Module, llm.LLMRequest, error) {
	module := topics.Module{
		CreatedByUserID: &material.OwnerUserID, MaterialID: &material.ID,
		TopicID: input.TopicID, Title: input.Title, Difficulty: input.Difficulty,
		Visibility: models.VisibilityPrivate, Status: models.ModuleGenerating,
	}
	request := llm.LLMRequest{
		OwnerUserID: material.OwnerUserID, RequestKey: key, Operation: models.LLMGenerateModule,
		ModuleID: &module.ID, Status: models.LLMQueued, PromptVersion: generation.ExerciseGenerationPromptVersion,
	}
	parameters, err := json.Marshal(moduleGenerationParameters{Count: input.Count, Types: input.Types})
	if err != nil {
		return module, request, err
	}
	request.Parameters = models.JSON(parameters)
	if err := tx.Create(&module).Error; err != nil {
		return module, request, err
	}
	err = tx.Create(&request).Error
	return module, request, err
}

func loadGeneratedModuleReplay(transaction *gorm.DB, materialID int64, input CreateGeneratedModuleInput, request *llm.LLMRequest, module *GeneratedModuleDetails) error {
	if err := transaction.First(&module.Module, *request.ModuleID).Error; err != nil {
		return mapDatabaseNotFoundError(err)
	}
	var parameters moduleGenerationParameters
	if err := json.Unmarshal(request.Parameters, &parameters); err != nil {
		return err
	}
	if module.MaterialID == nil || *module.MaterialID != materialID || module.Title != input.Title ||
		module.TopicID != input.TopicID || module.Difficulty != input.Difficulty ||
		parameters.Count != input.Count || !slices.Equal(parameters.Types, input.Types) {
		return ErrMaterialIdempotencyConflict
	}
	if module.Status == models.ModuleReady {
		return transaction.Model(&topics.Exercise{}).Where("module_id = ?", module.ID).Count(&module.ExerciseCount).Error
	}
	return nil
}

// Маршруты работают только с модулями, созданными через генерацию по материалу.
func generationRequests(db *gorm.DB) *gorm.DB {
	return db.Model(&llm.LLMRequest{}).
		Where("module_id = modules.id AND operation = ? AND prompt_version IN ?", models.LLMGenerateModule,
			[]string{generation.ExerciseGenerationPromptV1, generation.ExerciseGenerationPromptV2})
}

func generatedModulesForRequester(db *gorm.DB) *gorm.DB {
	return restrictOwner(db, "modules.created_by_user_id").Model(&topics.Module{}).Where("modules.material_id IS NOT NULL").
		Where("EXISTS (?)", generationRequests(db).Select("1"))
}

// loadReadyGeneratedModule фиксирует строку готового модуля до конца транзакции.
// Список упражнений и разбор используют одну проверку доступности и готовности.
func loadReadyGeneratedModule(tx *gorm.DB, moduleID int64, module *topics.Module) error {
	if err := generatedModulesForRequester(tx).Clauses(clause.Locking{Strength: "SHARE"}).First(module, moduleID).Error; err != nil {
		return mapDatabaseNotFoundError(err)
	}
	if module.Status != models.ModuleReady {
		return ErrGeneratedModuleNotReady
	}
	return nil
}

// GetGeneratedModuleByID читает состояние по адресу модуля, включая результат фоновой работы.
func (service *ModuleGenerationService) GetGeneratedModuleByID(ctx context.Context, moduleID int64) (*GeneratedModuleDetails, error) {
	if moduleID <= 0 {
		return nil, ErrResourceNotFound
	}
	if service.database == nil {
		return nil, ErrMaterialPreparationUnavailable
	}
	db := service.database.WithContext(ctx)
	exerciseCount := db.Model(&topics.Exercise{}).Select("COUNT(*)").Where("module_id = modules.id")
	failureCode := generationRequests(db).Select("error_code").Where("status = ?", models.LLMFailed).
		Order("id DESC").Limit(1)
	var details GeneratedModuleDetails
	// Один запрос читает статус и результат в одном состоянии БД, даже если воркер заканчивает работу.
	err := generatedModulesForRequester(db).Select("modules.*, (?) AS exercise_count, (?) AS error_code", exerciseCount, failureCode).
		Where("modules.id = ?", moduleID).Take(&details).Error
	if err != nil {
		return nil, mapDatabaseNotFoundError(err)
	}
	return &details, nil
}

// ListGeneratedModuleExercises возвращает готовые задания только из этого потока.
// По ID нельзя получить упражнения модулей, созданных в других частях приложения.
func (service *ModuleGenerationService) ListGeneratedModuleExercises(ctx context.Context, moduleID int64, limit, offset int) (*topics.Module, []topics.Exercise, error) {
	if moduleID <= 0 {
		return nil, nil, ErrResourceNotFound
	}
	if limit < 1 || limit > 101 || offset < 0 {
		return nil, nil, ErrInvalidMaterialInput
	}
	if service.database == nil {
		return nil, nil, ErrMaterialPreparationUnavailable
	}
	var module topics.Module
	exercises := make([]topics.Exercise, 0)
	err := service.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		if err := loadReadyGeneratedModule(transaction, moduleID, &module); err != nil {
			return err
		}
		return transaction.Select("id", "module_id", "position", "type", "instruction", "question_text", "content").
			Where("module_id = ?", module.ID).Order("position ASC").Limit(limit).Offset(offset).Find(&exercises).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return &module, exercises, nil
}
