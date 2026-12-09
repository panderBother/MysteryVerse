package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/logging"
	"github.com/mysteryverse/mysteryverse/backend/internal/seed"
)

func main() {
	if err := run(); err != nil {
		slog.Error("database seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(config.ServiceSeeder)
	if err != nil {
		return err
	}
	logger := logging.New(cfg.LogLevel, os.Stdout)
	ctx := context.Background()

	db, err := database.Open(ctx, cfg.MySQL)
	if err != nil {
		return err
	}
	defer func() {
		_ = db.Close()
	}()

	if err := seed.ValidateSpecIDs(); err != nil {
		return err
	}
	result, err := seed.New(db).Run(ctx)
	if err != nil {
		return err
	}

	logger.Info(
		"demo seed completed",
		"script_id", result.ScriptID,
		"script_version_id", result.ScriptVersionID,
		"public_slug", result.PublicSlug,
		"already_present", result.AlreadyPresent,
		"database", cfg.MySQL.Database,
	)
	return nil
}
