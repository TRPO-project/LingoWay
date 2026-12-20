package mocks

import (
	"lingoway/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RouteMock описывает эндпоинт, которого нет в реальном API. Пакет страницы
// регистрирует такой маршрут в init().
type RouteMock struct {
	Method       string
	Path         string
	RequiresAuth bool
	Handler      func(*gin.Context, *gorm.DB)
}

// routeMocks собирает маршруты из пакетов страниц.
var routeMocks []RouteMock

// RegisterRoute добавляет мок-маршрут в общий реестр.
func RegisterRoute(mock RouteMock) {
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
		if existing[mock.Method+" "+mock.Path] {
			continue
		}
		handlers := make([]gin.HandlerFunc, 0, 3)
		if mock.RequiresAuth {
			handlers = append(handlers, middleware.Auth(), middleware.ActiveUser(db))
		}
		handlers = append(handlers, func(c *gin.Context) { mock.Handler(c, db) })
		router.Handle(mock.Method, mock.Path, handlers...)
	}
}
