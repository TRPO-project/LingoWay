package placement

import (
	"sync"
	"time"
)

const placementModuleID int64 = 900001

type placementRecord struct {
	Level       string
	Correct     int
	Total       int
	CompletedAt time.Time
}

var placementState = struct {
	sync.Mutex
	byUser map[int64]placementRecord
}{
	byUser: map[int64]placementRecord{},
}

// placementLevel - простая мок-шкала. На реальном бэкенде уровень должен
// считаться по результатам адаптивного Placement Test, а не по трём вопросам A1.
func placementLevel(correct, total int) string {
	if total == 0 {
		return "A1"
	}
	percent := correct * 100 / total
	switch {
	case percent >= 80:
		return "B1"
	case percent >= 50:
		return "A2"
	default:
		return "A1"
	}
}

func placementForUser(userID int64) (placementRecord, bool) {
	placementState.Lock()
	defer placementState.Unlock()
	record, ok := placementState.byUser[userID]
	return record, ok
}

// LevelForUser возвращает сохранённый мок-уровень для patch /api/me.
func LevelForUser(userID int64) string {
	record, ok := placementForUser(userID)
	if !ok {
		return ""
	}
	return record.Level
}

func completePlacement(userID int64, correct, total int) placementRecord {
	record := placementRecord{
		Level:       placementLevel(correct, total),
		Correct:     correct,
		Total:       total,
		CompletedAt: time.Now().UTC(),
	}
	placementState.Lock()
	placementState.byUser[userID] = record
	placementState.Unlock()
	return record
}
