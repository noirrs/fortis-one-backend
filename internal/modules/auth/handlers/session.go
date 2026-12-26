package handlers

import (
	"github.com/gofiber/fiber/v3"
)

// Session confirms the caller has a valid, active session — used by the
// frontend for "am I logged in" checks on app load without probing an
// unrelated authenticated route. Deliberately returns nothing beyond a
// boolean: no passcode name, access level, IP, or expiry — RequireSession
// has already done all the work of proving identity, this endpoint must not
// leak anything further about the session it validated.
// GET /api/v1/auth/session  (requires RequireSession middleware)
func (h *Handler) Session(c fiber.Ctx) error {
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"authenticated": true})
}
