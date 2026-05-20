package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"banking-ledger/audit-service/config"
	"banking-ledger/audit-service/db"
	"banking-ledger/audit-service/handlers"
	"banking-ledger/audit-service/repository"
	"banking-ledger/audit-service/router"
	"banking-ledger/audit-service/worker"

	"go.uber.org/zap"
)

func main() {
	cfg := config.Load()
	var zapCfg zap.Config
	if cfg.AppEnv == "development" {
		zapCfg = zap.NewDevelopmentConfig()
	} else {
		zapCfg = zap.NewProductionConfig()
	}
	if lvl := cfg.LogLevel; lvl != "" {
		zapCfg.Level.UnmarshalText([]byte(lvl))
	}
	logger, _ := zapCfg.Build()
	defer logger.Sync()

	ctx := context.Background()
	ledgerPool := db.NewLedgerPool(ctx, cfg.LedgerDSN)
	auditPool := db.NewAuditPool(ctx, cfg.AuditDSN)

	auditRepo := repository.NewAuditRepo(auditPool)
	auditSvc := handlers.NewAuditHandler(auditRepo, logger)

	consumer := worker.NewOutboxConsumer(cfg, ledgerPool, auditPool, logger)
	consumer.Start(ctx)

	r := router.New(auditSvc, logger, cfg.AppEnv)
	srv := &http.Server{Addr: ":" + strconv.Itoa(cfg.Port), Handler: r, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}

	go func() { logger.Info("audit-service starting", zap.String("addr", srv.Addr)); srv.ListenAndServe() }()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)
	<-quit
	consumer.Stop()
	ctxShutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ledgerPool.Close()
	auditPool.Close()
	_ = srv.Shutdown(ctxShutdown)
}
