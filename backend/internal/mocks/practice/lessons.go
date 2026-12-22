package practice

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"

	"lingoway/internal/mocks"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

//go:embed fixtures/lessons.json
var lessonsJSON []byte

type mockLessonSummary struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	TopicID       int64  `json:"topic_id"`
	TopicName     string `json:"topic_name"`
	Difficulty    string `json:"difficulty"`
	ModuleID      int64  `json:"module_id"`
	QuestionCount int    `json:"question_count"`
}

var lessonSummaries []mockLessonSummary

func init() {
	if err := json.Unmarshal(lessonsJSON, &lessonSummaries); err != nil {
		panic(fmt.Errorf("decode practice lessons fixture: %w", err))
	}
	mocks.RegisterRoute(mocks.RouteMock{
		Method:       http.MethodGet,
		Path:         "/api/lessons",
		RequiresAuth: true,
		Handler:      listLessons,
	})
}

// listLessons отдаёт список мок-уроков для временной страницы практики.
// На реальном бэкенде список уроков должен приходить из программы обучения.
func listLessons(c *gin.Context, _ *gorm.DB) {
	c.JSON(http.StatusOK, gin.H{
		"items":    lessonSummaries,
		"limit":    20,
		"offset":   0,
		"has_more": false,
	})
}
