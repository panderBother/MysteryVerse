package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/outbox"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/lifecycle"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/logging"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	platformredis "github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/realtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
)

func main() {
	cfg, err := config.Load(config.ServiceWorker)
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

	roomService := room.NewService(
		storage.NewMySQLRepository(db),
		cfg.Auth,
		ratelimit.NewInMemory(),
	)
	cipher, err := secret.NewCipher(cfg.Secrets.Key, cfg.Secrets.KeyID)
	if err != nil {
		logger.Error("initialize secret service", "error", err)
		os.Exit(1)
	}
	gameService := gameruntime.NewService(
		storage.NewMySQLRepository(db),
		room.NewStartCoordinator(),
		cipher,
	)
	redisClient, redisErr := platformredis.Open(ctx, cfg.Redis)
	if redisErr == nil {
		defer func() { _ = redisClient.Close() }()
		redisFanout := realtime.NewRedisFanout(redisClient)
		roomFanout := realtime.NewRoomFanoutAdapter(redisFanout)
		gameService.SetRealtimePublisher(redisFanout)
		gameService.SetRoomEventPublisher(roomFanout)
		roomService.SetFanoutPublisher(roomFanout)
		logger.Info("realtime redis outbox worker enabled")
	} else {
		logger.Warn("realtime redis unavailable; outbox remains pending", "error", redisErr)
	}
	var outboxWorker *outbox.Worker
	if redisErr == nil {
		outboxWorker = outbox.NewWorker(
			storage.NewMySQLRepository(db),
			map[string]outbox.Handler{
				"game": outbox.HandlerFunc(gameService.DispatchOutboxEvent),
			},
			outbox.WithLogger(logger),
		)
	}
	worker := lifecycle.Worker{
		Name:     cfg.ServiceName,
		Interval: cfg.WorkerInterval,
		Logger:   logger,
		OnTick: func(ctx context.Context) error {
			if _, err := roomService.ExpireWaitingRooms(ctx); err != nil {
				return err
			}
			if _, err := gameService.ExpireRunningGames(ctx); err != nil {
				return err
			}
			if outboxWorker == nil {
				return nil
			}
			if _, err := outboxWorker.RunOnce(ctx); err != nil {
				return err
			}
			return nil
		},
	}

	if err := worker.Run(ctx); err != nil {
		logger.Error("run worker", "error", err)
		os.Exit(1)
	}
}
