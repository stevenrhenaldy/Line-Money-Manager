package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/database"
	"github.com/atRestaurant/line-money-manager/backend/internal/controller"
	"github.com/atRestaurant/line-money-manager/backend/internal/logger"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/routes"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/atRestaurant/line-money-manager/backend/internal/service/bot"
	"github.com/gin-gonic/gin"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func main() {
	cfg := config.Load()
	logger.Init(cfg.AppEnv)

	if err := cfg.Validate(); err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}

	cache, err := database.NewRedis(cfg)
	if err != nil {
		slog.Warn("redis unavailable; continuing without cache", "error", err)
		cache = nil
	}

	var lineAPI *messaging_api.MessagingApiAPI
	if cfg.LineChannelAccessToken != "" {
		api, err := messaging_api.NewMessagingApiAPI(cfg.LineChannelAccessToken)
		if err != nil {
			slog.Warn("failed to initialize LINE Messaging API", "error", err)
		} else {
			lineAPI = api
		}
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)

	authSvc := service.NewAuthService(cfg, userRepo)
	txSvc := service.NewTransactionService(txRepo, userRepo)
	exportSvc := service.NewExportService(cfg, txRepo, userRepo)
	botSvc := bot.NewService(cfg, lineAPI, userRepo, txRepo, refRepo)

	authCtrl := controller.NewAuthController(cfg, authSvc, userRepo, refRepo)
	txCtrl := controller.NewTransactionController(txSvc)
	catCtrl := controller.NewCategoryController(refRepo)
	exportCtrl := controller.NewExportController(exportSvc)
	webhookCtrl := controller.NewWebhookController(cfg, botSvc)

	router := routes.NewRouter(cfg, db, cache, authCtrl, txCtrl, catCtrl, exportCtrl, webhookCtrl)

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server listening", "port", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		slog.Info("shutting down server")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced to shutdown", "error", err)
	}

	if cache != nil && cache.Client != nil {
		if err := cache.Client.Close(); err != nil {
			slog.Warn("redis close error", "error", err)
		}
	}
	if sqlDB, err := db.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			slog.Warn("postgres close error", "error", err)
		}
	}

	slog.Info("server stopped")
}
