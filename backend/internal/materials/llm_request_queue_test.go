package materials

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"lingoway/internal/generation"
	"lingoway/internal/models"
	"lingoway/internal/models/llm"
)

func TestRetryPolicy(t *testing.T) {
	temporary := fmt.Errorf("wrapped: %w", &generation.LLMProviderError{Code: "LLM_TIMEOUT", Retryable: true})
	for i, want := range []int{2, 4, 8, 16, 32, 32, 32} {
		got := calculateLLMRetryDelay(i + 1)
		if got != time.Duration(want)*time.Second {
			t.Errorf("attempt %d: unexpected delay %v", i+1, got)
		}
	}
	request := &llm.LLMRequest{AttemptCount: 2}
	if !canRetryLLMRequest(request, temporary, 3) || canRetryLLMRequest(request, temporary, 2) {
		t.Error("attempt limit not enforced")
	}
	if safeLLMFailureCode(temporary) != "LLM_TIMEOUT" {
		t.Error("known error lost")
	}
	for _, err := range []error{
		errors.New("private text"),
		&generation.LLMProviderError{Code: "private text"},
	} {
		if canRetryLLMRequest(request, err, 3) || safeLLMFailureCode(err) != "LLM_UNAVAILABLE" {
			t.Error("untrusted error should not be stored or retried")
		}
	}
}

func TestWorkerStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	runLLMWorker(ctx, time.Hour, "test", func(context.Context) (bool, error) {
		calls++
		if calls == 1 {
			return true, nil
		}
		cancel()
		return false, nil
	})
	if calls != 2 {
		t.Fatalf("got %d calls", calls)
	}
}

func TestDisabledAndInvalidRequests(t *testing.T) {
	ctx := t.Context()
	materials := NewMaterialService(nil, nil)
	modules := NewModuleGenerationService(nil, nil)
	opts := LLMWorkerOptions{}
	if claimed, err := NewPreparationWorker(materials, opts).ProcessNextPreparationRequest(ctx); claimed || err != nil {
		t.Errorf("preparation worker: claimed=%v, error %v", claimed, err)
	}
	if claimed, err := NewModuleGenerationWorker(modules, opts).ProcessNextModuleGenerationRequest(ctx); claimed || err != nil {
		t.Errorf("generation worker: claimed=%v, error %v", claimed, err)
	}
	key, err := generateRandomUUID()
	if err != nil || !idempotencyKeyPattern.MatchString(key) {
		t.Fatalf("invalid key: %v", err)
	}
	input := CreateTextMaterialInput{Title: "Book", Kind: models.MaterialText, SourceText: "Read."}
	if _, _, err := materials.CreateTextMaterialAndQueuePreparation(ctx, key, input); !errors.Is(err, ErrMaterialPreparationUnavailable) {
		t.Errorf("expected service unavailable, got %v", err)
	}
	if _, _, err := materials.CreateTextMaterialAndQueuePreparation(ctx, "bad key", input); !errors.Is(err, ErrInvalidMaterialInput) {
		t.Errorf("invalid key accepted: %v", err)
	}
	module := CreateGeneratedModuleInput{Title: "Book", TopicID: 1, Difficulty: models.LevelA2, Count: 2, Types: []models.ExerciseType{models.ExerciseGrammarTense}}
	if _, _, err := modules.CreateGeneratedModule(ctx, 1, key, module); !errors.Is(err, ErrMaterialPreparationUnavailable) {
		t.Errorf("expected service unavailable, got %v", err)
	}
	module.Count = 1
	if _, _, err := modules.CreateGeneratedModule(ctx, 1, key, module); !errors.Is(err, ErrInvalidMaterialInput) {
		t.Errorf("invalid count accepted: %v", err)
	}
}
