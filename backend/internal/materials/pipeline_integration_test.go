package materials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"lingoway/internal/config"
	"lingoway/internal/generation"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"
	"lingoway/internal/models/topics"
	"lingoway/internal/models/users"
	"lingoway/internal/testdb"

	"gorm.io/gorm"
)

// Тест использует только отдельную тестовую БД. Миграция и все операции
// сервисов находятся внутри одной транзакции с откатом в конце теста.
func testQueueDB(t *testing.T) *gorm.DB {
	t.Helper()
	tx := testdb.Open(t)
	var queued int64
	if err := tx.Model(&llm.LLMRequest{}).Where("status IN ?", []string{"running", "queued"}).Count(&queued).Error; err != nil {
		t.Fatal(err)
	}
	if queued != 0 {
		t.Fatal("test database already has active requests")
	}
	return tx
}

func pipelineClient(t *testing.T) *generation.ChatCompletionClient {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var content string
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case 2:
			content = `{"level":"A2"}`
		case 3:
			content = `{"exercises":[
				{"type":"vocabulary_gap","instruction":"Выберите слово","question_text":"We ___ books.","content":{"format":"single_choice","options":[{"id":"a","text":"read"},{"id":"b","text":"sleep"},{"id":"c","text":"fly"},{"id":"d","text":"walk"}]},"answer_key":{"correct_choice_id":"a"},"explanation":"Читаем книги."},
				{"type":"comprehension_question","instruction":"Ответьте","question_text":"What do we read?","content":{"format":"free_text","context":"We read books."},"answer_key":{"rubric":{"criteria":["Книги"]}},"explanation":"В тексте сказано о книгах."}
			]}`
		case 4:
			content = `{"exercises":[]}`
		default:
			t.Error("unexpected provider call")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		raw, _ := json.Marshal(content)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, raw)
	}))
	t.Cleanup(server.Close)
	client, err := generation.NewChatCompletionClient(config.LLMConfig{
		BaseURL: server.URL, Model: "test", APIKeys: []string{"test-key"},
		Timeout: 5 * time.Second, PollInterval: time.Second, MaxAttempts: 3,
	}, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestLLMPipelinePostgres(t *testing.T) {
	t.Run("guest", func(t *testing.T) { testLLMPipeline(t, false) })
	t.Run("personal", func(t *testing.T) { testLLMPipeline(t, true) })
}

func TestPlannedModulePostgres(t *testing.T) {
	for _, removed := range []bool{false, true} {
		t.Run(fmt.Sprintf("topicRemoved=%t", removed), func(t *testing.T) {
			tx := testQueueDB(t)
			ctx := t.Context()
			client := pipelineClient(t)
			service := NewMaterialService(tx, client)
			const key = "6a33d095-1f12-4045-806a-0da0bcf72ea0"
			topic := topics.Topic{Slug: "temporary-plan", Name: "Temporary"}
			if err := tx.Create(&topic).Error; err != nil {
				t.Fatal(err)
			}
			input := CreateTextMaterialInput{
				Title: " Reading ", Kind: models.MaterialText, SourceText: "We read books.",
				ModulePlan: &ModulePlan{TopicID: topic.ID, Difficulty: models.LevelB2, Count: 2,
					Types: []models.ExerciseType{models.ExerciseVocabularyGap, models.ExerciseComprehensionQuestion}},
			}
			requestCtx, cancel := context.WithCancel(ctx)
			material, request, err := service.CreateTextMaterialAndQueuePreparation(requestCtx, key, input)
			cancel() // После 202 клиент может отключиться. Воркер читает план из БД.
			if err != nil {
				t.Fatal(err)
			}
			if removed {
				if err := tx.Delete(&topic).Error; err != nil {
					t.Fatal(err)
				}
				if _, _, err := service.CreateTextMaterialAndQueuePreparation(ctx, "618c570f-86f9-4bab-9408-996cb4a764e1", input); !errors.Is(err, ErrResourceNotFound) {
					t.Fatalf("new plan with missing topic: %v", err)
				}
			}
			worker := NewPreparationWorker(NewMaterialService(tx, client), LLMWorkerOptions{MaxAttempts: 1})
			claimed, err := claimNextLLMRequest(ctx, tx, models.LLMPrepareMaterial, time.Minute, "test", "test")
			if err != nil || claimed == nil || claimed.ID != request.ID {
				t.Fatalf("claim: %+v, %v", claimed, err)
			}
			if err := worker.savePreparationOutcome(ctx, claimed, models.LevelA2, nil); err != nil {
				t.Fatal(err)
			}
			if err := worker.savePreparationOutcome(ctx, claimed, models.LevelA2, nil); !errors.Is(err, errLLMRequestLeaseLost) {
				t.Fatalf("duplicate completion accepted: %v", err)
			}
			prepared, err := service.GetMaterialByID(ctx, material.ID)
			if err != nil {
				t.Fatal(err)
			}
			var modules []topics.Module
			if err := tx.Where("material_id = ?", material.ID).Find(&modules).Error; err != nil {
				t.Fatal(err)
			}
			if removed {
				if len(modules) != 0 || prepared.Status != models.MaterialFailed || prepared.ErrorCode == nil ||
					*prepared.ErrorCode != "LLM_INVALID_INPUT" || prepared.ModuleID != nil || prepared.ModuleRequestID != nil {
					t.Fatalf("removed topic: %+v, %+v", prepared, modules)
				}
				return
			}
			if len(modules) != 1 || prepared.ModuleID == nil || *prepared.ModuleID != modules[0].ID || prepared.ModuleRequestID == nil ||
				prepared.Level == nil || *prepared.Level != models.LevelA2 || modules[0].Difficulty != models.LevelB2 ||
				modules[0].Title != "Reading" || modules[0].CreatedByUserID == nil || *modules[0].CreatedByUserID != material.OwnerUserID {
				t.Fatalf("planned module: %+v, %+v", prepared, modules)
			}
			// Вторая ручная генерация не должна заменить ссылку на первую автоматическую.
			manual := input.ModulePlan.moduleInput("Extra", models.LevelA2)
			if _, _, err := NewModuleGenerationService(tx, client).CreateGeneratedModule(ctx, material.ID, key, manual); err != nil {
				t.Fatal(err)
			}
			replay, done, err := NewMaterialService(tx, nil).CreateTextMaterialAndQueuePreparation(ctx, key, input)
			if err != nil || done.ID != request.ID || replay.ID != material.ID || replay.ModuleID == nil || *replay.ModuleID != modules[0].ID ||
				replay.ModuleRequestID == nil || *replay.ModuleRequestID != *prepared.ModuleRequestID {
				t.Fatalf("replayed plan: %+v, %+v, %v", replay, done, err)
			}
		})
	}
}

func testLLMPipeline(t *testing.T, signedIn bool) {
	tx := testQueueDB(t)
	ctx := t.Context()
	if signedIn {
		user := users.User{Email: "student@example.invalid", Name: "Student", PasswordHash: "!test"}
		if err := tx.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		ctx = WithUserID(ctx, user.ID)
	}
	client := pipelineClient(t)
	materials := NewMaterialService(tx, client)
	modules := NewModuleGenerationService(tx, client)
	opts := LLMWorkerOptions{MaxAttempts: 2, LLMRequestTimeout: 5 * time.Second}
	prepare := NewPreparationWorker(materials, opts)
	generate := NewModuleGenerationWorker(modules, opts)
	const materialKey = "0484c7f7-44b2-4c80-a880-8181a13d81d7"
	const moduleKey = "09560cfe-5709-43a8-9985-87ea0512e7fb"
	text := CreateTextMaterialInput{Title: " Reading ", Kind: models.MaterialText, SourceText: " We read books.\r\n"}
	material, request, err := materials.CreateTextMaterialAndQueuePreparation(ctx, materialKey, text)
	if err != nil {
		t.Fatal(err)
	}
	var topic topics.Topic
	if err := tx.First(&topic).Error; err != nil {
		t.Fatal(err)
	}
	plan := CreateGeneratedModuleInput{Title: "Books", TopicID: topic.ID, Difficulty: models.LevelA2, Count: 2,
		Types: []models.ExerciseType{models.ExerciseVocabularyGap, models.ExerciseComprehensionQuestion}}
	if _, _, err := modules.CreateGeneratedModule(ctx, material.ID, moduleKey, plan); !errors.Is(err, ErrMaterialNotReady) {
		t.Fatalf("premature generation: %v", err)
	}

	// 429 откладывает работу, преждевременный повтор не вызывает провайдера.
	if ok, err := prepare.ProcessNextPreparationRequest(t.Context()); !ok || err != nil {
		t.Fatalf("first attempt: %v, %v", ok, err)
	}
	retry, err := materials.GetLLMRequestByID(ctx, request.ID)
	if err != nil || retry.Status != models.LLMQueued || retry.AttemptCount != 1 || retry.LeaseToken != nil ||
		retry.AvailableAt.Sub(retry.CreatedAt) < 120*time.Second {
		t.Fatalf("requeue: %+v, %v", retry, err)
	}
	if ok, err := prepare.ProcessNextPreparationRequest(ctx); ok || err != nil {
		t.Fatalf("early retry: %v, %v", ok, err)
	}
	if err := tx.Model(request).Update("available_at", gorm.Expr("clock_timestamp()")).Error; err != nil {
		t.Fatal(err)
	}
	if ok, err := prepare.ProcessNextPreparationRequest(t.Context()); !ok || err != nil {
		t.Fatalf("second attempt: %v, %v", ok, err)
	}
	replay, done, err := NewMaterialService(tx, nil).CreateTextMaterialAndQueuePreparation(ctx, materialKey, text)
	if err != nil || replay.ID != material.ID || replay.Status != models.MaterialReady || done.ID != request.ID ||
		done.Status != models.LLMSucceeded || done.AttemptCount != 2 || *replay.Level != models.LevelA2 || *replay.ExtractedText != "We read books." {
		t.Fatalf("material replay: %+v, %+v, %v", replay, done, err)
	}
	text.SourceText = "Other text."
	if _, _, err := materials.CreateTextMaterialAndQueuePreparation(ctx, materialKey, text); !errors.Is(err, ErrMaterialIdempotencyConflict) {
		t.Fatalf("same key, different input: %v", err)
	}

	module, job, err := modules.CreateGeneratedModule(ctx, material.ID, moduleKey, plan)
	if err != nil {
		t.Fatal(err)
	}
	// Воркер потерял аренду. Его результат уже нельзя публиковать.
	stale, err := claimNextLLMRequest(ctx, tx, models.LLMGenerateModule, time.Minute, "test", "test")
	if err != nil || stale == nil || stale.ID != job.ID {
		t.Fatalf("claim: %+v, %v", stale, err)
	}
	if err := tx.Model(stale).Update("lease_expires_at", gorm.Expr("clock_timestamp() - interval '1 second'")).Error; err != nil {
		t.Fatal(err)
	}
	if err := generate.saveModuleGenerationOutcome(ctx, stale, nil, errors.New("old failure")); !errors.Is(err, errLLMRequestLeaseLost) {
		t.Fatalf("expired worker: %v", err)
	}
	if ok, err := generate.ProcessNextModuleGenerationRequest(ctx); !ok || err != nil {
		t.Fatalf("recover expired lease: %v, %v", ok, err)
	}
	ready, completed, err := NewModuleGenerationService(tx, nil).CreateGeneratedModule(ctx, material.ID, moduleKey, plan)
	if err != nil || ready.ID != module.ID || ready.Status != models.ModuleReady || ready.ExerciseCount != 2 ||
		completed.ID != job.ID || completed.Status != models.LLMSucceeded || completed.AttemptCount != 2 {
		t.Fatalf("module replay: %+v, %+v, %v", ready, completed, err)
	}
	_, exercises, err := modules.ListGeneratedModuleExercises(ctx, module.ID, 1, 0)
	if err != nil || len(exercises) != 1 || exercises[0].Position != 1 || len(exercises[0].AnswerKey) != 0 || exercises[0].Explanation != "" {
		t.Fatalf("public exercises: %+v, %v", exercises, err)
	}
	choice := "a"
	attempt := WithAttemptKey(ctx, "5d3fb76c-bc35-4df3-95f5-b34b51e8edc8")
	answers := []ModuleAnswer{{ExerciseID: exercises[0].ID, ChoiceID: &choice}}
	review, err := modules.CheckGeneratedModuleAnswers(attempt, module.ID, answers)
	if err != nil || len(review) != 2 || review[0].Status != "correct" || review[1].Status != "skipped" {
		t.Fatalf("review: %+v, %v", review, err)
	}
	if _, err := modules.CheckGeneratedModuleAnswers(attempt, module.ID, answers); err != nil {
		t.Fatal(err)
	}
	var persisted []llm.Answer
	if err := tx.Where("user_id = ?", material.OwnerUserID).Order("id").Find(&persisted).Error; err != nil {
		t.Fatal(err)
	}
	if signedIn {
		if len(persisted) != 2 || persisted[0].Score == nil || *persisted[0].Score != 1 || persisted[1].Status != models.AnswerSkipped || persisted[1].Score != nil {
			t.Fatalf("wrong stored attempt: %+v", persisted)
		}
		if _, err := modules.CheckGeneratedModuleAnswers(attempt, module.ID, []ModuleAnswer{}); !errors.Is(err, ErrMaterialIdempotencyConflict) {
			t.Fatalf("changed attempt accepted: %v", err)
		}
		var word users.UserDictionaryWord
		if err := tx.Where("user_id = ?", material.OwnerUserID).First(&word).Error; err != nil || word.NormalizedWord != "read" || word.CorrectCount != 1 {
			t.Fatalf("dictionary must be updated once: %+v, %v", word, err)
		}
		open := "We read books."
		choice = "b"
		answers = append(answers, ModuleAnswer{ExerciseID: review[1].ExerciseID, Text: &open})
		if _, err := modules.CheckGeneratedModuleAnswers(ctx, module.ID, answers); err != nil {
			t.Fatal(err)
		}
		if err := tx.Where("user_id = ?", material.OwnerUserID).Order("id").Find(&persisted).Error; err != nil ||
			len(persisted) != 4 || persisted[2].Score == nil || *persisted[2].Score != 0 || persisted[3].Status != models.AnswerSelfReview || persisted[3].Score != nil {
			t.Fatalf("new attempt: %+v, %v", persisted, err)
		}
	} else if len(persisted) != 0 {
		t.Fatal("guest attempt persisted")
	}
	other := WithUserID(t.Context(), material.OwnerUserID+1)
	if _, err := materials.GetMaterialByID(other, material.ID); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign material: %v", err)
	}
	if _, err := materials.GetLLMRequestByID(other, request.ID); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign request: %v", err)
	}
	if _, _, err := modules.CreateGeneratedModule(other, material.ID, moduleKey, plan); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign generation: %v", err)
	}
	if _, err := modules.GetGeneratedModuleByID(other, module.ID); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign module: %v", err)
	}
	if _, _, err := modules.ListGeneratedModuleExercises(other, module.ID, 10, 0); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign exercises: %v", err)
	}
	if _, err := modules.CheckGeneratedModuleAnswers(other, module.ID, answers); !errors.Is(err, ErrResourceNotFound) {
		t.Fatalf("foreign answers: %v", err)
	}
	if signedIn {
		if _, err := materials.GetMaterialByID(t.Context(), material.ID); !errors.Is(err, ErrResourceNotFound) {
			t.Fatalf("anonymous access to private material: %v", err)
		}
		if _, err := modules.GetGeneratedModuleByID(t.Context(), module.ID); !errors.Is(err, ErrResourceNotFound) {
			t.Fatalf("anonymous access to private module: %v", err)
		}
	}

	// Невалидный комплект не должен оставить ни одного опубликованного задания.
	bad, _, err := modules.CreateGeneratedModule(ctx, material.ID, "17339534-eff1-47d1-ae8a-77c333df5bf9", plan)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := generate.ProcessNextModuleGenerationRequest(ctx); !ok || err != nil {
		t.Fatalf("malformed generation: %v, %v", ok, err)
	}
	failed, err := modules.GetGeneratedModuleByID(ctx, bad.ID)
	if err != nil || failed.Status != models.ModuleFailed || failed.ErrorCode == nil ||
		*failed.ErrorCode != "LLM_INVALID_RESPONSE" || failed.ExerciseCount != 0 {
		t.Fatalf("unexpected failed module: %+v, %v", failed, err)
	}
}
