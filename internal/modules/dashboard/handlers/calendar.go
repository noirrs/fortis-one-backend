package handlers

import (
	"github.com/gofiber/fiber/v3"
)

// GetCalendar handles GET /calendar?from=&to= — the unified cross-module
// calendar. Returns {items, kinds}; from and to are required "YYYY-MM-DD".
func (h *Handler) GetCalendar(c fiber.Ctx) error {
	res, err := h.Calendar.Calendar(c.Context(), c.Query("from"), c.Query("to"))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(res)
}
