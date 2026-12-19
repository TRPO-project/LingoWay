package mocks

import (
	"lingoway/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// routeMock описывает эндпоинт, которого нет в реальном API. Файл эндпоинта
// регистрирует такой маршрут в init().
type routeMock struct {
	method       string
	path         string
	requiresAuth bool
	handler      func(*gin.Context, *gorm.DB)
}

// routeMocks собирает маршруты из файлов конкретных эндпоинтов.
var routeMocks []routeMock

func registerRoute(mock routeMock) {
	routeMocks = append(routeMocks, mock)
}

// registerRoutes добавляет мок-эндпоинты, которых ещё нет в роутере. Реальный
// эндпоинт с тем же методом и путём остаётся главнее, мок для него пропускается.
func registerRoutes(router *gin.Engine, db *gorm.DB) {
	existing := make(map[string]bool)
	for _, route := range router.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, mock := range routeMocks {
		if existing[mock.method+" "+mock.path] {
			continue
		}
		handlers := make([]gin.HandlerFunc, 0, 3)
		if mock.requiresAuth {
			handlers = append(handlers, middleware.Auth(), middleware.ActiveUser(db))
		}
		handlers = append(handlers, func(c *gin.Context) { mock.handler(c, db) })
		router.Handle(mock.method, mock.path, handlers...)
	}
}
