package routes

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/controller"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/metrics"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/middleware"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"gorm.io/gorm"
)

const (
	maxJSONBodyBytes          int64 = 1 << 20  // 1 MiB
	maxUploadBodyBytes        int64 = 3 << 20  // 3 MiB
	maxReceiptUploadBodyBytes int64 = 9 << 20  // 9 MiB (allows 8 MiB receipt + multipart overhead)
	maxMCPBodyBytes           int64 = 64 << 10 // 64 KiB; questions are short

	maxOAuthBodyBytes int64 = 16 << 10 // 16 KiB

	// MCPPath is the address assistants connect to.
	MCPPath       = "/mcp"
	oauthPath     = "/oauth"
	wellKnownPath = "/.well-known"
)

type Dependencies struct {
	Config           *config.Config
	DB               *gorm.DB
	Cache            *database.Cache
	UserChecker      middleware.UserExistenceChecker
	SearchService    *service.SearchService
	AuthCtrl         *controller.AuthController
	TxCtrl           *controller.TransactionController
	CatCtrl          *controller.CategoryController
	ExportCtrl       *controller.ExportController
	EmailCtrl        *controller.EmailController
	WebhookCtrl      *controller.WebhookController
	BudgetCtrl       *controller.BudgetController
	RecurringCtrl    *controller.RecurringController
	InvoiceCtrl      *controller.InvoiceController
	MerchantRuleCtrl *controller.MerchantRuleController
	DebtCtrl         *controller.DebtController
	LedgerCtrl       *controller.LedgerController
	NoteCtrl         *controller.NoteController
	ReviewCtrl       *controller.ReviewController
	TxTrashCtrl      *controller.TransactionTrashController
	// PhotoCtrl is nil when photos are switched off.
	PhotoCtrl *controller.PhotoController
	// APITokenCtrl and MCPCtrl are nil when AI assistants may not connect.
	APITokenCtrl *controller.APITokenController
	MCPCtrl      *controller.MCPController
	// OAuthCtrl is nil when assistants may not connect by sign-in.
	OAuthCtrl *controller.OAuthController
}

