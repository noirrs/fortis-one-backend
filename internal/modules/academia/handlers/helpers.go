package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// parseID extracts and validates the ":id" path param. Every route in this
// module keys on the application-level UUID, never the Mongo ObjectID.
func parseID(c fiber.Ctx) (uuid.UUID, error) {
	return uuid.Parse(c.Params("id"))
}

// writeServiceError maps an academia service error to the real HTTP status it
// deserves. Unlike the unauthenticated auth flow's ghost() rule, these routes
// sit behind RequireSession — the caller has already proven identity, so
// there's nothing left to hide by collapsing every failure into a 404.
func (h *Handler) writeServiceError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errs.ErrInvalidInput):
		// Authed endpoint: surface the real validation message (names the field)
		// rather than a generic string, so clients get actionable 400s.
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, errs.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not found"})
	case errors.Is(err, errs.ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "conflict"})
	default:
		h.logInternalError(err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}

func (h *Handler) logInternalError(err error) {
	if h.Logger == nil {
		return
	}
	h.Logger.WithField("error", err.Error()).Error(types.MsgAcademiaHandlerFailed)
}
