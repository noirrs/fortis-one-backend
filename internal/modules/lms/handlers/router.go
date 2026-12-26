package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts the LMS endpoints. requireSession is the shared
// session-auth middleware; every route also self-gates to admin/root inside the
// handler (requesterIsAdmin). rateLimitPerMinute caps requests per IP.
// Call with: RegisterRoutes(app.Group("/api/v1/lms"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Get("/discovery", requireSession, h.GetDiscovery)
	r.Post("/courses", requireSession, h.ApproveCourse)
	r.Delete("/courses/:canvasCourseId", requireSession, h.RemoveCourse)
	r.Post("/sync", requireSession, h.SyncNow)
	r.Get("/status", requireSession, h.GetStatus)
}
