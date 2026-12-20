package mocks

import (
	"net/http"

	"lingoway/internal/mocks/fixtures"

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

func init() {
	registerRoute(routeMock{
		method:       http.MethodGet,
		path:         "/api/lessons",
		requiresAuth: true,
		handler:      listLessons,
	})
}

func lessonSummary(lesson fixtures.Lesson) mockLessonSummary {
	return mockLessonSummary{
		ID:            lesson.ID,
		Title:         lesson.Title,
		TopicID:       lesson.TopicID,
		TopicName:     lesson.TopicName,
		Difficulty:    lesson.Difficulty,
		ModuleID:      lesson.ModuleID,
		QuestionCount: fixtures.ExerciseCount(lesson.ModuleID),
	}
}

// listLessons отдаёт список мок-уроков для временной страницы практики.
// На реальном бэкенде список уроков должен приходить из программы обучения.
func listLessons(c *gin.Context, _ *gorm.DB) {
	fixtureLessons := fixtures.Lessons()
	items := make([]mockLessonSummary, 0, len(fixtureLessons))
	for _, lesson := range fixtureLessons {
		items = append(items, lessonSummary(lesson))
	}
	c.JSON(http.StatusOK, gin.H{
		"items":    items,
		"limit":    20,
		"offset":   0,
		"has_more": false,
	})
}
