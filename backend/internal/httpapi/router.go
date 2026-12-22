// Package httpapi связывает маршруты с сервисами приложения.
package httpapi

import (
	"net/http"

	"lingoway/internal/materials"
	"lingoway/internal/middleware"
	"lingoway/internal/models/users"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RouterOptions передаёт маршрутизатору зависимости обработчиков.
// Проверка /api/health работает и без сервиса материалов.
type RouterOptions struct {
	// MaterialService различает гостевой и личный режимы по контексту.
	MaterialService MaterialPreparationService
	// ModuleGenerationService создаёт модули из материалов, выдаёт упражнения и проверяет ответы.
	ModuleGenerationService ModuleGenerationService
}

// NewRouter подключает маршруты авторизации, каталога, администрирования и генерации.
// Без options обработчики чтения и генерации материалов возвращают HTTP 503.
// Предварительное извлечение текста из файла выполняется без этих сервисов.
func NewRouter(database *gorm.DB, options ...RouterOptions) *gin.Engine {
	router := gin.Default()
	// Не доверяем переданному клиентом X-Forwarded-For. При появлении обратного
	// прокси его доверенные адреса нужно настроить явно.
	_ = router.SetTrustedProxies(nil)

	api := router.Group("/api")
	api.GET("/health", func(requestContext *gin.Context) {
		requestContext.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	authHandler := NewAuthHandler(database)

	authGroup := api.Group("/auth")
	{
		authGroup.POST("/register", authHandler.Register)
		authGroup.POST("/login", authHandler.Login)
	}

	protected := api.Group("")
	protected.Use(middleware.Auth(), middleware.ActiveUser(database))
	{
		registerProfileRoutes(protected, database)
		registerCatalogRoutes(protected, database)
		registerUserTopicRoutes(protected, database)
		registerPlacementRoutes(protected, database)
		registerProgressRoutes(protected, database)
		registerProgramRoutes(protected, database)
		registerDashboardRoutes(protected, database)
		registerDailyTaskRoutes(protected, database)

		admin := protected.Group("/admin")
		admin.Use(middleware.RequireRole(users.RoleAdmin))
		{
			admin.GET("/dashboard", func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"message": "Admin panel"})
			})
			registerAdminCatalogRoutes(admin, database)
			registerAdminUserRoutes(admin, database)
			registerAdminTopicRoutes(admin, database)
			registerAdminCourseRoutes(admin, database)
		}
	}
	var routerOptions RouterOptions
	if len(options) > 0 {
		routerOptions = options[0]
	}
	materialHandlers := materialHTTPHandler{materialPreparationService: routerOptions.MaterialService}
	moduleHandlers := moduleGenerationHTTPHandler{service: routerOptions.ModuleGenerationService}
	materialAPI := api.Group("")
	materialAPI.Use(func(requestContext *gin.Context) {
		requestContext.Header("Cache-Control", "private, no-store")
		requestContext.Next()
	}, withCredentials(middleware.Auth()), withCredentials(middleware.ActiveUser(database)), func(c *gin.Context) {
		if claims, ok := middleware.GetClaims(c); ok {
			ctx := materials.WithUserID(c.Request.Context(), claims.UserID)
			c.Request = c.Request.WithContext(ctx)
		}
		c.Next()
	})
	materialAPI.POST("/materials/extract", materialHandlers.previewUploadedMaterialText)
	materialAPI.POST("/materials", materialHandlers.createTextMaterial)
	materialAPI.GET("/materials/:material_id", materialHandlers.getMaterialByID)
	materialAPI.GET("/llm-requests/:request_id", materialHandlers.getLLMRequestByID)
	materialAPI.POST("/materials/:material_id/modules", moduleHandlers.createGeneratedModule)
	materialAPI.GET("/modules/:module_id", moduleHandlers.getGeneratedModuleByID)
	materialAPI.GET("/modules/:module_id/exercises", moduleHandlers.listGeneratedModuleExercises)
	materialAPI.POST("/modules/:module_id/results", moduleHandlers.checkGeneratedModuleAnswers)

	return router
}

// Гостевой режим включается только при отсутствии заголовка. Неверный или
// просроченный токен не должен превращать личную загрузку в общедоступную.
func withCredentials(check gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(c.Request.Header.Values("Authorization")) == 0 {
			c.Next()
			return
		}
		check(c)
	}
}
