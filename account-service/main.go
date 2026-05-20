package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"banking-ledger/account-service/config"
	"banking-ledger/account-service/db"
	"banking-ledger/account-service/handlers"
	"banking-ledger/account-service/repository"
	"banking-ledger/account-service/router"
	"banking-ledger/account-service/service"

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

	acctRepo := repository.NewAccountRepo(pool)
	acctSvc := service.NewAccountService(acctRepo, pool, logger)
	acctHandler := handlers.NewAccountHandler(acctSvc, logger)

	r := router.New(acctHandler, logger, cfg.AppEnv)

	srv := &http.Server{
		Addr:         ":" + strconv.Itoa(cfg.Port),
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		logger.Info("starting server", zap.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt)
	<-quit

	ctxShutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool.Close()
	if err := srv.Shutdown(ctxShutdown); err != nil {
		logger.Fatal("shutdown failed", zap.Error(err))
	}
}
