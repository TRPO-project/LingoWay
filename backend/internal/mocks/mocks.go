// Package mocks добавляет в API данные, которых ещё нет в реальном бэкенде, чтобы
// фронтенд можно было разрабатывать до готовности эндпоинтов. Включается переменной
// окружения MOCKS_ENABLED. Реальные обработчики не меняются: существующие ответы
// дополняются после их выполнения, а недостающие маршруты регистрируются отдельно.
package mocks

import (
	"bytes"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Enabled сообщает, включены ли моки. Без MOCKS_ENABLED=true они выключены.
func Enabled() bool {
	enabled, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("MOCKS_ENABLED")))
	return err == nil && enabled
}

// Wrap оборачивает готовый роутер. При выключенных моках возвращает его без изменений,
// при включённых — регистрирует недостающие маршруты и дополняет ответы из patchRules.
func Wrap(router *gin.Engine, db *gorm.DB) http.Handler {
	if !Enabled() {
		return router
	}
	registerRoutes(router, db)
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		patch, ok := findPatch(request.Method, request.URL.Path)
		if !ok {
			router.ServeHTTP(writer, request)
			return
		}
		buffer := &responseBuffer{header: make(http.Header)}
		router.ServeHTTP(buffer, request)
		if buffer.status == 0 {
			buffer.status = http.StatusOK
		}
		body := buffer.body.Bytes()
		if buffer.status == http.StatusOK && isJSON(buffer.header) {
			body = patch(request, body, db)
		}
		copyHeader(writer.Header(), buffer.header)
		writer.Header().Del("Content-Length")
		if len(body) > 0 {
			writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
		writer.WriteHeader(buffer.status)
		if len(body) == 0 {
			return
		}
		if _, err := writer.Write(body); err != nil {
			log.Printf("mocks: запись ответа: %v", err)
		}
	})
}

// registerRoutes добавляет эндпоинты, которых нет в реальном API. Заполняется по мере
// появления новых экранов; сейчас здесь только патч существующего GET /api/me.
func registerRoutes(router *gin.Engine, db *gorm.DB) {
	_ = router
	_ = db
}

type responseBuffer struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (b *responseBuffer) Header() http.Header { return b.header }

func (b *responseBuffer) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *responseBuffer) Write(data []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(data)
}

func isJSON(header http.Header) bool {
	return strings.Contains(strings.ToLower(header.Get("Content-Type")), "application/json")
}

func copyHeader(destination, source http.Header) {
	for key, values := range source {
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}
