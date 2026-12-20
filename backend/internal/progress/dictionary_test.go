package progress

import (
	"testing"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
)

func TestComputeWordStatus(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		correctCount int
		repetitions  int
		stability    float64
		reviewedAt   time.Time
		want         WordStatus
	}{
		{"never answered correctly -> new", 0, 0, 0.5, now, WordStatusNew},
		{"learned once recently -> learning", 1, 1, 3.0, now, WordStatusLearning},
		{"learned twice recently -> learning", 2, 2, 6.0, now, WordStatusLearning},
		{"learned 3 times with stability 12 -> mastered", 3, 3, 12.0, now, WordStatusMastered},
		{"mastered word decayed past threshold -> needs_review", 3, 3, 12.0, now.Add(-15 * 24 * time.Hour), WordStatusNeedsReview},
		{"previously learned word failed on review -> needs_review", 2, 0, 1.5, now, WordStatusNeedsReview},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mem := ComputeMemoryState(tc.repetitions, tc.stability, tc.reviewedAt, now)
			got := ComputeWordStatus(tc.correctCount, tc.repetitions, tc.stability, mem)
			if got != tc.want {
				t.Fatalf("status = %s, want %s (mem=%+v)", got, tc.want, mem)
			}
		})
	}
}

func TestCalculateDictionarySummary(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	words := []users.UserDictionaryWord{
		{Level: models.LevelA1, CorrectCount: 0, Repetitions: 0, StabilityDays: 0.5, LastReviewedAt: now},
		{Level: models.LevelA1, CorrectCount: 1, Repetitions: 1, StabilityDays: 3.0, LastReviewedAt: now},
		{Level: models.LevelB1, CorrectCount: 3, Repetitions: 3, StabilityDays: 12.0, LastReviewedAt: now},
		{Level: models.LevelB2, CorrectCount: 2, Repetitions: 1, StabilityDays: 3.0, LastReviewedAt: now.Add(-5 * 24 * time.Hour)},
	}

	summary := CalculateDictionarySummary(words, now)
	if summary.TotalWords != 4 || summary.DueForReview != 2 {
		t.Fatalf("unexpected totals: %+v", summary)
	}
	if summary.ByStatus[WordStatusNew] != 1 || summary.ByStatus[WordStatusLearning] != 1 ||
		summary.ByStatus[WordStatusMastered] != 1 || summary.ByStatus[WordStatusNeedsReview] != 1 {
		t.Fatalf("unexpected by_status: %+v", summary.ByStatus)
	}
	if summary.ByLevel[models.LevelA1] != 2 || summary.ByLevel[models.LevelB1] != 1 || summary.ByLevel[models.LevelB2] != 1 {
		t.Fatalf("unexpected by_level: %+v", summary.ByLevel)
	}
}

func TestWordPatchNormalize(t *testing.T) {
	str := func(v string) *string { return &v }
	id := func(v int64) *int64 { return &v }

	t.Run("empty patch rejected", func(t *testing.T) {
		var p WordPatch
		if err := p.Normalize(); err == nil {
			t.Fatalf("expected error for empty patch")
		}
	})

	t.Run("blank string clears nullable field", func(t *testing.T) {
		p := WordPatch{NoteSet: true, Note: str("   "), ExampleSentenceSet: true, ExampleSentence: str("  She uses an algorithm.  ")}
		if err := p.Normalize(); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Note != nil {
			t.Fatalf("expected nil Note after trimming empty string, got %q", *p.Note)
		}
		if p.ExampleSentence == nil || *p.ExampleSentence != "She uses an algorithm." {
			t.Fatalf("unexpected ExampleSentence: %v", p.ExampleSentence)
		}
	})

	t.Run("invalid level rejected", func(t *testing.T) {
		p := WordPatch{LevelSet: true, Level: "Z1"}
		if err := p.Normalize(); err == nil {
			t.Fatalf("expected error for invalid level")
		}
	})

	t.Run("non-positive topic_id rejected", func(t *testing.T) {
		p := WordPatch{TopicIDSet: true, TopicID: id(0)}
		if err := p.Normalize(); err == nil {
			t.Fatalf("expected error for topic_id=0")
		}
	})
}
