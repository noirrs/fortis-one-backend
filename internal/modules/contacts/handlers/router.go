package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts all contacts endpoints under the provided fiber.Router.
// requireSession is the session-auth middleware (built once in bootstrap and
// shared across modules); every route requires it. rateLimitPerMinute caps
// requests per IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/contacts"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Get("/", requireSession, h.List)
	r.Post("/", requireSession, h.Create)
	r.Get("/:id", requireSession, h.Get)
	r.Patch("/:id", requireSession, h.Update)
	r.Delete("/:id", requireSession, h.Delete)
	r.Post("/:id/activity", requireSession, h.AddActivity)
	r.Get("/:id/activity", requireSession, h.ListActivities)
}
