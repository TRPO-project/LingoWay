package mocks

import (
	"encoding/json"
	"net/http"

	"gorm.io/gorm"
)

type patchFunc func(request *http.Request, body []byte, db *gorm.DB) []byte

type patchRule struct {
	method string
	path   string
	apply  patchFunc
}

// patchRules собирает правила из файлов конкретных эндпоинтов. Файл эндпоинта
// регистрирует своё правило в init().
var patchRules []patchRule

func registerPatch(rule patchRule) {
	patchRules = append(patchRules, rule)
}

func findPatch(method, path string) (patchFunc, bool) {
	for _, rule := range patchRules {
		if rule.method == method && rule.path == path {
			return rule.apply, true
		}
	}
	return nil, false
}

// addIfMissing добавляет поле в JSON-объект, если его там ещё нет.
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
