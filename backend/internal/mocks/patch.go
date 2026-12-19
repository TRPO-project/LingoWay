package mocks

import (
	"encoding/json"
	"net/http"

	"lingoway/internal/models/users"

	"gorm.io/gorm"
)

// mockLevel задаёт фиксированный уровень для профиля, пока его не отдаёт реальный API.
const mockLevel = "B2"

type patchFunc func(request *http.Request, body []byte, db *gorm.DB) []byte

type patchRule struct {
	method string
	path   string
	apply  patchFunc
}

// patchRules перечисляет существующие эндпоинты, ответы которых дополняются.
// Правило применяется только к успешному JSON-ответу; поля, которые уже есть,
// не перезаписываются.
var patchRules = []patchRule{
	{method: http.MethodGet, path: "/api/me", apply: patchMe},
}

func findPatch(method, path string) (patchFunc, bool) {
	for _, rule := range patchRules {
		if rule.method == method && rule.path == path {
			return rule.apply, true
		}
	}
	return nil, false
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
	addIfMissing(fields, "level", mockLevel)
	patched, err := json.Marshal(fields)
	if err != nil {
		return body
	}
	return patched
}

func addIfMissing(fields map[string]json.RawMessage, key string, value any) {
	if _, exists := fields[key]; exists {
		return
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return
	}
	fields[key] = encoded
}
