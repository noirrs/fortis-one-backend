// Package handlers exposes the cross-module dashboard HTTP layer (unified
// calendar; derived alerts later), all read-only and behind RequireSession.
package handlers

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/dashboard"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// CalendarSvc is the subset of *dashboard.CalendarService the HTTP layer needs.
type CalendarSvc interface {
	Calendar(ctx context.Context, from, to string) (*dashboard.CalendarResult, error)
}

// AlertSvc is the subset of *dashboard.AlertService the HTTP layer needs.
type AlertSvc interface {
	Build(ctx context.Context) ([]dashboard.Alert, error)
}

var (
	_ CalendarSvc = (*dashboard.CalendarService)(nil)
	_ AlertSvc    = (*dashboard.AlertService)(nil)
)

// Handler holds the dashboard HTTP dependencies.
type Handler struct {
	Calendar CalendarSvc
	Alerts   AlertSvc
	Logger   *logging.Logger
}

func (h *Handler) writeServiceError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errs.ErrInvalidInput):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, errs.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not found"})
	default:
		if h.Logger != nil {
			h.Logger.WithField("error", err.Error()).Error(types.MsgServiceError)
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}
