package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
)

type createInjuryRequest struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	StartedAt string `json:"startedAt"`
	Notes     string `json:"notes"`
}

// CreateInjury handles POST /injuries.
func (h *Handler) CreateInjury(c fiber.Ctx) error {
	var req createInjuryRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	i := &models.Injury{Name: req.Name, Status: req.Status, StartedAt: req.StartedAt, Notes: req.Notes}
	if err := h.Injuries.Create(c.Context(), i); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(i)
}

// ListInjuries handles GET /injuries?status=.
func (h *Handler) ListInjuries(c fiber.Ctx) error {
	items, err := h.Injuries.List(c.Context(), c.Query("status"))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetInjury handles GET /injuries/:id.
func (h *Handler) GetInjury(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	i, err := h.Injuries.Get(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(i)
}

type updateInjuryRequest struct {
	Name      *string `json:"name,omitempty"`
	Status    *string `json:"status,omitempty"`
	StartedAt *string `json:"startedAt,omitempty"`
	Notes     *string `json:"notes,omitempty"`
}

// UpdateInjury handles PATCH /injuries/:id.
func (h *Handler) UpdateInjury(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateInjuryRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	i, err := h.Injuries.Update(c.Context(), id, athletic.UpdateInjuryReq{
		Name: req.Name, Status: req.Status, StartedAt: req.StartedAt, Notes: req.Notes,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(i)
}

// DeleteInjury handles DELETE /injuries/:id.
func (h *Handler) DeleteInjury(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Injuries.Delete(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

type injuryUpdateRequest struct {
	Date string `json:"date"`
	Note string `json:"note"`
}

// AppendInjuryUpdate handles PATCH /injuries/:id/update.
func (h *Handler) AppendInjuryUpdate(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req injuryUpdateRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	if err := h.Injuries.AppendUpdate(c.Context(), id, models.InjuryUpdate{Date: req.Date, Note: req.Note}); err != nil {
		return h.writeServiceError(c, err)
	}
	i, err := h.Injuries.Get(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(i)
}
