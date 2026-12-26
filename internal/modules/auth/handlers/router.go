package handlers

import (
	"time"

	"github.com/gofiber/fiber/v3"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
	authmw "github.com/noirrs/fortis-one-backend/internal/modules/auth/middleware"
)

// RegisterRoutes mounts all auth endpoints under the provided fiber.Router.
// rateLimitPerMinute caps requests per IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/auth"), h, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))
	r.Use(ipmw.MinResponseTime(500 * time.Millisecond))

	r.Post("/knock", h.Knock)
	r.Post("/np-knock", h.NPKnock)
	r.Post("/matrix-verify", h.MatrixVerify)
	r.Post("/passcode-login", h.PasscodeLogin)
	r.Post("/refresh", h.Refresh)

	r.Post("/logout",
		authmw.RequireSession(h.JWTSigner, h.SessionService),
		h.Logout,
	)

	r.Get("/session",
		authmw.RequireSession(h.JWTSigner, h.SessionService),
		h.Session,
	)

	r.Post("/passcodes",
		authmw.RequireSession(h.JWTSigner, h.SessionService),
		h.CreatePasscode,
	)
	r.Delete("/passcodes/:id",
		authmw.RequireSession(h.JWTSigner, h.SessionService),
		h.DeletePasscode,
	)
}
