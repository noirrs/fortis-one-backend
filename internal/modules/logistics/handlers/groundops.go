package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// parseID extracts and validates the ":id" path param. Every route in this
// module keys on the application-level UUID, never the Mongo ObjectID.
func parseID(c fiber.Ctx) (uuid.UUID, error) {
	return uuid.Parse(c.Params("id"))
}

// writeServiceError maps a GroundOpsService error to the real HTTP status it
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
	h.Logger.WithField("error", err.Error()).Error(types.MsgGroundOpsHandlerFailed)
}

// --- templates ---------------------------------------------------------

// createTemplateRequest carries only the client-controllable fields for a new
// template. Identity fields (uuid, created_at, ...) are never bound from
// client input — models.GroundOpsTemplate.BaseModel is populated by the
// repository's BeforeCreate(), not by the caller.
type createTemplateRequest struct {
	Title      string          `json:"title"`
	Notes      string          `json:"notes"`
	Category   string          `json:"category"`
	Priority   domain.Priority `json:"priority"`
	Recurrence recurrence.Rule `json:"recurrence"`
	Active     bool            `json:"active"`
}

// CreateTemplate handles POST /groundops/templates.
func (h *Handler) CreateTemplate(c fiber.Ctx) error {
	var req createTemplateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	t := &models.GroundOpsTemplate{
		Title:    req.Title,
		Notes:    req.Notes,
		Category: req.Category,
		Priority: req.Priority,
	}
	t.Recurrence = req.Recurrence
	t.Active = req.Active

	if err := h.Service.CreateTemplate(c.Context(), t); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(t)
}

// ListTemplates handles GET /groundops/templates?active=true.
func (h *Handler) ListTemplates(c fiber.Ctx) error {
	activeOnly := c.Query("active") == "true"

	items, err := h.Service.ListTemplates(c.Context(), activeOnly)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetTemplate handles GET /groundops/templates/:id.
func (h *Handler) GetTemplate(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	t, err := h.Service.GetTemplate(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(t)
}

// UpdateTemplate handles PATCH /groundops/templates/:id.
func (h *Handler) UpdateTemplate(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req logistics.UpdateTemplateReq
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	t, err := h.Service.UpdateTemplate(c.Context(), id, req)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(t)
}

// DeleteTemplate handles DELETE /groundops/templates/:id.
func (h *Handler) DeleteTemplate(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	if err := h.Service.DeleteTemplate(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// --- missions ------------------------------------------------------------

// createMissionRequest carries only the client-controllable fields for a new
// one-time mission. TemplateID is never accepted from client input —
// CreateMission always produces a one-time mission (see
// GroundOpsService.CreateMission / MissionRepository.InsertOneTime, which
// forces TemplateID nil regardless of what's set on the struct).
type createMissionRequest struct {
	Title    string          `json:"title"`
	Notes    string          `json:"notes"`
	Category string          `json:"category"`
	Priority domain.Priority `json:"priority"`
	Date     string          `json:"date"`
	Time     *string         `json:"time,omitempty"`
	Status   domain.Status   `json:"status,omitempty"`
}

// CreateMission handles POST /groundops/missions.
func (h *Handler) CreateMission(c fiber.Ctx) error {
	var req createMissionRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	m := &models.GroundOpsMission{
		Title:    req.Title,
		Notes:    req.Notes,
		Category: req.Category,
		Priority: req.Priority,
	}
	m.Date = req.Date
	m.Time = req.Time
	m.Status = req.Status

	if err := h.Service.CreateMission(c.Context(), m); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(m)
}

// ListMissions handles GET /groundops/missions?from=&to=&category=&status=.
func (h *Handler) ListMissions(c fiber.Ctx) error {
	q := logistics.MissionQuery{
		From:     c.Query("from"),
		To:       c.Query("to"),
		Category: c.Query("category"),
		Status:   domain.Status(c.Query("status")),
	}

	items, err := h.Service.ListMissions(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetMission handles GET /groundops/missions/:id.
func (h *Handler) GetMission(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	m, err := h.Service.GetMission(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

// DeleteMission handles DELETE /groundops/missions/:id. One-time or detached
// missions are removed; a still-attached recurring instance is refused with an
// actionable 400 (skip it instead) — see GroundOpsService.DeleteMission.
func (h *Handler) DeleteMission(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	if err := h.Service.DeleteMission(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// patchMissionReqEmpty reports whether req has no fields set. A no-op patch
// must not reach the service: PatchMission unconditionally detaches a mission
// from its template cascade (see GroundOpsService.PatchMission /
// MissionRepository.PatchContent), so an empty body would silently and
// pointlessly detach the mission with nothing to show for it.
func patchMissionReqEmpty(req logistics.PatchMissionReq) bool {
	return req.Title == nil && req.Notes == nil && req.Category == nil &&
		req.Time == nil && req.Priority == nil && req.Date == nil
}

// PatchMission handles PATCH /groundops/missions/:id.
func (h *Handler) PatchMission(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req logistics.PatchMissionReq
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	if patchMissionReqEmpty(req) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	m, err := h.Service.PatchMission(c.Context(), id, req)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

// setMissionStatusRequest is the body for PATCH .../status.
type setMissionStatusRequest struct {
	Status domain.Status `json:"status"`
}

// SetMissionStatus handles PATCH /groundops/missions/:id/status.
func (h *Handler) SetMissionStatus(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}

	var req setMissionStatusRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}

	m, err := h.Service.SetMissionStatus(c.Context(), id, req.Status)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}
