package handlers

import (
	"github.com/gofiber/fiber/v3"
)

// Discipline handles GET /discipline?from=&to=.
func (h *Handler) GetDiscipline(c fiber.Ctx) error {
	from, to := c.Query("from"), c.Query("to")
	items, err := h.Discipline.Range(c.Context(), from, to)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}
