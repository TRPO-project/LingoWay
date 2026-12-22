package progress

import (
	"testing"
	"time"

	"lingoway/internal/models"
	"lingoway/internal/models/users"
	"lingoway/internal/testdb"
)

func TestReviewQueueOrdersBeforeLimitPostgres(t *testing.T) {
	tx := testdb.Open(t)
	user := users.User{Name: "Review", Email: "review@example.test", PasswordHash: "!disabled"}
	if err := tx.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	service := NewService(tx)
	service.now = func() time.Time { return now }
	word := func(text string, repetitions, daysAgo int, stability float64) users.UserDictionaryWord {
		return users.UserDictionaryWord{
			UserID: user.ID, Word: text, NormalizedWord: text, Level: models.LevelA2,
			Repetitions: repetitions, CorrectCount: repetitions, StabilityDays: stability,
			LastReviewedAt: now.AddDate(0, 0, -daysAgo),
		}
	}
	// У "urgent" сохранность ниже, чем у "older", хотя его повторяли позже.
	words := []users.UserDictionaryWord{
		word("older", 2, 6, 6),
		word("urgent", 1, 5, 3),
		word("fresh", 1, 1, 3),
		word("newer", 0, 0, 0.5),
		word("first", 0, 2, 0.5),
		word("second", 0, 2, 0.5),
	}
	if err := tx.Create(&words).Error; err != nil {
		t.Fatal(err)
	}
	queue, err := service.GetReviewQueue(t.Context(), user.ID, ReviewQueueFilter{Limit: 4})
	if err != nil {
		t.Fatal(err)
	}
	if queue.TotalDue != 5 || len(queue.Items) != 4 {
		t.Fatalf("total due = %d, returned = %d, want 5 and 4", queue.TotalDue, len(queue.Items))
	}
	for i, want := range []string{"first", "second", "newer", "urgent"} {
		if got := queue.Items[i].Word; got != want {
			t.Errorf("queue[%d] = %q, want %q", i, got, want)
		}
	}
}
