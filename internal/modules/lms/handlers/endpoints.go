package handlers

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/core/canvas"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// GetDiscovery lists the operator's Canvas courses split into approved vs.
// candidates. GET /api/v1/lms/discovery
func (h *Handler) GetDiscovery(c fiber.Ctx) error {
	if !h.requesterIsAdmin(c) {
		return nil
	}
	d, err := h.Discovery.Discover(c.Context())
	if err != nil {
		return h.upstreamError(c, err)
	}
	return c.JSON(d)
}

// ApproveCourse allowlists a Canvas course and runs its first sync.
// POST /api/v1/lms/courses  body {canvasCourseId}
func (h *Handler) ApproveCourse(c fiber.Ctx) error {
	if !h.requesterIsAdmin(c) {
		return nil
	}
	var body struct {
		CanvasCourseID int64 `json:"canvasCourseId"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.CanvasCourseID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "canvasCourseId (positive integer) is required"})
	}
	link, err := h.Sync.ApproveCourse(c.Context(), body.CanvasCourseID)
	if err != nil {
		// Approval can partially succeed: the link may exist but the first sync
		// failed (e.g. Canvas hiccup). Report 202 so the operator knows it's
		// tracked and a retry/nightly run will finish it.
		if link != nil {
			return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
				"canvasCourseId": link.CanvasCourseID,
				"fortisCourseId": link.FortisCourseID,
				"warning":        "course approved but initial sync failed; it will retry on the next sync",
				"error":          err.Error(),
			})
		}
		return h.upstreamError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"canvasCourseId": link.CanvasCourseID,
		"fortisCourseId": link.FortisCourseID,
	})
}

// RemoveCourse un-allowlists a course (stops sync; keeps Fortis data).
// DELETE /api/v1/lms/courses/:canvasCourseId
func (h *Handler) RemoveCourse(c fiber.Ctx) error {
	if !h.requesterIsAdmin(c) {
		return nil
	}
	id, err := strconv.ParseInt(c.Params("canvasCourseId"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "canvasCourseId must be a positive integer"})
	}
	if err := h.Sync.RemoveCourse(c.Context(), id); err != nil {
		if errors.Is(err, errs.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "course is not tracked"})
		}
		return h.internal(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// SyncNow triggers an immediate sync of all approved courses (the "sync now"
// button), complementing the nightly job. POST /api/v1/lms/sync
func (h *Handler) SyncNow(c fiber.Ctx) error {
	if !h.requesterIsAdmin(c) {
		return nil
	}
	sum, err := h.Sync.SyncAll(c.Context())
	if err != nil {
		return h.upstreamError(c, err)
	}
	return c.JSON(sum)
}

// GetStatus returns last-sync bookkeeping per approved course (no Canvas call).
// GET /api/v1/lms/status
func (h *Handler) GetStatus(c fiber.Ctx) error {
	if !h.requesterIsAdmin(c) {
		return nil
	}
	approved, err := h.Sync.ListApproved(c.Context())
	if err != nil {
		return h.internal(c, err)
	}
	return c.JSON(fiber.Map{"approved": approved})
}

// upstreamError maps Canvas client errors to caller-facing codes: a bad token
// or generic Canvas failure is 502 (upstream), rate limiting is 503, anything
// else is 500. Never 404 — these are authenticated endpoints.
func (h *Handler) upstreamError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, canvas.ErrUnauthorized):
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "lms token is invalid or expired"})
	case errors.Is(err, canvas.ErrRateLimited):
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "lms is rate limiting; try again shortly"})
	case errors.Is(err, canvas.ErrCanvas):
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "lms upstream error"})
	default:
		return h.internal(c, err)
	}
}

func (h *Handler) internal(c fiber.Ctx, err error) error {
	if h.Logger != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgLMSHandlerFailed)
	}
	return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
}
