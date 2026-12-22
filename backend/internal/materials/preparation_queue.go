package materials

import (
	"context"
	"encoding/json"
	"errors"

	"lingoway/internal/generation"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// savePreparationOutcome выбирает один итог: повтор, успех или окончательную ошибку.
// Материал и запрос меняются в общей транзакции с проверкой действующей аренды.
func (worker *PreparationWorker) savePreparationOutcome(ctx context.Context, claimedRequest *llm.LLMRequest, detectedLevel models.CEFRLevel, detectionErr error) error {
	return worker.materialService.database.WithContext(ctx).Transaction(func(transaction *gorm.DB) error {
		activeRequest, err := lockLLMRequestWithActiveLease(transaction, claimedRequest)
		if err != nil {
			return err
		}
		if detectionErr == nil {
			return markMaterialPreparationSucceeded(transaction, activeRequest, detectedLevel)
		}
		if canRetryLLMRequest(activeRequest, detectionErr, worker.options.MaxAttempts) {
			return requeueLLMRequest(transaction, activeRequest, generation.ProviderRetryDelay(detectionErr))
		}
		return markMaterialPreparationFailed(transaction, activeRequest, detectionErr)
	})
}

func markMaterialPreparationSucceeded(transaction *gorm.DB, activeRequest *llm.LLMRequest, detectedLevel models.CEFRLevel) error {
	var parameters preparationParameters
	if err := json.Unmarshal(activeRequest.Parameters, &parameters); err != nil {
		return markMaterialPreparationFailed(transaction, activeRequest, &generation.LLMProviderError{Code: "LLM_INVALID_INPUT"})
	}
	if plan := parameters.ModulePlan; plan != nil {
		// За время запроса к модели администратор мог удалить тему плана.
		// Снова проверяем её и удерживаем до создания модуля с внешним ключом.
		if !plan.valid() {
			return markMaterialPreparationFailed(transaction, activeRequest, &generation.LLMProviderError{Code: "LLM_INVALID_INPUT"})
		}
		if err := validateMaterialTopicExists(transaction, &plan.TopicID); err != nil {
			if errors.Is(err, ErrResourceNotFound) {
				return markMaterialPreparationFailed(transaction, activeRequest, &generation.LLMProviderError{Code: "LLM_INVALID_INPUT"})
			}
			return err
		}
	}
	// Модель определяет только CEFR. Текст копируется из сохранённого источника,
	// поэтому пересказ или выдуманный текст модели не попадёт в материал.
	materialUpdates := map[string]any{
		"status": models.MaterialReady, "level": detectedLevel,
		"error_code": nil, "extracted_text": gorm.Expr("source_text"),
	}
	var material llm.Material
	update := transaction.Model(&material).
		Clauses(clause.Returning{Columns: []clause.Column{{Name: "id"}, {Name: "title"}, {Name: "owner_user_id"}}}).
		Where("id = ? AND owner_user_id = ?", *activeRequest.MaterialID, activeRequest.OwnerUserID).
		Updates(materialUpdates)
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected != 1 {
		return ErrResourceNotFound
	}
	summary := map[string]any{"material_id": material.ID, "level": detectedLevel}
	if plan := parameters.ModulePlan; plan != nil {
		// Подготовка, модуль и следующая работа фиксируются одновременно.
		// Потеря аренды при completeLLMRequest откатывает и постановку в очередь.
		module, job, err := enqueueGeneratedModule(transaction, material, plan.moduleInput(material.Title, detectedLevel), "")
		if err != nil {
			return err
		}
		summary["module_id"] = module.ID
		summary["module_request_id"] = job.ID
	}
	resultSummary, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	return completeLLMRequest(transaction, activeRequest, models.JSON(resultSummary))
}

func markMaterialPreparationFailed(transaction *gorm.DB, activeRequest *llm.LLMRequest, detectionErr error) error {
	errorCode := safeLLMFailureCode(detectionErr)
	if err := transaction.Model(&llm.Material{}).
		Where("id = ? AND owner_user_id = ?", *activeRequest.MaterialID, activeRequest.OwnerUserID).
		Updates(map[string]any{"status": models.MaterialFailed, "error_code": errorCode}).Error; err != nil {
		return err
	}
	return failLLMRequest(transaction, activeRequest, errorCode)
}