func NewRouter(deps Dependencies) *gin.Engine {
	cfg := deps.Config

	r := gin.New()
	var proxies []string
	if len(cfg.TrustedProxies) > 0 {
		proxies = cfg.TrustedProxies
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		slog.Error("invalid trusted proxies config, disabling trusted proxies", "error", err)
		_ = r.SetTrustedProxies(nil)
	}

	r.Use(
		middleware.RequestID(),
		middleware.RequestLogger(),
		gin.Recovery(),
		middleware.SecurityHeaders(),
		cors.New(cors.Config{
			AllowOrigins: cfg.CORSAllowedOrigins,
			AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowHeaders: []string{"Origin", "Content-Type", "Authorization"},
		}),
	)

	r.GET("/health", healthHandler(deps.DB, deps.Cache, deps.SearchService))
	r.GET("/metrics", metrics.Handler(deps.DB, cfg.MetricsToken))
	r.POST("/webhook", middleware.MaxBodyBytes(maxJSONBodyBytes), deps.WebhookCtrl.Handle)

	if deps.MCPCtrl != nil {
		// Any, so the MCP handler answers other methods itself, as the standard asks.
		r.Any(
			MCPPath,
			deps.MCPCtrl.CheckOrigin,
			middleware.MaxBodyBytes(maxMCPBodyBytes),
			// An assistant's users share its few addresses, so this only stops token guessing.
			middleware.RateLimit(deps.Cache, "mcp_ip", 600, time.Minute, middleware.KeyByIP),
			deps.MCPCtrl.Authenticate,
			middleware.RateLimit(deps.Cache, "mcp_user", 120, time.Minute, middleware.KeyByUserOrIP),
			deps.MCPCtrl.Handle,
		)
	}

	if deps.OAuthCtrl != nil {
		// Assistants ask with and without the path of the address they connect to.
		r.GET(wellKnownPath+"/oauth-protected-resource", deps.OAuthCtrl.ResourceMetadata)
		r.GET(wellKnownPath+"/oauth-protected-resource"+MCPPath, deps.OAuthCtrl.ResourceMetadata)
		r.GET(wellKnownPath+"/oauth-authorization-server", deps.OAuthCtrl.ServerMetadata)

		oauth := r.Group(oauthPath, middleware.MaxBodyBytes(maxOAuthBodyBytes))
		oauth.GET("/authorize", deps.OAuthCtrl.Authorize)
		oauth.POST(
			"/register",
			middleware.RateLimit(deps.Cache, "oauth_register", 30, time.Minute, middleware.KeyByIP),
			deps.OAuthCtrl.Register,
		)
		oauth.POST(
			"/token",
			middleware.RateLimit(deps.Cache, "oauth_token", 120, time.Minute, middleware.KeyByIP),
			deps.OAuthCtrl.Token,
		)
	}

	v1 := r.Group("/api/v1")
	{
		v1.GET("/config", deps.AuthCtrl.GetConfig)
		v1.POST(
			"/auth/liff",
			middleware.MaxBodyBytes(maxJSONBodyBytes),
			middleware.RateLimit(deps.Cache, "auth_liff", 20, time.Minute, middleware.KeyByIP),
			deps.AuthCtrl.LiffLogin,
		)
		v1.POST(
			"/auth/session",
			middleware.MaxBodyBytes(maxJSONBodyBytes),
			middleware.RateLimit(deps.Cache, "auth_session", 60, time.Minute, middleware.KeyByIP),
			deps.AuthCtrl.ResumeSession,
		)
		v1.POST(
			"/auth/logout",
			middleware.MaxBodyBytes(maxJSONBodyBytes),
			middleware.RateLimit(deps.Cache, "auth_logout", 60, time.Minute, middleware.KeyByIP),
			deps.AuthCtrl.Logout,
		)

		if deps.EmailCtrl != nil {
			v1.POST(
				"/auth/email/confirm",
				middleware.MaxBodyBytes(maxJSONBodyBytes),
				middleware.RateLimit(deps.Cache, "email_confirm", 20, time.Minute, middleware.KeyByIP),
				deps.EmailCtrl.ConfirmLink,
			)
		}

		protected := v1.Group(
			"",
			middleware.JWTAuth(cfg.JWTSecret, deps.UserChecker),
			// Far above normal use; stops one account from flooding the server.
			middleware.RateLimit(deps.Cache, "api_user", 300, time.Minute, middleware.KeyByUserOrIP),
		)
		{
			jsonProtected := protected.Group("", middleware.MaxBodyBytes(maxJSONBodyBytes))
			{
				jsonProtected.GET("/auth/me", deps.AuthCtrl.Me)
				jsonProtected.PUT("/auth/me", deps.AuthCtrl.UpdatePreferences)
				jsonProtected.PUT("/auth/me/carrier-code", deps.AuthCtrl.UpdateCarrierCode)
				jsonProtected.PUT("/auth/me/chat-menu", deps.AuthCtrl.UpdateChatMenu)
				jsonProtected.PUT("/auth/me/receipt-photos", deps.AuthCtrl.UpdateReceiptPhotos)
				jsonProtected.DELETE(
					"/auth/me",
					middleware.RateLimit(deps.Cache, "auth_delete_me", 5, 15*time.Minute, middleware.KeyByUserOrIP),
					deps.AuthCtrl.DeleteAccount,
				)
				if deps.EmailCtrl != nil {
					jsonProtected.POST(
						"/auth/me/email",
						// These go to an address not yet known to be the user's, so keep these few.
						middleware.RateLimit(deps.Cache, "email_code", 5, 15*time.Minute, middleware.KeyByUserOrIP),
						middleware.RateLimit(deps.Cache, "email_code_daily", 10, 24*time.Hour, middleware.KeyByUserOrIP),
						deps.EmailCtrl.RequestVerification,
					)
					jsonProtected.POST(
						"/auth/me/email/verify",
						middleware.RateLimit(deps.Cache, "email_verify", 15, 15*time.Minute, middleware.KeyByUserOrIP),
						deps.EmailCtrl.VerifyCode,
					)
					jsonProtected.DELETE("/auth/me/email", deps.EmailCtrl.Remove)
				}
				jsonProtected.GET("/settings/options", deps.AuthCtrl.SettingsOptions)

				jsonProtected.GET("/transactions", deps.TxCtrl.List)
				jsonProtected.GET(
					"/transactions/analytics",
					middleware.RateLimit(deps.Cache, "transactions_analytics", 60, time.Minute, middleware.KeyByUserOrIP),
					deps.TxCtrl.Analytics,
				)
				jsonProtected.GET("/transactions/trends", deps.TxCtrl.Trends)
				jsonProtected.GET(
					"/transactions/search",
					middleware.RateLimit(deps.Cache, "transactions_search", 60, time.Minute, middleware.KeyByUserOrIP),
					deps.TxCtrl.Search,
				)
				jsonProtected.POST("/transactions", deps.TxCtrl.Create)
				jsonProtected.POST(
					"/transactions/bulk-recategorize",
					middleware.RateLimit(deps.Cache, "transactions_bulk_recategorize", 20, time.Minute, middleware.KeyByUserOrIP),
					deps.TxCtrl.BulkRecategorize,
				)
				jsonProtected.POST(
					"/transactions/bulk-recategorize/undo",
					middleware.RateLimit(deps.Cache, "transactions_undo_recategorize", 20, time.Minute, middleware.KeyByUserOrIP),
					deps.TxCtrl.UndoRecategorize,
				)
				jsonProtected.POST(
					"/transactions/bulk-delete",
					middleware.RateLimit(deps.Cache, "transactions_bulk_delete", 20, time.Minute, middleware.KeyByUserOrIP),
					deps.TxCtrl.BulkDelete,
				)
				if deps.ReviewCtrl != nil {
					reviewLimit := middleware.RateLimit(deps.Cache, "transactions_review", 60, time.Minute, middleware.KeyByUserOrIP)
					jsonProtected.GET("/transactions/review", deps.ReviewCtrl.List)
					jsonProtected.POST("/transactions/review", reviewLimit, deps.ReviewCtrl.Apply)
					jsonProtected.POST("/transactions/review/undo", reviewLimit, deps.ReviewCtrl.Undo)
				}
				if deps.TxTrashCtrl != nil {
					trashLimit := middleware.RateLimit(deps.Cache, "transactions_trash", 60, time.Minute, middleware.KeyByUserOrIP)
					jsonProtected.GET("/transactions/trash", deps.TxTrashCtrl.List)
					jsonProtected.DELETE("/transactions/trash", trashLimit, deps.TxTrashCtrl.Empty)
					jsonProtected.POST("/transactions/trash/restore", trashLimit, deps.TxTrashCtrl.Restore)
					jsonProtected.DELETE("/transactions/trash/:id", trashLimit, deps.TxTrashCtrl.DeleteForever)
				}
				jsonProtected.GET("/transactions/:id", deps.TxCtrl.Show)
				jsonProtected.PUT("/transactions/:id", deps.TxCtrl.Update)
				jsonProtected.DELETE("/transactions/:id", deps.TxCtrl.Delete)

				if deps.PhotoCtrl != nil {
					jsonProtected.GET("/transactions/:id/photos", deps.PhotoCtrl.List)
					jsonProtected.GET("/photos/:id", deps.PhotoCtrl.Image)
					jsonProtected.DELETE("/photos/:id", deps.PhotoCtrl.Delete)
				}

				jsonProtected.GET("/categories", deps.CatCtrl.List)
				jsonProtected.POST("/categories", deps.CatCtrl.Create)
				jsonProtected.DELETE("/categories/:id", deps.CatCtrl.Delete)

				if deps.MerchantRuleCtrl != nil {
					jsonProtected.GET("/merchant-rules", deps.MerchantRuleCtrl.List)
					jsonProtected.PUT("/merchant-rules", deps.MerchantRuleCtrl.Upsert)
					jsonProtected.DELETE("/merchant-rules/:id", deps.MerchantRuleCtrl.Delete)
				}

				jsonProtected.POST(
					"/export",
					middleware.RateLimit(deps.Cache, "export", 3, 15*time.Minute, middleware.KeyByUserOrIP),
					// Protects the mailbox the exports are sent from.
					middleware.RateLimit(deps.Cache, "export_daily", 10, 24*time.Hour, middleware.KeyByUserOrIP),
					deps.ExportCtrl.Export,
				)
				jsonProtected.GET(
					"/export/download",
					middleware.RateLimit(deps.Cache, "export_download", 15, time.Minute, middleware.KeyByUserOrIP),
					deps.ExportCtrl.Download,
				)

				if deps.BudgetCtrl != nil {
					jsonProtected.GET("/budgets", deps.BudgetCtrl.GetStatus)
					jsonProtected.PUT("/budgets", deps.BudgetCtrl.Upsert)
					jsonProtected.DELETE("/budgets/:id", deps.BudgetCtrl.Delete)
				}
				if deps.RecurringCtrl != nil {
					jsonProtected.GET("/recurring", deps.RecurringCtrl.List)
					jsonProtected.POST("/recurring", deps.RecurringCtrl.Create)
					jsonProtected.PATCH("/recurring/:id", deps.RecurringCtrl.Toggle)
					jsonProtected.DELETE("/recurring/:id", deps.RecurringCtrl.Delete)
				}
				if deps.InvoiceCtrl != nil {
					jsonProtected.GET("/invoices", deps.InvoiceCtrl.List)
					jsonProtected.GET("/invoices/draws", deps.InvoiceCtrl.GetDraw)
					jsonProtected.POST(
						"/invoices/check",
						middleware.RateLimit(deps.Cache, "invoices_check", 30, time.Minute, middleware.KeyByUserOrIP),
						deps.InvoiceCtrl.CheckLottery,
					)
				}
				if deps.NoteCtrl != nil {
					jsonProtected.GET("/notes", deps.NoteCtrl.List)
					jsonProtected.POST("/notes", deps.NoteCtrl.Create)
					jsonProtected.GET("/notes/:id", deps.NoteCtrl.Get)
					// "/notes/trash" (static) and "/notes/:id" (param) share DELETE; gin
					// matches the static segment first, so both routes work.
					jsonProtected.DELETE("/notes/trash", deps.NoteCtrl.EmptyTrash)
					jsonProtected.PUT("/notes/:id", deps.NoteCtrl.Update)
					jsonProtected.POST("/notes/:id/archive", deps.NoteCtrl.Archive)
					jsonProtected.POST("/notes/:id/unarchive", deps.NoteCtrl.Unarchive)
					jsonProtected.DELETE("/notes/:id", deps.NoteCtrl.Delete)
					jsonProtected.POST("/notes/:id/restore", deps.NoteCtrl.Restore)
					jsonProtected.DELETE("/notes/:id/permanent", deps.NoteCtrl.DeletePermanent)
				}
				if deps.DebtCtrl != nil {
					jsonProtected.GET("/debts", deps.DebtCtrl.List)
					jsonProtected.POST("/debts", deps.DebtCtrl.Create)
					jsonProtected.POST("/debts/split", deps.DebtCtrl.SplitBill)
					jsonProtected.DELETE("/debts/split/:id", deps.DebtCtrl.UndoSplit)
					jsonProtected.POST("/debts/split/lookup", deps.DebtCtrl.SplitDebts)
					jsonProtected.POST("/transactions/:id/split", deps.DebtCtrl.SplitTransaction)
					jsonProtected.DELETE("/transactions/:id/split", deps.DebtCtrl.MergeTransaction)
					jsonProtected.GET("/debts/:id", deps.DebtCtrl.Get)
					jsonProtected.PUT("/debts/:id", deps.DebtCtrl.Update)
					jsonProtected.POST("/debts/:id/payments", deps.DebtCtrl.RecordPayment)
					jsonProtected.DELETE("/debts/:id/payments/:paymentId", deps.DebtCtrl.UndoPayment)
					jsonProtected.POST("/debts/:id/write-off", deps.DebtCtrl.WriteOff)
					jsonProtected.DELETE("/debts/:id", deps.DebtCtrl.Delete)
				}
				if deps.APITokenCtrl != nil {
					jsonProtected.GET("/tokens", deps.APITokenCtrl.List)
					jsonProtected.POST(
						"/tokens",
						middleware.RateLimit(deps.Cache, "tokens_create", 10, 15*time.Minute, middleware.KeyByUserOrIP),
						deps.APITokenCtrl.Create,
					)
					jsonProtected.DELETE("/tokens/:id", deps.APITokenCtrl.Revoke)
				}
				if deps.OAuthCtrl != nil {
					connectLimit := middleware.RateLimit(deps.Cache, "oauth_connect", 60, 15*time.Minute, middleware.KeyByUserOrIP)
					jsonProtected.POST("/oauth/preview", connectLimit, deps.OAuthCtrl.Preview)
					jsonProtected.POST("/oauth/decision", connectLimit, deps.OAuthCtrl.Decide)
				}
				if deps.LedgerCtrl != nil {
					jsonProtected.GET("/ledgers", deps.LedgerCtrl.List)
					jsonProtected.POST("/ledgers", deps.LedgerCtrl.Create)
					jsonProtected.PUT("/ledgers/:id", deps.LedgerCtrl.Update)
					jsonProtected.POST("/ledgers/:id/activate", deps.LedgerCtrl.Activate)
					jsonProtected.POST("/ledgers/:id/line-default", deps.LedgerCtrl.SetLineDefault)
				}
			}

			protected.POST(
				"/transactions/scan-receipt",
				middleware.MaxBodyBytes(maxReceiptUploadBodyBytes),
				middleware.RateLimit(deps.Cache, "transactions_scan_receipt", 10, time.Minute, middleware.KeyByUserOrIP),
				deps.TxCtrl.ScanReceipt,
			)

			if deps.PhotoCtrl != nil {
				protected.POST(
					"/transactions/:id/photos",
					middleware.MaxBodyBytes(maxReceiptUploadBodyBytes),
					middleware.RateLimit(deps.Cache, "transactions_photos", 30, time.Minute, middleware.KeyByUserOrIP),
					deps.PhotoCtrl.Add,
				)
			}

			if deps.InvoiceCtrl != nil {
				protected.POST(
					"/invoices/import-csv",
					middleware.MaxBodyBytes(maxUploadBodyBytes),
					middleware.RateLimit(deps.Cache, "invoices_import_csv", 5, time.Minute, middleware.KeyByUserOrIP),
					deps.InvoiceCtrl.ImportCSV,
				)
			}
		}
	}

	r.NoRoute(serveSPA(cfg.StaticDir))
	return r
}

func healthHandler(db *gorm.DB, cache *database.Cache, searchSvc *service.SearchService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		pgStatus := "down"
		pgOK := false
		if db != nil {
			if sqlDB, err := db.DB(); err == nil && sqlDB.PingContext(ctx) == nil {
				pgStatus = "up"
				pgOK = true
			}
		}

		redisStatus := "disabled"
		if cache != nil && cache.Client != nil {
			if err := cache.Client.Ping(ctx).Err(); err == nil {
				redisStatus = "up"
			} else {
				redisStatus = "down"
			}
		}

		meiliStatus := "disabled"
		if searchSvc != nil && searchSvc.Enabled() {
			if err := searchSvc.Ping(ctx); err == nil {
				meiliStatus = "up"
			} else {
				meiliStatus = "down"
			}
		}

		if !pgOK {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":      "unhealthy",
				"postgres":    pgStatus,
				"redis":       redisStatus,
				"meilisearch": meiliStatus,
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"status":      "ok",
			"postgres":    pgStatus,
			"redis":       redisStatus,
			"meilisearch": meiliStatus,
		})
	}
}
