package mocks

import (
	"net/http"
	"strconv"

	"lingoway/internal/mocks/fixtures"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type mockLesson struct {
	mockLessonSummary
	Theory     []string                  `json:"theory"`
	Vocabulary []fixtures.VocabularyItem `json:"vocabulary"`
}

func init() {
	registerRoute(routeMock{
		method:       http.MethodGet,
		path:         "/api/lessons/:lesson_id",
		requiresAuth: true,
		handler:      getLesson,
	})
}

// getLesson - мок детального экрана урока. На реальном бэкенде урок должен
// принадлежать этапу программы и ссылаться на реальный модуль с упражнениями.
func getLesson(c *gin.Context, _ *gorm.DB) {
	lessonID, err := strconv.ParseInt(c.Param("lesson_id"), 10, 64)
	if err != nil || lessonID < 1 {
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{"code": "NOT_FOUND", "message": "Урок не найден."},
		})
		return
	}
	lesson, ok := fixtures.LessonByID(lessonID)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"error": gin.H{"code": "NOT_FOUND", "message": "Урок не найден."},
		})
		return
	}
	c.JSON(http.StatusOK, mockLesson{
		mockLessonSummary: lessonSummary(lesson),
		Theory:            lesson.Theory,
		Vocabulary:        lesson.Vocabulary,
	})
}
