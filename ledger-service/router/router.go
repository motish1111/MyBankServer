package router

import (
	"banking-ledger/ledger-service/handlers"
	"banking-ledger/ledger-service/middleware"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func New(h *handlers.TransferHandler, logger *zap.Logger, env string, pool *pgxpool.Pool) *gin.Engine {
	if env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger(logger))

	v1 := r.Group("/v1")
	v1.POST("/transfers", middleware.Idempotency(pool, 60), h.CreateTransfer)
	v1.POST("/transfers/:id/reversal", middleware.Idempotency(pool, 60), h.ReverseTransfer)
	v1.GET("/transfers/:id", h.GetTransfer)
	v1.GET("/transfers", h.ListTransfers)

	r.GET("/health/live", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/health/ready", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok", "db": "ok"}) })
	return r
}
