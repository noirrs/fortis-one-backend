package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts every Academia endpoint under the provided
// fiber.Router. requireSession is the session-auth middleware (built once in
// bootstrap and shared across modules); every route requires it — there is no
// unauthenticated surface in this module. rateLimitPerMinute caps requests per
// IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/academia"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Post("/courses", requireSession, h.CreateCourse)
	r.Get("/courses", requireSession, h.ListCourses)
	r.Get("/courses/:id", requireSession, h.GetCourse)
	r.Patch("/courses/:id", requireSession, h.UpdateCourse)
	r.Delete("/courses/:id", requireSession, h.DeleteCourse)

	r.Post("/courses/:id/assessments", requireSession, h.CreateAssessment)
	r.Get("/courses/:id/assessments", requireSession, h.ListAssessments)
	r.Get("/assessments", requireSession, h.ListAllAssessments)
	r.Get("/assessments/:id", requireSession, h.GetAssessment)
	r.Patch("/assessments/:id", requireSession, h.UpdateAssessment)
	r.Delete("/assessments/:id", requireSession, h.DeleteAssessment)
	r.Post("/assessments/:id/prep", requireSession, h.AddPrep)
	r.Get("/assessments/:id/prep", requireSession, h.ListPrep)

	// study schedule
	r.Post("/study-blocks", requireSession, h.CreateStudyBlock)
	r.Get("/study-blocks", requireSession, h.ListStudyBlocks)
	r.Get("/study-blocks/:id", requireSession, h.GetStudyBlock)
	r.Patch("/study-blocks/:id", requireSession, h.UpdateStudyBlock)
	r.Delete("/study-blocks/:id", requireSession, h.DeleteStudyBlock)
	r.Get("/study-sessions", requireSession, h.ListStudySessions)
	r.Get("/study-sessions/:id", requireSession, h.GetStudySession)
	r.Patch("/study-sessions/:id/log", requireSession, h.LogStudySession)
	r.Patch("/study-sessions/:id/status", requireSession, h.SetStudySessionStatus)

	// dashboard
	r.Get("/dashboard", requireSession, h.GetDashboard)
}
