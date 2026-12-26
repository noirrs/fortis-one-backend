package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
)

// --- milestones ----------------------------------------------------------

// createMilestoneRequest carries only the client-controllable fields for a new
// milestone. Identity fields are populated by the repository's BeforeCreate().
type createMilestoneRequest struct {
	Title    string  `json:"title"`
	Date     string  `json:"date"`
	Time     *string `json:"time,omitempty"`
	Category string  `json:"category"`
	Notes    string  `json:"notes"`
}

// CreateMilestone handles POST /milestones.
func (h *Handler) CreateMilestone(c fiber.Ctx) error {
	var req createMilestoneRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Milestones.CreateMilestone(c.Context(), logistics.CreateMilestoneReq{
		Title:    req.Title,
		Date:     req.Date,
		Time:     req.Time,
		Category: req.Category,
		Notes:    req.Notes,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(m)
}

// ListMilestones handles GET /milestones?category=.
func (h *Handler) ListMilestones(c fiber.Ctx) error {
	q := logistics.MilestoneQuery{Category: c.Query("category")}
	items, err := h.Milestones.ListMilestones(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetMilestone handles GET /milestones/:id.
func (h *Handler) GetMilestone(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	m, err := h.Milestones.GetMilestone(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

// updateMilestoneRequest is a partial update; nil fields are left unchanged.
type updateMilestoneRequest struct {
	Title    *string `json:"title,omitempty"`
	Date     *string `json:"date,omitempty"`
	Time     *string `json:"time,omitempty"`
	Category *string `json:"category,omitempty"`
	Notes    *string `json:"notes,omitempty"`
}

// UpdateMilestone handles PATCH /milestones/:id.
func (h *Handler) UpdateMilestone(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateMilestoneRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Milestones.UpdateMilestone(c.Context(), id, logistics.UpdateMilestoneReq{
		Title:    req.Title,
		Date:     req.Date,
		Time:     req.Time,
		Category: req.Category,
		Notes:    req.Notes,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

// DeleteMilestone handles DELETE /milestones/:id.
func (h *Handler) DeleteMilestone(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Milestones.DeleteMilestone(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// AddMilestonePrep handles POST /milestones/:id/prep. Reuses addPrepRequest
// (shared with documents).
func (h *Handler) AddMilestonePrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req addPrepRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Milestones.AddPrep(c.Context(), id, logistics.AddPrepReq{
		Title:    req.Title,
		Notes:    req.Notes,
		Category: req.Category,
		Date:     req.Date,
		Time:     req.Time,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(m)
}

// ListMilestonePrep handles GET /milestones/:id/prep.
func (h *Handler) ListMilestonePrep(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	items, err := h.Milestones.ListPrep(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
