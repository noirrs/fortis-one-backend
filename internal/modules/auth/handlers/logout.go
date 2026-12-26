package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// Logout revokes the active session and clears the FORTIS_SESSION cookie.
// POST /api/v1/auth/logout  (requires RequireSession middleware)
func (h *Handler) Logout(c fiber.Ctx) error {
	sessionID := authmw.GetSessionID(c)

	if err := h.SessionService.RevokeSession(c.Context(), sessionID); err != nil {
		h.Logger.WithField("error", err.Error()).Error(types.MsgSessionRevoked)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	c.ClearCookie(authmw.CookieName)

	// ClearCookie uses the default path ("/"), which would not match the
	// path-scoped refresh cookie — expire it explicitly on its own path.
	c.Cookie(&fiber.Cookie{
		Name:     authmw.RefreshCookieName,
		Value:    "",
		Path:     authmw.RefreshCookiePath,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "Strict",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})

	h.Logger.Info(types.MsgSessionRevoked, nil)
	return c.SendStatus(fiber.StatusNoContent)
}
