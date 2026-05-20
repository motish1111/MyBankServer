package router

import (
	"banking-ledger/audit-service/handlers"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func New(h *handlers.AuditHandler, logger *zap.Logger, env string) *gin.Engine {
	if env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())

	v1 := r.Group("/v1")
	v1.GET("/audit", h.ListAudit)
	v1.GET("/audit/:id", h.GetAuditEntry)

	r.GET("/health/live", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/health/ready", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok", "db": "ok"}) })
	return r
}
