package mocks

import (
	"encoding/json"
	"net/http"

	"lingoway/internal/models/users"

	"gorm.io/gorm"
)

// mockLevel задаёт фиксированный уровень для профиля, пока его не отдаёт реальный API.
const mockLevel = "B2"

func init() {
	registerPatch(patchRule{method: http.MethodGet, path: "/api/me", apply: patchMe})
}

// patchMe дополняет GET /api/me полями пользователя из БД и уровнем-фикстурой.
// Сейчас обработчик отдаёт только user_id и role. Когда он начнёт возвращать
// полный объект User, правило можно удалить.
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
	addIfMissing(fields, "id", user.ID)
	addIfMissing(fields, "email", user.Email)
	addIfMissing(fields, "name", user.Name)
	addIfMissing(fields, "role", user.Role)
	addIfMissing(fields, "is_blocked", user.IsBlocked)
	addIfMissing(fields, "created_at", user.CreatedAt)
	level := mockLevel
	if placementLevel := placementLevelForUser(userID); placementLevel != "" {
		level = placementLevel
	}
	addIfMissing(fields, "level", level)
	patched, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return patched
}
