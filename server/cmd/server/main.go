package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"backend/internal/auth"
	"backend/internal/auth/oauth"
	authrepository "backend/internal/auth/repository"
	authservice "backend/internal/auth/service"
	"backend/internal/book/parse"
	bookrepository "backend/internal/book/repository"
	bookservice "backend/internal/book/service"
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

	providers, err := newOAuthProviders(cfg.Auth)
	if err != nil {
		return err
	}

	authService := authservice.New(authservice.Config{
		Store:      authrepository.New(db),
		Hasher:     auth.DefaultPasswordHasher(),
		Providers:  providers,
		SessionTTL: cfg.Auth.SessionTTL,
	})

	parser := parse.New()
	defer func() {
		if err := parser.Close(); err != nil {
			slog.Warn("close book parser", "error", err)
		}
	}()
	bookService := bookservice.New(bookrepository.New(db), parser)

	healthRepository := repository.NewHealthRepository(db)
	routes, err := router.New(router.Deps{Health: healthRepository, Auth: authService, Books: bookService}, cfg)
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

func newOAuthProviders(cfg config.AuthConfig) (map[string]oauth.Provider, error) {
	providers := make(map[string]oauth.Provider, 2)

	if cfg.Google.Enabled() {
		provider, err := oauth.NewGoogle(cfg.PublicAPIURL, cfg.Google.ClientID, cfg.Google.ClientSecret)
		if err != nil {
			return nil, fmt.Errorf("create google provider: %w", err)
		}
		providers["google"] = provider
	}

	if cfg.Apple.Enabled() {
		provider, err := oauth.NewApple(cfg.PublicAPIURL, cfg.Apple.ClientID, cfg.Apple.TeamID, cfg.Apple.KeyID, cfg.Apple.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("create apple provider: %w", err)
		}
		providers["apple"] = provider
	}

	return providers, nil
}
