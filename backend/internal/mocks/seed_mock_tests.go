package mocks

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"lingoway/internal/generation"
	"lingoway/internal/mocks/fixtures"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	mockOwnerEmail    = "mock-lessons@lingoway.local"
	mockMaterialID    = int64(990101)
	mockMaterialTitle = "Mock lesson material"
	mockTopicID       = int64(1)
)

// seedMockTests добавляет мок-модули и упражнения в обычные таблицы. Сейчас
// GET /api/modules/{id} и /exercises отдают только модули, созданные из материала
// через LLM, поэтому мок-модули дополнительно получают служебного владельца,
// материал и успешный llm_request. На реальном бэкенде тесты должны быть обычными
// модулями программы обучения, без этого обходного пути.
func seedMockTests(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		owner, err := ensureMockOwner(tx, now)
		if err != nil {
			return err
		}
		material, err := ensureMockMaterial(tx, owner.ID, now)
		if err != nil {
			return err
		}

		for _, fixtureModule := range fixtures.Modules() {
			var existing topics.Module
			err := tx.Where("id = ?", fixtureModule.ID).Take(&existing).Error
			switch {
			case err == nil:
				if existing.Status == models.ModuleReady && isOwnedMockModule(existing, owner.ID, material.ID) {
					if err := ensureMockLLMRequest(tx, owner.ID, fixtureModule.ID, now); err != nil {
						return err
					}
					continue
				}
				// Старые версии мока создавали публичные модули без материала.
				// Их нужно заменить, иначе реальные read-эндпоинты их не отдают.
				if err := tx.Delete(&topics.Module{}, fixtureModule.ID).Error; err != nil {
					return fmt.Errorf("remove incompatible mock module %d: %w", fixtureModule.ID, err)
				}
			case errors.Is(err, gorm.ErrRecordNotFound):
				// Создаём ниже.
			default:
				return fmt.Errorf("read mock module %d: %w", fixtureModule.ID, err)
			}

			ownerID := owner.ID
			materialID := material.ID
			module := topics.Module{
				ID:              fixtureModule.ID,
				CreatedByUserID: &ownerID,
				MaterialID:      &materialID,
				TopicID:         fixtureModule.TopicID,
				Title:           fixtureModule.Title,
				Difficulty:      models.CEFRLevel(fixtureModule.Difficulty),
				Visibility:      models.VisibilityPrivate,
				Status:          models.ModuleDraft,
				CreatedAt:       now,
			}
			if err := tx.Create(&module).Error; err != nil {
				return fmt.Errorf("create mock module %d: %w", fixtureModule.ID, err)
			}

			fixtureExercises := fixtures.ModuleExercises(fixtureModule.ID)
			exerciseRows := make([]topics.Exercise, 0, len(fixtureExercises))
			for _, fixtureExercise := range fixtureExercises {
				content, err := json.Marshal(fixtureExercise.Content)
				if err != nil {
					return fmt.Errorf("encode content of mock exercise %d: %w", fixtureExercise.ID, err)
				}
				answerKey, err := json.Marshal(fixtureExercise.AnswerKey)
				if err != nil {
					return fmt.Errorf("encode answer key of mock exercise %d: %w", fixtureExercise.ID, err)
				}
				exerciseRows = append(exerciseRows, topics.Exercise{
					ID:           fixtureExercise.ID,
					ModuleID:     fixtureExercise.ModuleID,
					Position:     fixtureExercise.Position,
					Type:         models.ExerciseType(fixtureExercise.Type),
					Instruction:  fixtureExercise.Instruction,
					QuestionText: fixtureExercise.QuestionText,
					Content:      models.JSON(content),
					AnswerKey:    models.JSON(answerKey),
					Explanation:  fixtureExercise.Explanation,
					CreatedAt:    now,
				})
			}
			if len(exerciseRows) > 0 {
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&exerciseRows).Error; err != nil {
					return fmt.Errorf("create mock exercises for module %d: %w", fixtureModule.ID, err)
				}
			}
			if err := tx.Model(&topics.Module{}).
				Where("id = ?", fixtureModule.ID).
				Updates(map[string]any{
					"status":       models.ModuleReady,
					"published_at": now,
				}).Error; err != nil {
				return fmt.Errorf("publish mock module %d: %w", fixtureModule.ID, err)
			}
			if err := ensureMockLLMRequest(tx, owner.ID, fixtureModule.ID, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func isOwnedMockModule(module topics.Module, ownerID, materialID int64) bool {
	return module.CreatedByUserID != nil && *module.CreatedByUserID == ownerID &&
		module.MaterialID != nil && *module.MaterialID == materialID
}

func mockRequestKey(id int64) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", id)
}

func ensureMockOwner(tx *gorm.DB, now time.Time) (users.User, error) {
	var owner users.User
	err := tx.Where("lower(btrim(email)) = ?", mockOwnerEmail).Take(&owner).Error
	if err == nil {
		return owner, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return users.User{}, fmt.Errorf("read mock owner: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("mock-lessons-owner"), bcrypt.MinCost)
	if err != nil {
		return users.User{}, fmt.Errorf("hash mock owner password: %w", err)
	}
	owner = users.User{
		Email:        mockOwnerEmail,
		PasswordHash: string(hash),
		Name:         "Mock Lessons",
		Role:         users.RoleStudent,
		CreatedAt:    now,
	}
	if err := tx.Create(&owner).Error; err != nil {
		return users.User{}, fmt.Errorf("create mock owner: %w", err)
	}
	return owner, nil
}

func ensureMockMaterial(tx *gorm.DB, ownerID int64, now time.Time) (llm.Material, error) {
	var material llm.Material
	err := tx.Where("id = ?", mockMaterialID).Take(&material).Error
	if err == nil {
		if material.OwnerUserID != ownerID {
			return llm.Material{}, fmt.Errorf("mock material %d belongs to another user", mockMaterialID)
		}
		return material, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return llm.Material{}, fmt.Errorf("read mock material: %w", err)
	}
	sourceText := "This is a mock material for lesson practice."
	extractedText := sourceText
	level := models.LevelA2
	topicID := mockTopicID
	material = llm.Material{
		ID:            mockMaterialID,
		OwnerUserID:   ownerID,
		RequestKey:    mockRequestKey(mockMaterialID),
		TopicID:       &topicID,
		Title:         mockMaterialTitle,
		Kind:          models.MaterialText,
		Status:        models.MaterialReady,
		SourceText:    &sourceText,
		ExtractedText: &extractedText,
		Level:         &level,
		CreatedAt:     now,
	}
	if err := tx.Create(&material).Error; err != nil {
		return llm.Material{}, fmt.Errorf("create mock material: %w", err)
	}
	return material, nil
}

func ensureMockLLMRequest(tx *gorm.DB, ownerID, moduleID int64, now time.Time) error {
	var request llm.LLMRequest
	err := tx.Where("module_id = ? AND operation = ?", moduleID, models.LLMGenerateModule).Take(&request).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("read mock LLM request for module %d: %w", moduleID, err)
	}
	result, err := json.Marshal(map[string]any{"mock": true})
	if err != nil {
		return fmt.Errorf("encode mock LLM result: %w", err)
	}
	finishedAt := now
	request = llm.LLMRequest{
		OwnerUserID:   ownerID,
		RequestKey:    mockRequestKey(moduleID),
		Operation:     models.LLMGenerateModule,
		ModuleID:      &moduleID,
		Status:        models.LLMSucceeded,
		Parameters:    models.JSON([]byte("{}")),
		PromptVersion: generation.ExerciseGenerationPromptVersion,
		Result:        models.JSON(result),
		AvailableAt:   now,
		CreatedAt:     now,
		FinishedAt:    &finishedAt,
	}
	if err := tx.Create(&request).Error; err != nil {
		return fmt.Errorf("create mock LLM request for module %d: %w", moduleID, err)
	}
	return nil
}
