package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func Live(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func Ready(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "db": "ok"})
}
