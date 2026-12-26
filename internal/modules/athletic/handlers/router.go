package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts every Athletic endpoint under the provided router.
// requireSession is the shared session-auth middleware (built once in
// bootstrap); every route requires it — there is no unauthenticated surface.
// Call: RegisterRoutes(app.Group("/api/v1/athletic"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	// training programs
	r.Post("/training/programs", requireSession, h.CreateProgram)
	r.Get("/training/programs", requireSession, h.ListPrograms)
	r.Get("/training/programs/:id", requireSession, h.GetProgram)
	r.Patch("/training/programs/:id", requireSession, h.UpdateProgram)
	r.Delete("/training/programs/:id", requireSession, h.DeleteProgram)

	// exercise pool (per-program)
	r.Post("/training/programs/:id/pool", requireSession, h.AddPoolCategory)
	r.Post("/training/programs/:id/pool/:category/exercises", requireSession, h.AddPoolExercise)
	r.Delete("/training/programs/:id/pool/:category", requireSession, h.DeletePoolCategory)

	// training instances
	r.Get("/training/instances", requireSession, h.ListInstances)
	r.Get("/training/instances/:id", requireSession, h.GetInstance)
	r.Patch("/training/instances/:id/log", requireSession, h.LogInstance)
	r.Patch("/training/instances/:id/status", requireSession, h.SetInstanceStatus)

	// personal records
	r.Post("/personal-records", requireSession, h.CreatePersonalRecord)
	r.Get("/personal-records", requireSession, h.ListPersonalRecords)
	r.Get("/personal-records/:id", requireSession, h.GetPersonalRecord)
	r.Patch("/personal-records/:id", requireSession, h.UpdatePersonalRecord)
	r.Delete("/personal-records/:id", requireSession, h.DeletePersonalRecord)

	// injuries
	r.Post("/injuries", requireSession, h.CreateInjury)
	r.Get("/injuries", requireSession, h.ListInjuries)
	r.Get("/injuries/:id", requireSession, h.GetInjury)
	r.Patch("/injuries/:id", requireSession, h.UpdateInjury)
	r.Delete("/injuries/:id", requireSession, h.DeleteInjury)
	r.Patch("/injuries/:id/update", requireSession, h.AppendInjuryUpdate)

	// discipline
	r.Get("/discipline", requireSession, h.GetDiscipline)
}
