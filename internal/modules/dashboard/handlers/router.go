package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts the cross-module dashboard endpoints. These are
// top-level under /api/v1 (not under a module prefix) because they fan out
// across modules. Middleware is applied PER-ROUTE rather than via group.Use,
// because the group is the shared /api/v1 prefix — a Use there would
// double-apply ExtractIP/RateLimit to every module route beneath it.
// requireSession guards every route; no unauthenticated surface.
// Call with: RegisterRoutes(app.Group("/api/v1"), h, requireSession, rpm)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Get("/calendar", ipmw.ExtractIP, ipmw.RateLimit(rateLimitPerMinute), requireSession, h.GetCalendar)
	r.Get("/alerts", ipmw.ExtractIP, ipmw.RateLimit(rateLimitPerMinute), requireSession, h.GetAlerts)
}
