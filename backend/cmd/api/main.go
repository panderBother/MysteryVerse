package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	ai "github.com/mysteryverse/mysteryverse/backend/internal/ai"
	aiclient "github.com/mysteryverse/mysteryverse/backend/internal/ai/client"
	"github.com/mysteryverse/mysteryverse/backend/internal/ai/progress"
	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/history"
	"github.com/mysteryverse/mysteryverse/backend/internal/identity"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/health"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/httpserver"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/logging"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/realtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/rematch"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/script"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/pkg/version"
)

func main() {
	cfg, err := config.Load(config.ServiceAPI)
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := logging.New(cfg.LogLevel, os.Stdout)
	logger.Info("service configured", "service", cfg.ServiceName, "environment", cfg.Environment)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.MySQL)
	if err != nil {
		logger.Error("connect database", "error", err)
		os.Exit(1)
	}
	defer func() {
		_ = db.Close()
	}()

	repository := storage.NewMySQLRepository(db)
	limiter := ratelimit.NewInMemory()
	identityService, err := identity.NewService(repository, cfg.Auth, limiter)
	if err != nil {
		logger.Error("initialize identity service", "error", err)
		os.Exit(1)
	}
	identityHandler := identity.NewHandler(identityService)
	roomService := room.NewService(repository, cfg.Auth, limiter)
	roomHandler := room.NewHandler(roomService)
	scriptService := script.NewService(repository)
	scriptHandler := script.NewHandler(scriptService)
	cipher, err := secret.NewCipher(cfg.Secrets.Key, cfg.Secrets.KeyID)
	if err != nil {
		logger.Error("initialize secret service", "error", err)
		os.Exit(1)
	}
	gameRuntime := gameruntime.NewService(
		repository,
		room.NewStartCoordinator(),
		cipher,
	)
	redisClient, redisErr := platformredis.Open(ctx, cfg.Redis)
	var redisFanout *realtime.RedisFanout
	if redisErr == nil {
		defer func() { _ = redisClient.Close() }()
		redisFanout = realtime.NewRedisFanout(redisClient)
		roomFanout := realtime.NewRoomFanoutAdapter(redisFanout)
		gameRuntime.SetRealtimePublisher(redisFanout)
		gameRuntime.SetRoomEventPublisher(roomFanout)
		roomService.SetFanoutPublisher(roomFanout)
		identityService.SetSessionRevocationPublisher(redisFanout)
		logger.Info("realtime redis fanout enabled")
	} else {
		logger.Warn("realtime redis unavailable; outbox will compensate", "error", redisErr)
	}

	gameHandler := gameruntime.NewHandler(
		gameRuntime,
		gameruntime.WithGameSnapshots(realtime.NewGameSnapshotProvider(gameRuntime)),
	)

	var aiService *ai.Service
	var aiHandler *ai.Handler
	if cfg.AI.Enabled() && redisFanout != nil {
		aiClient, clientErr := aiclient.New(aiclient.Config{
			BaseURL:      cfg.AI.BaseURL,
			ServiceID:    cfg.AI.ServiceID,
			ServiceToken: cfg.AI.ServiceToken,
			Timeout:      cfg.AI.Timeout,
		})
		if clientErr != nil {
			logger.Warn("AI client unavailable", "error", clientErr)
		} else {
			progressBridge := progress.New(aiClient, redisFanout)
			aiService = ai.New(ai.NewGameProjectionAdapter(gameRuntime), progressBridge, repository)
			if loadErr := aiService.LoadActiveRuns(ctx); loadErr != nil {
				logger.Warn("AI active run load failed", "error", loadErr)
			}
			aiHandler = ai.NewHandler(aiService)
			logger.Info("AI agent run chain enabled")
		}
	}

	rematchService := rematch.New(repository, roomService)
	rematchHandler := rematch.NewHandler(rematchService)
	historyService := history.New(repository, cipher)
	historyHandler := history.NewHandler(historyService)

	healthService := health.New(cfg.ServiceName, version.ServiceVersion).
		WithReadinessCheck("mysql", db.Ping)
	root := httpserver.NewRootHandler(logger, healthService)
	identityHandler.RegisterRoutes(root)
	roomHandler.RegisterRoutes(root, identityHandler)
	gameHandler.RegisterRoutes(root, identityHandler)
	if aiHandler != nil {
		aiHandler.RegisterRoutes(root, identityHandler)
	}
	rematchHandler.RegisterRoutes(root, identityHandler)

	realtimeTicketSvc := realtime.NewTicketService(
		roomService,
		gameRuntime,
		realtime.NewMySQLGameRoomSource(repository),
		realtime.NewTicketStore(redisClient),
		limiter,
		cfg.RealtimeWSURL,
	)
	if aiService != nil {
		realtimeTicketSvc = realtimeTicketSvc.WithAIAuthorizer(aiService)
	}
	realtimeTicketHandler := realtime.NewTicketHandler(realtimeTicketSvc)
	realtimeTicketHandler.RegisterRoutes(root, identityHandler)

	historyHandler.RegisterRoutes(root, identityHandler)
	scriptHandler.RegisterRoutes(root, identityHandler)

	server := httpserver.NewWithHandler(cfg.HTTPAddr, logger, cfg.ShutdownTimeout, root)

	if err := server.Run(ctx); err != nil {
		logger.Error("run API service", "error", err)
		os.Exit(1)
	}
}
