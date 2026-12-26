package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
)

// createSideQuestRequest carries only the client-controllable fields for a new
// side quest. Identity fields (uuid, created_at, ...) are populated by the
// repository's BeforeCreate(), never bound from client input.
type createSideQuestRequest struct {
	Name     string  `json:"name"`
	Progress float64 `json:"progress"`
	Total    float64 `json:"total"`
	Unit     string  `json:"unit"`
	Accent   string  `json:"accent"`
}

// CreateSideQuest handles POST /side-quests.
func (h *Handler) CreateSideQuest(c fiber.Ctx) error {
	var req createSideQuestRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	sq, err := h.SideQuests.CreateSideQuest(c.Context(), logistics.CreateSideQuestReq{
		Name: req.Name, Progress: req.Progress, Total: req.Total, Unit: req.Unit, Accent: req.Accent,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(sq)
}

// ListSideQuests handles GET /side-quests.
func (h *Handler) ListSideQuests(c fiber.Ctx) error {
	items, err := h.SideQuests.ListSideQuests(c.Context())
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetSideQuest handles GET /side-quests/:id.
func (h *Handler) GetSideQuest(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	sq, err := h.SideQuests.GetSideQuest(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(sq)
}

// updateSideQuestRequest is a partial update; nil fields are left unchanged.
type updateSideQuestRequest struct {
	Name     *string  `json:"name,omitempty"`
	Progress *float64 `json:"progress,omitempty"`
	Total    *float64 `json:"total,omitempty"`
	Unit     *string  `json:"unit,omitempty"`
	Accent   *string  `json:"accent,omitempty"`
}

// UpdateSideQuest handles PATCH /side-quests/:id.
func (h *Handler) UpdateSideQuest(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateSideQuestRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	sq, err := h.SideQuests.UpdateSideQuest(c.Context(), id, logistics.UpdateSideQuestReq{
		Name: req.Name, Progress: req.Progress, Total: req.Total, Unit: req.Unit, Accent: req.Accent,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(sq)
}

// DeleteSideQuest handles DELETE /side-quests/:id.
func (h *Handler) DeleteSideQuest(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.SideQuests.DeleteSideQuest(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
