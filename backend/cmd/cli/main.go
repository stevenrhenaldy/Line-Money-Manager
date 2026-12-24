package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/database/seeders"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/legacyimport"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/logger"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/model"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/photostore"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/repository"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/richmenu"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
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
	case "richmenu:relink":
		runRichMenuRelink(cfg)
	case "search:reindex":
		runSearchReindex(cfg)
	case "invoices:sync":
		runInvoicesSync(cfg)
	case "photos:cleanup":
		runPhotosCleanup(cfg, os.Args[2:])
	case "db:import-legacy":
		runImportLegacy(cfg, os.Args[2:])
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
	fmt.Fprintln(os.Stderr, "  richmenu:sync        Create the light and dark LINE Rich Menus from assets/richmenu/menu-*.png")
	fmt.Fprintln(os.Stderr, "  richmenu:relink      Relink every onboarded user to their chosen LINE Rich Menu")
	fmt.Fprintln(os.Stderr, "  search:reindex       Clear the Meilisearch transactions index and rebuild it from PostgreSQL")
	fmt.Fprintln(os.Stderr, "  photos:cleanup       Remove photo files that no longer have a transaction (--force: even if that is most of them)")
	fmt.Fprintln(os.Stderr, "  db:import-legacy     Copy an old integer-key database into this (empty, migrated) database")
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

	lightID, err := createRichMenu(api, blobAPI, "Money Manager Menu Light", cfg.LineLiffURL, "assets/richmenu/menu-light.png")
	if err != nil {
		slog.Error("create light rich menu failed", "error", err)
		os.Exit(1)
	}
	darkID, err := createRichMenu(api, blobAPI, "Money Manager Menu Dark", cfg.LineLiffURL, "assets/richmenu/menu-dark.png")
	if err != nil {
		slog.Error("create dark rich menu failed", "error", err)
		os.Exit(1)
	}

	fmt.Printf("LINE_RICH_MENU_ID=%s\n", lightID)
	fmt.Printf("LINE_RICH_MENU_DARK_ID=%s\n", darkID)
}

// createRichMenu creates one rich menu and uploads its image, returning the rich menu ID.
func createRichMenu(api *messaging_api.MessagingApiAPI, blobAPI *messaging_api.MessagingApiBlobAPI, name, liffURL, imagePath string) (string, error) {
	imgFile, err := os.Open(imagePath)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", imagePath, err)
	}
	defer imgFile.Close()

	res, err := api.CreateRichMenu(buildRichMenuRequest(name, liffURL))
	if err != nil {
		return "", fmt.Errorf("create rich menu: %w", err)
	}
	if _, err := blobAPI.SetRichMenuImage(res.RichMenuId, "image/png", imgFile); err != nil {
		return "", fmt.Errorf("upload rich menu image: %w", err)
	}
	return res.RichMenuId, nil
}

