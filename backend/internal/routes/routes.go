package routes

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/database"
	"github.com/atRestaurant/line-money-manager/backend/internal/controller"
	"github.com/atRestaurant/line-money-manager/backend/internal/metrics"
	"github.com/atRestaurant/line-money-manager/backend/internal/middleware"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func NewRouter(
	cfg *config.Config,
	db *gorm.DB,
	cache *database.Cache,
	authCtrl *controller.AuthController,
	txCtrl *controller.TransactionController,
	catCtrl *controller.CategoryController,
	exportCtrl *controller.ExportController,
	webhookCtrl *controller.WebhookController,
	searchSvc *service.SearchService,
) *gin.Engine {
	r := gin.New()
	var proxies []string
	if len(cfg.TrustedProxies) > 0 {
		proxies = cfg.TrustedProxies
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		slog.Warn("invalid trusted proxies config", "error", err)
	}
	r.Use(middleware.RequestLogger(), gin.Recovery(), middleware.SecurityHeaders())
	r.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORSAllowedOrigins,
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Origin", "Content-Type", "Authorization"},
	}))

	r.GET("/health", healthHandler(db, cache, searchSvc))
	r.GET("/metrics", metrics.Handler(db, cfg.MetricsToken))
	r.POST("/webhook", webhookCtrl.Handle)

	v1 := r.Group("/api/v1")
	{
		v1.GET("/config", authCtrl.GetConfig)
		v1.POST("/auth/liff", middleware.RateLimit(cache, "auth_liff", 20, time.Minute, middleware.KeyByIP), authCtrl.LiffLogin)

		protected := v1.Group("", middleware.JWTAuth(cfg.JWTSecret))
		{
			protected.GET("/auth/me", authCtrl.Me)
			protected.PUT("/auth/me", authCtrl.UpdatePreferences)
			protected.GET("/settings/options", authCtrl.SettingsOptions)

			protected.GET("/transactions", txCtrl.List)
			protected.GET("/transactions/analytics", txCtrl.Analytics)
			protected.GET("/transactions/trends", txCtrl.Trends)
			protected.GET("/transactions/search", txCtrl.Search)
			protected.POST("/transactions", txCtrl.Create)
			protected.GET("/transactions/:id", txCtrl.Show)
			protected.PUT("/transactions/:id", txCtrl.Update)
			protected.DELETE("/transactions/:id", txCtrl.Delete)

			protected.GET("/categories", catCtrl.List)
			protected.POST("/categories", catCtrl.Create)
			protected.DELETE("/categories/:id", catCtrl.Delete)
			protected.POST("/export", middleware.RateLimit(cache, "export", 5, 10*time.Minute, middleware.KeyByUserOrIP), exportCtrl.Export)
			protected.GET("/export/download", middleware.RateLimit(cache, "export_download", 15, time.Minute, middleware.KeyByUserOrIP), exportCtrl.Download)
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

func serveSPA(staticDir string) gin.HandlerFunc {
	absRoot, err := filepath.Abs(staticDir)
	if err != nil {
		absRoot = filepath.Clean(staticDir)
	}

	return func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") ||
			reqPath == "/webhook" || strings.HasPrefix(reqPath, "/webhook/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		cleaned := filepath.Clean("/" + reqPath)
		relPath := strings.TrimPrefix(cleaned, "/")
		target := filepath.Join(absRoot, relPath)

		rel, err := filepath.Rel(absRoot, target)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			c.File(target)
			return
		}

		indexPath := filepath.Join(absRoot, "index.html")
		if info, err := os.Stat(indexPath); err == nil && !info.IsDir() {
			c.File(indexPath)
			return
		}

		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	}
}
