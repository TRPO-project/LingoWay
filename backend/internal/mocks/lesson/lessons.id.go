package lesson

import (
	"net/http"
	"strconv"

	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type mockLessonSummary struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	TopicID       int64  `json:"topic_id"`
	TopicName     string `json:"topic_name"`
	Difficulty    string `json:"difficulty"`
	ModuleID      int64  `json:"module_id"`
	QuestionCount int    `json:"question_count"`
}

type mockLesson struct {
	mockLessonSummary
	Theory     []string         `json:"theory"`
	Vocabulary []VocabularyItem `json:"vocabulary"`
}

func init() {
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/lessons/:lesson_id",
		RequiresAuth: true,
		Handler:      getLesson,
	})
}

// getLesson - мок детального экрана урока. На реальном бэкенде урок должен
// принадлежать этапу программы и ссылаться на реальный модуль с упражнениями.
func getLesson(c *gin.Context, _ *gorm.DB) {
	lessonID, err := strconv.ParseInt(c.Param("lesson_id"), 10, 64)
	if err != nil || lessonID < 1 {
		mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Урок не найден.")
		return
	}
	lesson, ok := lessonByID(lessonID)
	if !ok {
		mocks.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Урок не найден.")
		return
	}
	c.JSON(http.StatusOK, mockLesson{
		mockLessonSummary: mockLessonSummary{
			ID:            lesson.ID,
			Title:         lesson.Title,
			TopicID:       lesson.TopicID,
			TopicName:     lesson.TopicName,
			Difficulty:    lesson.Difficulty,
			ModuleID:      lesson.ModuleID,
			QuestionCount: exerciseCount(lesson.ModuleID),
		},
		Theory:     lesson.Theory,
		Vocabulary: lesson.Vocabulary,
	})
}
