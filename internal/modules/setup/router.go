package setup

import (
	"github.com/gofiber/fiber/v3"
	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts setup endpoints under the provided router.
// rateLimitPerMinute caps requests per IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/setup"), h, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Get("/status", h.Status)
	r.Post("/generate-grid", RequireNoRoot(h.PasscodeService), h.GenerateGrid)
	r.Post("/create-root", RequireNoRoot(h.PasscodeService), h.CreateRoot)
}
