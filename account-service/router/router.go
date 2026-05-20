package router

import (
	"banking-ledger/account-service/handlers"
	"banking-ledger/account-service/middleware"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func New(h *handlers.AccountHandler, logger *zap.Logger, env string) *gin.Engine {
	if env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestID())
	r.Use(middleware.Logger(logger))

	v1 := r.Group("/v1")
	v1.POST("/accounts", h.CreateAccount)
	v1.GET("/accounts", h.ListAccounts)
	v1.GET("/accounts/:id", h.GetAccount)
	v1.PATCH("/accounts/:id/status", h.UpdateAccountStatus)

	r.GET("/health/live", handlers.Live)
	r.GET("/health/ready", handlers.Ready)
	return r
}
