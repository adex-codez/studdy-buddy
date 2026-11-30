package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"backend/internal/config"
	"backend/internal/database"
	"backend/internal/health/repository"
	"backend/internal/logging"
	"backend/internal/router"
	"backend/internal/server"
)

func main() {
	_ = config.LoadDotEnv()

	logger, err := logging.New(logging.ConfigFromEnv())
	if err != nil {
		// The configured logger is unusable, so report through a bootstrap one.
		slog.New(slog.NewJSONHandler(os.Stdout, nil)).Error("invalid log configuration", "error", err)
		os.Exit(1)
	}
	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if cfg.Server.StartupTimeout <= 0 {
		cfg.Server.StartupTimeout = config.DefaultStartupTimeout
	}
	if cfg.Server.ShutdownTimeout <= 0 {
		cfg.Server.ShutdownTimeout = config.DefaultShutdownTimeout
	}

	startupCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.StartupTimeout)
	defer cancel()
	db, err := database.NewPostgres(startupCtx, cfg.Database)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.Close()
	slog.Info("connected to database")

	healthRepository := repository.NewHealthRepository(db)
	routes, err := router.New(healthRepository, cfg.Server)
	if err != nil {
		return fmt.Errorf("create router: %w", err)
	}
	httpServer := server.New(cfg.Server.Address(), routes, cfg.Server.ShutdownTimeout)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	slog.Info("starting server", "addr", cfg.Server.Address(), "mode", cfg.Server.Mode)
	if err := httpServer.Run(ctx); err != nil {
		return fmt.Errorf("run server: %w", err)
	}
	return nil
}
