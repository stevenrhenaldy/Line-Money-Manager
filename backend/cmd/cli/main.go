package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/database"
	"github.com/atRestaurant/line-money-manager/backend/database/seeders"
	"github.com/atRestaurant/line-money-manager/backend/internal/logger"
	"github.com/atRestaurant/line-money-manager/backend/internal/model"
	"github.com/atRestaurant/line-money-manager/backend/internal/repository"
	"github.com/atRestaurant/line-money-manager/backend/internal/service"
	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cfg := config.Load()
	logger.Init(cfg.AppEnv)

	switch os.Args[1] {
	case "migrate":
		sub := "up"
		if len(os.Args) >= 3 {
			sub = os.Args[2]
		}
		runMigrate(cfg, sub)
	case "seed":
		runSeed(cfg)
	case "richmenu:sync":
		runRichMenuSync(cfg)
	case "search:reindex":
		runSearchReindex(cfg)
	case "invoices:sync":
		runInvoicesSync(cfg)
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: cli <command>")
	fmt.Fprintln(os.Stderr, "Commands:")
	fmt.Fprintln(os.Stderr, "  migrate [up|status]  Apply pending SQL migrations (default: up) or show status")
	fmt.Fprintln(os.Stderr, "  seed                 Seed reference data (languages, currencies, categories)")
	fmt.Fprintln(os.Stderr, "  richmenu:sync        Create LINE Rich Menu and upload assets/richmenu/Menu V2.png")
	fmt.Fprintln(os.Stderr, "  search:reindex       Backfill all completed transactions into Meilisearch")
	fmt.Fprintln(os.Stderr, "  invoices:sync        Fetch and upsert Taiwan e-invoice winning numbers from MOF RSS")
}

func runMigrate(cfg *config.Config, sub string) {
	if sub != "up" && sub != "status" {
		printUsage()
		os.Exit(1)
	}

	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	ctx := context.Background()
	switch sub {
	case "up":
		applied, err := database.MigrateUp(ctx, db)
		if err != nil {
			slog.Error("migration failed", "error", err)
			os.Exit(1)
		}
		if len(applied) == 0 {
			fmt.Println("No pending migrations.")
			return
		}
		for _, version := range applied {
			fmt.Printf("Applied migration: %s\n", version)
		}
	case "status":
		statuses, err := database.MigrateStatus(ctx, db)
		if err != nil {
			slog.Error("migration status failed", "error", err)
			os.Exit(1)
		}
		for _, status := range statuses {
			if status.Applied && status.AppliedAt != nil {
				fmt.Printf("%s [APPLIED %s]\n", status.Version, status.AppliedAt.UTC().Format(time.RFC3339))
			} else {
				fmt.Printf("%s [PENDING]\n", status.Version)
			}
		}
	}
}

func runSeed(cfg *config.Config) {
	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	if err := seeders.SeedAll(db); err != nil {
		slog.Error("seed failed", "error", err)
		os.Exit(1)
	}
	fmt.Println("Database seeded successfully.")
}

func runRichMenuSync(cfg *config.Config) {
	if cfg.LineChannelAccessToken == "" {
		slog.Error("LINE_CHANNEL_ACCESS_TOKEN is required")
		os.Exit(1)
	}
	if cfg.LineLiffURL == "" {
		slog.Error("LINE_LIFF_URL is required")
		os.Exit(1)
	}

	api, err := messaging_api.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		slog.Error("init messaging api failed", "error", err)
		os.Exit(1)
	}
	blobAPI, err := messaging_api.NewMessagingApiBlobAPI(cfg.LineChannelAccessToken)
	if err != nil {
		slog.Error("init messaging blob api failed", "error", err)
		os.Exit(1)
	}

	req := buildRichMenuV2Request(cfg.LineLiffURL)

	res, err := api.CreateRichMenu(req)
	if err != nil {
		slog.Error("create rich menu failed", "error", err)
		os.Exit(1)
	}

	const imagePath = "assets/richmenu/Menu V2.png"
	imgFile, err := os.Open(imagePath)
	if err != nil {
		slog.Error("open rich menu image failed", "path", imagePath, "error", err)
		os.Exit(1)
	}
	defer imgFile.Close()

	if _, err := blobAPI.SetRichMenuImage(res.RichMenuId, "image/png", imgFile); err != nil {
		slog.Error("upload rich menu image failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("richMenuId: %s\n", res.RichMenuId)
}

func runSearchReindex(cfg *config.Config) {
	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	txRepo := repository.NewTransactionRepository(db)
	searchSvc := service.NewSearchService(cfg, txRepo)
	if !searchSvc.Enabled() {
		slog.Error("MEILI_HOST is required")
		os.Exit(1)
	}

	ctx := context.Background()
	if err := searchSvc.EnsureIndex(ctx); err != nil {
		slog.Error("meilisearch ensure index failed", "error", err)
		os.Exit(1)
	}

	total := 0
	if err := txRepo.FindInBatchesCompleted(ctx, 500, func(batch []model.Transaction) error {
		total += len(batch)
		return searchSvc.IndexBatch(ctx, batch)
	}); err != nil {
		slog.Error("meilisearch reindex failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Indexed %d transactions into Meilisearch.\n", total)
}

func runInvoicesSync(cfg *config.Config) {
	db, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("postgres connection failed", "error", err)
		os.Exit(1)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	repo := repository.NewInvoiceDrawRepository(db)
	syncer := service.NewInvoiceDrawSyncer(repo, "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	count, err := syncer.Sync(ctx)
	if err != nil {
		slog.Error("invoice draw sync failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("Synced %d Taiwan e-invoice draw(s)\n", count)
}


func buildRichMenuV2Request(liffURL string) *messaging_api.RichMenuRequest {
	settingsURL := strings.TrimRight(liffURL, "/") + "/#/settings"
	return &messaging_api.RichMenuRequest{
		Size: &messaging_api.RichMenuSize{
			Width:  2500,
			Height: 625,
		},
		Selected:    true,
		Name:        "Money Manager Menu V2",
		ChatBarText: "Menu",
		Areas: []messaging_api.RichMenuArea{
			{
				Bounds: &messaging_api.RichMenuBounds{X: 0, Y: 0, Width: 625, Height: 625},
				Action: &messaging_api.PostbackAction{
					Label: "Income",
					Data:  `{"action":"income"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 625, Y: 0, Width: 625, Height: 625},
				Action: &messaging_api.PostbackAction{
					Label: "Expense",
					Data:  `{"action":"expense"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 1250, Y: 0, Width: 625, Height: 625},
				Action: &messaging_api.PostbackAction{
					Label: "Report",
					Data:  `{"action":"report"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 1875, Y: 0, Width: 625, Height: 625},
				Action: &messaging_api.UriAction{
					Label: "Settings",
					Uri:   settingsURL,
				},
			},
		},
	}
}
