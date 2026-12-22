package mocks_test

import (
	"testing"

	"lingoway/internal/mocks"
	_ "lingoway/internal/mocks/lesson"
	"lingoway/internal/models"
	"lingoway/internal/models/topics"
	"lingoway/internal/testdb"

	"github.com/gin-gonic/gin"
)

func TestSeedMockLessonsPostgres(t *testing.T) {
	t.Setenv("MOCKS_ENABLED", "true")
	t.Run("repeated startup reuses fixtures", func(t *testing.T) {
		tx := testdb.Open(t)
		for range 2 {
			mocks.Wrap(gin.New(), tx)
			var count int64
			if err := tx.Model(&topics.Exercise{}).Where("module_id = ?", 900101).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 4 {
				t.Fatalf("expected 4 exercises from the travel fixture, got %d", count)
			}
		}
	})
	t.Run("foreign module is preserved and seed rolled back", func(t *testing.T) {
		tx := testdb.Open(t)
		// Вторая фикстура конфликтует с существующей записью. Первая
		// успеет записаться, но должна откатиться вместе со всей транзакцией.
		original := topics.Module{
			ID: 900102, TopicID: 1, Title: "Existing module", Difficulty: models.LevelA2,
			Status: models.ModuleDraft, Visibility: models.VisibilityPublic,
		}
		if err := tx.Create(&original).Error; err != nil {
			t.Fatal(err)
		}
		mocks.Wrap(gin.New(), tx)
		var rows []topics.Module
		if err := tx.Where("id IN ?", []int64{900101, original.ID}).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].ID != original.ID || rows[0].Title != original.Title ||
			rows[0].Status != original.Status || rows[0].CreatedByUserID != nil {
			t.Fatalf("expected the original module only, got %+v", rows)
		}
	})
	t.Run("exercise ID conflict prevents partial publication", func(t *testing.T) {
		tx := testdb.Open(t)
		module := topics.Module{
			TopicID: 1, Title: "Existing module", Difficulty: models.LevelA2,
			Status: models.ModuleDraft, Visibility: models.VisibilityPublic,
		}
		if err := tx.Create(&module).Error; err != nil {
			t.Fatal(err)
		}
		exercise := topics.Exercise{
			ID: 910101, ModuleID: module.ID, Position: 1, Type: models.ExerciseVocabularyGap,
			Instruction: "Choose", QuestionText: "We ___ books.", Content: models.JSON("{}"), AnswerKey: models.JSON("{}"),
		}
		if err := tx.Create(&exercise).Error; err != nil {
			t.Fatal(err)
		}
		mocks.Wrap(gin.New(), tx)
		var count int64
		if err := tx.Model(&topics.Module{}).Where("id = ?", 900101).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatal("seed published a module with a missing exercise")
		}
	})
}
