package handlers

import (
	"github.com/gofiber/fiber/v3"
)

// GetAlerts handles GET /alerts — the derived cross-module alert list,
// most-severe first. {items: [...] | null}; no params, no storage.
func (h *Handler) GetAlerts(c fiber.Ctx) error {
	items, err := h.Alerts.Build(c.Context())
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