func runRichMenuRelink(cfg *config.Config) {
	if cfg.LineChannelAccessToken == "" {
		slog.Error("LINE_CHANNEL_ACCESS_TOKEN is required")
		os.Exit(1)
	}
	if cfg.LineRichMenuID == "" {
		slog.Error("LINE_RICH_MENU_ID is required")
		os.Exit(1)
	}

	api, err := messaging_api.NewMessagingApiAPI(cfg.LineChannelAccessToken)
	if err != nil {
		slog.Error("init messaging api failed", "error", err)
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
	userRepo := repository.NewUserRepository(db, nil)
	users, err := userRepo.ListOnboarded(ctx)
	if err != nil {
		slog.Error("list onboarded users failed", "error", err)
		os.Exit(1)
	}

	linker := richmenu.NewLinker(api, userRepo, cfg.LineRichMenuID, cfg.LineRichMenuDarkID)
	linked, failed := 0, 0
	for i := range users {
		if err := linker.Apply(ctx, &users[i], true); err != nil {
			failed++
			slog.Warn("rich menu relink failed", "line_user_id", users[i].LineUserID, "error", err)
			continue
		}
		linked++
	}

	fmt.Printf("Relinked rich menus: %d linked, %d failed (of %d users)\n", linked, failed, len(users))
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
	// Documents written before the UUID migration use integer ids. Clear the index so
	// they are gone, then rebuild every completed transaction from PostgreSQL.
	if err := searchSvc.ResetIndex(ctx); err != nil {
		slog.Error("meilisearch clear index failed", "error", err)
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

// runPhotosCleanup does the server's hourly cleanup by hand, for when it refused to remove most files.
func runPhotosCleanup(cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("photos:cleanup", flag.ExitOnError)
	force := fs.Bool("force", false, "remove the files even when most of them have no record")
	_ = fs.Parse(args)
	if !cfg.PhotosEnabled() {
		slog.Error("PHOTO_DIR is required")
		os.Exit(1)
	}
	store, err := photostore.Open(cfg.PhotoDir)
	if err != nil {
		slog.Error("photo folder cannot be used", "error", err)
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

	photoSvc := service.NewPhotoService(repository.NewPhotoRepository(db), store, nil)
	removed, err := photoSvc.CleanUp(context.Background(), time.Now(), *force)
	if err != nil {
		slog.Error("photo cleanup failed", "removed", removed, "error", err)
		os.Exit(1)
	}
	fmt.Printf("Removed %d photo file(s).\n", removed)
}

// buildRichMenuRequest describes the chat menu: four tap areas over the image's top band
// and a full-width dashboard bar underneath.
func buildRichMenuRequest(name, liffURL string) *messaging_api.RichMenuRequest {
	settingsURL := strings.TrimRight(liffURL, "/") + "/#/settings"
	return &messaging_api.RichMenuRequest{
		Size: &messaging_api.RichMenuSize{
			Width:  2500,
			Height: 920,
		},
		Selected:    true,
		Name:        name,
		ChatBarText: "Menu",
		Areas: []messaging_api.RichMenuArea{
			{
				Bounds: &messaging_api.RichMenuBounds{X: 0, Y: 0, Width: 636, Height: 648},
				Action: &messaging_api.PostbackAction{
					Label: "Income",
					Data:  `{"action":"income"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 636, Y: 0, Width: 614, Height: 648},
				Action: &messaging_api.PostbackAction{
					Label: "Expense",
					Data:  `{"action":"expense"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 1250, Y: 0, Width: 616, Height: 648},
				Action: &messaging_api.PostbackAction{
					Label: "Report",
					Data:  `{"action":"report"}`,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 1866, Y: 0, Width: 634, Height: 648},
				Action: &messaging_api.UriAction{
					Label: "Settings",
					Uri:   settingsURL,
				},
			},
			{
				Bounds: &messaging_api.RichMenuBounds{X: 0, Y: 648, Width: 2500, Height: 272},
				Action: &messaging_api.UriAction{
					Label: "Dashboard",
					Uri:   liffURL,
				},
			},
		},
	}
}

// runImportLegacy copies a legacy integer-key database into the configured (new,
// migrated, empty) database. See docs/UUID_MIGRATION.md.
func runImportLegacy(cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("db:import-legacy", flag.ExitOnError)
	sourceDSN := fs.String("source-dsn", "", "postgres DSN of the legacy database (read only)")
	_ = fs.Parse(args)
	if *sourceDSN == "" {
		fmt.Fprintln(os.Stderr, "db:import-legacy requires --source-dsn")
		os.Exit(1)
	}

	dst, err := database.NewPostgres(cfg)
	if err != nil {
		slog.Error("target postgres connection failed", "error", err)
		os.Exit(1)
	}
	dstSQL, err := dst.DB()
	if err != nil {
		slog.Error("target postgres handle failed", "error", err)
		os.Exit(1)
	}
	defer dstSQL.Close()

	src, err := gorm.Open(postgres.Open(*sourceDSN), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		slog.Error("source postgres connection failed", "error", err)
		os.Exit(1)
	}
	srcSQL, err := src.DB()
	if err != nil {
		slog.Error("source postgres handle failed", "error", err)
		os.Exit(1)
	}
	defer srcSQL.Close()

	report, err := legacyimport.Run(context.Background(), srcSQL, dstSQL)
	if err != nil {
		slog.Error("import failed, nothing was written to the target", "error", err)
		os.Exit(1)
	}

	fmt.Printf("%-24s %10s %10s %10s\n", "table", "source", "imported", "reused")
	for _, t := range report.Tables {
		fmt.Printf("%-24s %10d %10d %10d\n", t.Table, t.Source, t.Imported, t.Matched)
	}
	fmt.Println("Import committed. Rebuild the search index next: cli search:reindex")
}
