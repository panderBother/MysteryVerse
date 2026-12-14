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

	gameruntime "github.com/mysteryverse/mysteryverse/backend/internal/game/runtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/config"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/health"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/httpserver"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/logging"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/ratelimit"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/redis"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/secret"
	"github.com/mysteryverse/mysteryverse/backend/internal/realtime"
	"github.com/mysteryverse/mysteryverse/backend/internal/room"
	"github.com/mysteryverse/mysteryverse/backend/internal/storage"
	"github.com/mysteryverse/mysteryverse/backend/pkg/version"
)

func main() {
	cfg, err := config.Load(config.ServiceRealtimeRuntime)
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
	defer func() { _ = db.Close() }()

	redisClient, err := redis.Open(ctx, cfg.Redis)
	if err != nil {
		logger.Error("connect redis", "error", err)
		os.Exit(1)
	}
	defer func() { _ = redisClient.Close() }()

	cipher, err := secret.NewCipher(cfg.Secrets.Key, cfg.Secrets.KeyID)
	if err != nil {
		logger.Error("initialize secret service", "error", err)
		os.Exit(1)
	}

	limiter := ratelimit.NewInMemory()
	roomService := room.NewService(storage.NewMySQLRepository(db), cfg.Auth, limiter)
	gameRuntime := gameruntime.NewService(
		storage.NewMySQLRepository(db),
		room.NewStartCoordinator(),
		cipher,
	)
	snapshots := realtime.NewGameSnapshotProvider(gameRuntime)
	roomSnapshots := realtime.NewRoomSnapshotProvider(roomService)
	registry := realtime.NewConnectionRegistry()
	pushBridge := realtime.NewPushBridge(redisClient, registry)
	websocketServer := realtime.NewWebSocketServer(
		realtime.NewTicketStore(redisClient),
		snapshots,
		roomSnapshots,
		registry,
		pushBridge,
		cfg.Auth.AllowedOrigins,
		logger,
	)
	websocketServer.SetRoomPresence(realtime.NewRoomPresence(redisClient))
	go func() {
		logger.Info("realtime push bridge starting")
		pushBridge.Run(ctx)
		logger.Info("realtime push bridge stopped")
	}()
	defer func() { _ = pushBridge.Close() }()

	healthService := health.New(cfg.ServiceName, version.ServiceVersion).
		WithReadinessCheck("mysql", db.Ping).
		WithReadinessCheck("redis", redisClient.Ping)
	root := httpserver.NewRootHandler(logger, healthService)
	root.Handle("/ws/v1", websocketServer)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    http.DefaultMaxHeaderBytes,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("realtime websocket server starting", "addr", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		logger.Info("realtime websocket server stopping")
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("stop realtime websocket server", "error", err)
			os.Exit(1)
		}
	case err, ok := <-errCh:
		if ok && err != nil {
			logger.Error("run realtime websocket server", "error", err)
			os.Exit(1)
		}
	}
}
