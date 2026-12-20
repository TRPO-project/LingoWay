package common

import (
	"encoding/json"
	"net/http"
	"strings"

	"lingoway/internal/mocks"
	"lingoway/internal/mocks/placement"
	"lingoway/internal/models/users"

	"gorm.io/gorm"
)

// mockLevel задаёт фиксированный уровень для профиля, пока его не отдаёт реальный API.
const mockLevel = "B2"

func init() {
	mocks.RegisterPatch(mocks.PatchRule{
		Method: http.MethodGet,
		Path:   "/api/me",
		Apply:  patchMe,
	})
}

// patchMe дополняет GET /api/me полями пользователя из БД и уровнем. Уровень
// берётся из результата Placement Test, а до его прохождения остаётся B2.
// Когда обработчик начнёт возвращать полный объект User, правило можно удалить.
func patchMe(request *http.Request, body []byte, db *gorm.DB) []byte {
	if db == nil {
		return body
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return body
	}
	rawID, ok := fields["user_id"]
	if !ok {
		rawID, ok = fields["id"]
	}
	if !ok {
		return body
	}
	var userID int64
	if err := json.Unmarshal(rawID, &userID); err != nil || userID < 1 {
		return body
	}
	var user users.User
	err := db.WithContext(request.Context()).
		Select("id", "email", "name", "role", "is_blocked", "created_at").
		Where("id = ?", userID).
		Take(&user).Error
	if err != nil {
		return body
	}
	mocks.AddIfMissing(fields, "id", user.ID)
	mocks.AddIfMissing(fields, "email", user.Email)
	mocks.AddIfMissing(fields, "name", user.Name)
	mocks.AddIfMissing(fields, "role", user.Role)
	mocks.AddIfMissing(fields, "is_blocked", user.IsBlocked)
	mocks.AddIfMissing(fields, "created_at", user.CreatedAt)
	rawLevel, hasLevel := fields["level"]
	if !hasLevel || strings.TrimSpace(string(rawLevel)) == "null" {
		level := mockLevel
		if placementLevel := placement.LevelForUser(userID); placementLevel != "" {
			level = placementLevel
		}
		if encoded, err := json.Marshal(level); err == nil {
			fields["level"] = encoded
		}
	}
	patched, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return patched
}
