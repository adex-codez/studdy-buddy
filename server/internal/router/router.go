package router

import (
	"github.com/gin-gonic/gin"

	authhandler "backend/internal/auth/handler"
	authservice "backend/internal/auth/service"
	bookhandler "backend/internal/book/handler"
	bookservice "backend/internal/book/service"
	"backend/internal/config"
	healthhandler "backend/internal/health/handler"
	"backend/internal/health/repository"
	"backend/internal/health/service"
	"backend/internal/middleware"
)

type Deps struct {
	Health repository.HealthRepository
	Auth   *authservice.Service
	Books  *bookservice.Service
}

func New(deps Deps, cfg config.Config) (*gin.Engine, error) {
	gin.SetMode(cfg.Server.Mode)

	engine := gin.New()
	if err := engine.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	// RequestID runs outermost so the recovery and request loggers can read the
	// correlation ID assigned to the request they are handling.
	engine.Use(middleware.RequestID(), middleware.Recovery(), middleware.Logger())

	healthService := service.NewHealthService(deps.Health)
	h := healthhandler.NewHealthHandler(healthService)
	engine.GET("/health", h.Live)
	engine.GET("/ready", h.Ready)

	if deps.Auth != nil {
		api := engine.Group("/api")

		authHandler := authhandler.New(deps.Auth, authhandler.Config{
			WebAppURL:  cfg.Auth.WebAppURL,
			Secure:     cfg.Auth.CookieSecure,
			SessionTTL: cfg.Auth.SessionTTL,
		})
		authHandler.Register(api)

		if deps.Books != nil {
			bookhandler.New(deps.Books, bookhandler.Config{}).Register(api, authHandler.RequireUser)
		}
	}

	return engine, nil
}
