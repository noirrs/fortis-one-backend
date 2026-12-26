package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts all macros endpoints under the provided fiber.Router.
// requireSession is the session-auth middleware (built once in bootstrap and
// shared across modules); every route requires it. rateLimitPerMinute caps
// requests per IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/macros"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Get("/template", requireSession, h.GetTemplate)
	r.Patch("/template", requireSession, h.UpdateTemplate)
	r.Get("/instances", requireSession, h.ListInstances)
	r.Get("/instances/today", requireSession, h.GetToday)
	r.Patch("/instances/:id/log", requireSession, h.LogInstance)

	// /parse calls a paid LLM, so it carries its own tighter per-session limiter
	// (10/min + 100/day, 429 + Retry-After) on top of requireSession.
	parseLimit := newParseLimiter(10, 100)
	r.Post("/parse", requireSession, parseLimit.middleware(), h.ParseMacro)
}
