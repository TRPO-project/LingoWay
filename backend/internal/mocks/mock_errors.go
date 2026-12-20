package mocks

import (
	"github.com/gin-gonic/gin"
)

// WriteError возвращает ошибку в формате моков.
func WriteError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}
