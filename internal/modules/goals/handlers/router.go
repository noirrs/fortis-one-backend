package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts the Goals & Habits endpoints. Like the dashboard
// routes, these are top-level under /api/v1 (goals and habits are
// cross-module), so middleware is applied PER-ROUTE rather than via group.Use
// — a Use on the shared /api/v1 group would double-apply ExtractIP/RateLimit
// to every module route beneath it. requireSession guards every route; no
// unauthenticated surface.
// Call with: RegisterRoutes(app.Group("/api/v1"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	ip := ipmw.ExtractIP
	rl := ipmw.RateLimit(rateLimitPerMinute)

	r.Post("/goals", ip, rl, requireSession, h.CreateGoal)
	r.Get("/goals", ip, rl, requireSession, h.ListGoals)
	r.Get("/goals/:id", ip, rl, requireSession, h.GetGoal)
	r.Patch("/goals/:id", ip, rl, requireSession, h.UpdateGoal)
	r.Delete("/goals/:id", ip, rl, requireSession, h.DeleteGoal)

	r.Post("/habits", ip, rl, requireSession, h.CreateHabit)
	r.Get("/habits", ip, rl, requireSession, h.ListHabits)
	// static "instances" segment registered before the ":id" param routes.
	r.Patch("/habits/instances/:id/status", ip, rl, requireSession, h.SetHabitInstanceStatus)
	r.Get("/habits/:id", ip, rl, requireSession, h.GetHabit)
	r.Patch("/habits/:id", ip, rl, requireSession, h.UpdateHabit)
	r.Delete("/habits/:id", ip, rl, requireSession, h.DeleteHabit)
	r.Get("/habits/:id/instances", ip, rl, requireSession, h.ListHabitInstances)
	r.Get("/habits/:id/history", ip, rl, requireSession, h.GetHabitHistory)
}
