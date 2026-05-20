package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"banking-ledger/ledger-service/config"
	"banking-ledger/ledger-service/db"
	"banking-ledger/ledger-service/handlers"
	"banking-ledger/ledger-service/repository"
	"banking-ledger/ledger-service/router"
	"banking-ledger/ledger-service/service"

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
	pool := db.NewPool(ctx, cfg.LedgerDBDSN)

	ledgerRepo := repository.NewLedgerRepo(pool)
	ledgerSvc := service.NewLedgerService(ledgerRepo, logger)
	h := handlers.NewTransferHandler(ledgerSvc, logger)

	r := router.New(h, logger, cfg.AppEnv, pool)

	srv := &http.Server{Addr: ":" + strconv.Itoa(cfg.Port), Handler: r, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}
	go func() { logger.Info("ledger-service starting", zap.String("addr", srv.Addr)); srv.ListenAndServe() }()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)
	<-quit
	ctxShutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool.Close()
	_ = srv.Shutdown(ctxShutdown)
}
