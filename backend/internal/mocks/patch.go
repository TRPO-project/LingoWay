package mocks

import (
	"encoding/json"
	"net/http"

	"gorm.io/gorm"
)

// PatchRule описывает дополнение ответа реального API. Пакет страницы
// регистрирует правило в init().
type PatchRule struct {
	Method string
	Path   string
	Apply  func(request *http.Request, body []byte, db *gorm.DB) []byte
}

// patchRules собирает правила из пакетов страниц.
var patchRules []PatchRule

// RegisterPatch добавляет правило дополнения ответа.
func RegisterPatch(rule PatchRule) {
	patchRules = append(patchRules, rule)
}

func findPatch(method, path string) (func(*http.Request, []byte, *gorm.DB) []byte, bool) {
	for _, rule := range patchRules {
		if rule.Method == method && rule.Path == path {
			return rule.Apply, true
		}
	}
	return nil, false
}

// AddIfMissing добавляет поле в JSON-объект, если его там ещё нет.
func AddIfMissing(fields map[string]json.RawMessage, key string, value any) {
	if _, exists := fields[key]; exists {
		return
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return
	}
	fields[key] = encoded
}
