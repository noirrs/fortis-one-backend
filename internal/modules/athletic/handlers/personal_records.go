package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
)

type createPRRequest struct {
	Name     string                `json:"name"`
	Value    models.StringOrNumber `json:"value"`
	Unit     string                `json:"unit"`
	Date     string                `json:"date"`
	Kind     string                `json:"kind"`
	Featured bool                  `json:"featured"`
}

// CreatePersonalRecord handles POST /personal-records.
func (h *Handler) CreatePersonalRecord(c fiber.Ctx) error {
	var req createPRRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	r := &models.PersonalRecord{Name: req.Name, Value: req.Value, Unit: req.Unit, Date: req.Date, Kind: req.Kind, Featured: req.Featured}
	if err := h.PRs.Create(c.Context(), r); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(r)
}

// ListPersonalRecords handles GET /personal-records?kind=.
func (h *Handler) ListPersonalRecords(c fiber.Ctx) error {
	items, err := h.PRs.List(c.Context(), c.Query("kind"))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetPersonalRecord handles GET /personal-records/:id.
func (h *Handler) GetPersonalRecord(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	r, err := h.PRs.Get(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(r)
}

type updatePRRequest struct {
	Name     *string                `json:"name,omitempty"`
	Value    *models.StringOrNumber `json:"value,omitempty"`
	Unit     *string                `json:"unit,omitempty"`
	Date     *string                `json:"date,omitempty"`
	Kind     *string                `json:"kind,omitempty"`
	Featured *bool                  `json:"featured,omitempty"`
}

// UpdatePersonalRecord handles PATCH /personal-records/:id.
func (h *Handler) UpdatePersonalRecord(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updatePRRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	r, err := h.PRs.Update(c.Context(), id, athletic.UpdatePRReq{
		Name: req.Name, Value: req.Value, Unit: req.Unit, Date: req.Date, Kind: req.Kind, Featured: req.Featured,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(r)
}

// DeletePersonalRecord handles DELETE /personal-records/:id.
func (h *Handler) DeletePersonalRecord(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.PRs.Delete(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
