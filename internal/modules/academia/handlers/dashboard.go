package handlers

import (
	"github.com/gofiber/fiber/v3"
)

// GetDashboard handles GET /academia/dashboard.
func (h *Handler) GetDashboard(c fiber.Ctx) error {
	d, err := h.Dashboard.Build(c.Context())
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(d)
}
