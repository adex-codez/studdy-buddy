package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"backend/internal/health/service"
	"backend/internal/requestid"
	"backend/internal/response"
)

type healthService interface {
	Live() service.HealthStatus
	Ready(context.Context) (service.HealthStatus, error)
}

type HealthHandler struct {
	service healthService
}

func NewHealthHandler(svc healthService) *HealthHandler {
	return &HealthHandler{service: svc}
}

func (h *HealthHandler) Live(c *gin.Context) {
	response.Success(c, h.service.Live())
}

func (h *HealthHandler) Ready(c *gin.Context) {
	ctx := c.Request.Context()

	status, err := h.service.Ready(ctx)
	if err != nil {
		// The client only sees the generic failure message, so record the cause here.
		slog.ErrorContext(ctx, "readiness check failed",
			"request_id", requestid.FromContext(ctx),
			"error", err,
		)

		response.FailCode(c, response.CodeServiceUnavailable)
		return
	}

	response.Success(c, status)
}
