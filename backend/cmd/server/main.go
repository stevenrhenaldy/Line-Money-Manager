package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/imagetool"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/logger"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/mcpserver"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/photostore"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/routes"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/safe"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/bot"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/receipt"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/richmenu"
	"gorm.io/gorm"
)

func main() {
	cfg := config.Load()
	logger.Init(cfg.AppEnv)

	if err := cfg.Validate(); err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	for _, w := range cfg.Warnings() {
		slog.Warn("configuration warning", "message", w)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}

	// Never run against the integer-key schema, with or without AUTO_MIGRATE.
	if err := database.CheckNotLegacy(context.Background(), db); err != nil {
		slog.Error("startup refused", "error", err)
		os.Exit(1)
	}

	if cfg.AutoMigrate {
		migCtx, migCancel := context.WithTimeout(context.Background(), 30*time.Second)
		applied, err := database.MigrateUp(migCtx, db)
		migCancel()
		if err != nil {
			slog.Error("auto-migration failed", "error", err)
			os.Exit(1)
		}
		if len(applied) > 0 {
			slog.Info("auto-migrations applied", "versions", applied)
		}
		if err := seeders.SeedAll(db); err != nil {
			slog.Error("auto-seed failed", "error", err)
			os.Exit(1)
		}
	}

	cache, err := database.NewRedis(cfg)
	if err != nil {
		slog.Warn("redis unavailable; continuing without cache", "error", err)
		cache = nil
	}

	var (
		lineAPI *messaging_api.MessagingApiAPI
		blobAPI *messaging_api.MessagingApiBlobAPI
	)
	if cfg.LineChannelAccessToken != "" {
		api, err := messaging_api.NewMessagingApiAPI(cfg.LineChannelAccessToken)
		if err != nil {
			slog.Warn("failed to initialize LINE Messaging API", "error", err)
		} else {
			lineAPI = api
		}
		bAPI, err := messaging_api.NewMessagingApiBlobAPI(
			cfg.LineChannelAccessToken,
			// The default client waits forever, and a reply can only be sent for a short time.
			messaging_api.WithBlobHTTPClient(&http.Client{Timeout: 15 * time.Second}),
		)
		if err != nil {
			slog.Warn("failed to initialize LINE Messaging Blob API", "error", err)
		} else {
			blobAPI = bAPI
		}
	}

	userRepo := repository.NewUserRepository(db, cache)
	txRepo := repository.NewTransactionRepository(db)
	refRepo := repository.NewReferenceRepository(db, cache)
	budgetRepo := repository.NewBudgetRepository(db)
	recurringRepo := repository.NewRecurringRepository(db)
	invoiceDrawRepo := repository.NewInvoiceDrawRepository(db)
	debtRepo := repository.NewDebtRepository(db)
	noteRepo := repository.NewNoteRepository(db)
	ledgerRepo := repository.NewLedgerRepository(db)

	merchantRuleRepo := repository.NewMerchantRuleRepository(db)
	merchantRuleSvc := service.NewMerchantRuleService(merchantRuleRepo, refRepo)

	authSvc := service.NewAuthService(cfg, userRepo)
	authSvc.SetSessionStore(repository.NewSessionRepository(cache))
	txSvc := service.NewTransactionService(txRepo, userRepo)
	txSvc.SetCategoryFinder(refRepo)
	txSvc.SetMerchantRuleService(merchantRuleSvc)
	txSvc.SetLedgerFinder(ledgerRepo)
	catSvc := service.NewCategoryService(refRepo)
	searchSvc := service.NewSearchService(cfg, txRepo)
	if searchSvc.Enabled() {
		indexCtx, indexCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := searchSvc.EnsureIndex(indexCtx); err != nil {
			slog.Warn("meilisearch ensure index failed; continuing with fallback", "error", err)
		}
		indexCancel()
	}
	authSvc.SetSearchService(searchSvc)
	authSvc.SetCategoryCacheInvalidator(refRepo)
	if lineAPI != nil {
		authSvc.SetRichMenuUnlinker(func(lineUserID string) error {
			_, err := lineAPI.UnlinkRichMenuIdFromUser(lineUserID)
			return err
		})
	}
	var richMenuLinker *richmenu.Linker
	if lineAPI != nil {
		richMenuLinker = richmenu.NewLinker(lineAPI, userRepo, cfg.LineRichMenuID, cfg.LineRichMenuDarkID)
	}
	txSvc.SetSearchService(searchSvc)
	txTrashSvc := service.NewTransactionTrashService(txRepo, userRepo, searchSvc)
	mailer := service.NewMailer(cfg)
	emailSvc := service.NewEmailService(userRepo, repository.NewEmailCodeRepository(cache), mailer, cfg.JWTSecret, cfg.AppBaseURL)
	exportSvc := service.NewExportService(mailer, txRepo, userRepo)
	exportSvc.SetNoteRepository(noteRepo)
	budgetSvc := service.NewBudgetService(budgetRepo, txRepo, userRepo, refRepo)
	budgetSvc.SetRecurringLister(recurringRepo)
	recurringSvc := service.NewRecurringService(recurringRepo, txRepo, userRepo, refRepo)
	recurringSvc.SetSearchService(searchSvc)
	debtSvc := service.NewDebtService(debtRepo, userRepo, refRepo)
	debtSvc.SetSearchService(searchSvc)
	noteSvc := service.NewNoteService(noteRepo)
	invoiceSvc := service.NewInvoiceService(txRepo, userRepo)
	invoiceSvc.SetDrawFinder(invoiceDrawRepo)
	invoiceSvc.SetCategoryLister(refRepo)
	invoiceSvc.SetMerchantRuleService(merchantRuleSvc)
	invoiceSvc.SetSearchService(searchSvc)
	invoiceSvc.SetLedgerFinder(ledgerRepo)
	ledgerSvc := service.NewLedgerService(ledgerRepo, userRepo, refRepo)
	invoiceSyncer := service.NewInvoiceDrawSyncer(invoiceDrawRepo, service.DefaultMOFFeedURL)

	imageTools := imagetool.NewRunner()
	photoSvc := newPhotoService(cfg, db, imageTools)
	var photoCtrl *controller.PhotoController
	if photoSvc != nil {
		photoCtrl = controller.NewPhotoController(photoSvc)
		authSvc.SetPhotoRemover(photoSvc.DeleteUserFiles)
		txTrashSvc.SetPhotoRemover(photoSvc.DeleteFiles)
		txSvc.SetPhotoFinder(repository.NewPhotoRepository(db))
	}

	receiptScanner := receipt.NewScanner(imageTools, cfg.GeminiAPIKey, cfg.GeminiModel)
	txSvc.SetReceiptScanner(receiptScanner)
	txSvc.SetCategoryLister(refRepo)
	botSvc := bot.NewService(cfg, lineAPI, userRepo, txRepo, refRepo, richMenuLinker)
	botSvc.SetSearchService(searchSvc)
	botSvc.SetBlobAPI(blobAPI)
	botSvc.SetCache(cache)
	botSvc.SetReceiptScanner(receiptScanner)
	if photoSvc != nil {
		botSvc.SetPhotoKeeper(photoSvc)
	}
	botSvc.SetBudgetChecker(budgetSvc)
	botSvc.SetMerchantRuleService(merchantRuleSvc)
	botSvc.SetDebtService(debtSvc)
	botSvc.SetNoteService(noteSvc)
	botSvc.SetLedgerService(ledgerSvc)

	authCtrl := controller.NewAuthController(cfg, authSvc, userRepo, refRepo)
	authCtrl.SetRichMenuLinker(richMenuLinker)
	txCtrl := controller.NewTransactionController(txSvc)
	catCtrl := controller.NewCategoryController(catSvc)
	reviewCtrl := controller.NewReviewController(service.NewReviewService(txRepo, userRepo, refRepo, merchantRuleSvc, searchSvc))
	exportCtrl := controller.NewExportController(exportSvc)
	emailCtrl := controller.NewEmailController(cfg, emailSvc)
	webhookCtrl := controller.NewWebhookController(cfg, botSvc)
	budgetCtrl := controller.NewBudgetController(budgetSvc)
	recurringCtrl := controller.NewRecurringController(recurringSvc)
	invoiceCtrl := controller.NewInvoiceController(invoiceSvc)
	merchantRuleCtrl := controller.NewMerchantRuleController(merchantRuleSvc)
	debtCtrl := controller.NewDebtController(debtSvc)
	noteCtrl := controller.NewNoteController(noteSvc)
	ledgerCtrl := controller.NewLedgerController(ledgerSvc)

	var (
		apiTokenCtrl *controller.APITokenController
		mcpCtrl      *controller.MCPController
		oauthCtrl    *controller.OAuthController
	)
	if cfg.AssistantsEnabled() {
		apiTokenRepo := repository.NewAPITokenRepository(db)
		apiTokenSvc := service.NewAPITokenService(apiTokenRepo)
		var oauthSvc *service.OAuthService
		if cfg.AppBaseURL != "" {
			oauthSvc = service.NewOAuthService(repository.NewOAuthRepository(db), apiTokenRepo,
				cfg.JWTSecret, cfg.AppBaseURL, cfg.AppBaseURL+routes.MCPPath, cfg.MCPRedirectURIs)
			oauthCtrl = controller.NewOAuthController(oauthSvc)
		} else {
			slog.Warn("assistants can connect only with a token, because APP_BASE_URL is not set")
		}
		apiTokenCtrl = controller.NewAPITokenController(apiTokenSvc)
		mcpCtrl = controller.NewMCPController(apiTokenSvc, oauthSvc, mcpserver.New(mcpserver.Services{
			Transactions: txSvc,
			Budgets:      budgetSvc,
			Recurring:    recurringSvc,
			Categories:   catSvc,
			Ledgers:      ledgerSvc,
		}), cfg.CORSAllowedOrigins)
	}

	router := routes.NewRouter(routes.Dependencies{
		Config:           cfg,
		DB:               db,
		Cache:            cache,
		UserChecker:      userRepo,
		SearchService:    searchSvc,
		AuthCtrl:         authCtrl,
		TxCtrl:           txCtrl,
		CatCtrl:          catCtrl,
		ExportCtrl:       exportCtrl,
		EmailCtrl:        emailCtrl,
		WebhookCtrl:      webhookCtrl,
		BudgetCtrl:       budgetCtrl,
		RecurringCtrl:    recurringCtrl,
		InvoiceCtrl:      invoiceCtrl,
		MerchantRuleCtrl: merchantRuleCtrl,
		DebtCtrl:         debtCtrl,
		NoteCtrl:         noteCtrl,
		ReviewCtrl:       reviewCtrl,
		TxTrashCtrl:      controller.NewTransactionTrashController(txTrashSvc),
		LedgerCtrl:       ledgerCtrl,
		PhotoCtrl:        photoCtrl,
		APITokenCtrl:     apiTokenCtrl,
		MCPCtrl:          mcpCtrl,
		OAuthCtrl:        oauthCtrl,
	})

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

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		runDue := func() {
			// Contain a panic to this run so the ticker loop keeps running.
			defer safe.Recover("recurring transactions")
			runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if n, err := recurringSvc.ProcessDue(runCtx, time.Now()); err != nil {
				slog.Warn("recurring transactions process failed", "error", err)
			} else if n > 0 {
				slog.Info("processed due recurring transactions", "count", n)
			}
		}

		runDue()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runDue()
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		invoiceSyncer.RunScheduledSync(ctx)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		runPurge := func() {
			// Contain a panic to this run so the ticker loop keeps running.
			defer safe.Recover("expired trash purge")
			runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if n, err := noteSvc.PurgeExpired(runCtx, time.Now()); err != nil {
				slog.Warn("expired notes cleanup failed", "error", err)
			} else if n > 0 {
				slog.Info("purged expired notes from trash", "count", n)
			}
			if n, err := txTrashSvc.PurgeExpired(runCtx, time.Now()); err != nil {
				slog.Warn("expired transactions cleanup failed", "error", err)
			} else if n > 0 {
				slog.Info("purged expired transactions from trash", "count", n)
			}
			if photoSvc == nil {
				return
			}
			if n, err := photoSvc.CleanUp(runCtx, time.Now(), false); err != nil {
				slog.Error("photo cleanup failed", "error", err)
			} else if n > 0 {
				slog.Info("removed photo files without a transaction", "count", n)
			}
		}

		runPurge()
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runPurge()
			}
		}
	}()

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
			stop()
			wg.Wait()
			os.Exit(1)
		}
	case <-ctx.Done():
		slog.Info("shutting down server")
	}

	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("server forced to shutdown", "error", err)
	}

	wg.Wait()

	if err := botSvc.Shutdown(shutdownCtx); err != nil {
		slog.Warn("bot service shutdown error", "error", err)
	}
	exportSvc.Wait()
	searchSvc.Wait()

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

// newPhotoService returns nil when photos are switched off. A folder that cannot be written to also
// switches them off instead of stopping the server, because production updates by itself.
func newPhotoService(cfg *config.Config, db *gorm.DB, tools *imagetool.Runner) *service.PhotoService {
	if !cfg.PhotosEnabled() {
		return nil
	}
	store, err := photostore.Open(cfg.PhotoDir)
	if err != nil {
		slog.Error("photos are switched off: PHOTO_DIR cannot be used", "error", err)
		cfg.PhotoDir = ""
		return nil
	}
	return service.NewPhotoService(repository.NewPhotoRepository(db), store, tools)
}
