package handlers

import (
	"github.com/gofiber/fiber/v3"

	ipmw "github.com/noirrs/fortis-one-backend/internal/core/server/middleware"
)

// RegisterRoutes mounts every GroundOps endpoint under the provided
// fiber.Router. requireSession is the session-auth middleware (built once in
// bootstrap and shared across modules); every route requires it — there is no
// unauthenticated surface in this module. rateLimitPerMinute caps requests per
// IP per 60s window (see ipmw.RateLimit).
// Call with: RegisterRoutes(app.Group("/api/v1/logistics"), h, requireSession, cfg.RateLimit.RequestsPerMinuteGlobal)
func RegisterRoutes(r fiber.Router, h *Handler, requireSession fiber.Handler, rateLimitPerMinute int) {
	r.Use(ipmw.ExtractIP)
	r.Use(ipmw.RateLimit(rateLimitPerMinute))

	r.Post("/groundops/templates", requireSession, h.CreateTemplate)
	r.Get("/groundops/templates", requireSession, h.ListTemplates)
	r.Get("/groundops/templates/:id", requireSession, h.GetTemplate)
	r.Patch("/groundops/templates/:id", requireSession, h.UpdateTemplate)
	r.Delete("/groundops/templates/:id", requireSession, h.DeleteTemplate)

	r.Post("/groundops/missions", requireSession, h.CreateMission)
	r.Get("/groundops/missions", requireSession, h.ListMissions)
	r.Get("/groundops/missions/:id", requireSession, h.GetMission)
	r.Patch("/groundops/missions/:id", requireSession, h.PatchMission)
	r.Patch("/groundops/missions/:id/status", requireSession, h.SetMissionStatus)
	r.Delete("/groundops/missions/:id", requireSession, h.DeleteMission)

	r.Post("/documents", requireSession, h.CreateDocument)
	r.Get("/documents", requireSession, h.ListDocuments)
	r.Get("/documents/:id", requireSession, h.GetDocument)
	r.Patch("/documents/:id", requireSession, h.UpdateDocument)
	r.Delete("/documents/:id", requireSession, h.DeleteDocument)
	r.Post("/documents/:id/prep", requireSession, h.AddPrep)
	r.Get("/documents/:id/prep", requireSession, h.ListPrep)

	r.Post("/milestones", requireSession, h.CreateMilestone)
	r.Get("/milestones", requireSession, h.ListMilestones)
	r.Get("/milestones/:id", requireSession, h.GetMilestone)
	r.Patch("/milestones/:id", requireSession, h.UpdateMilestone)
	r.Delete("/milestones/:id", requireSession, h.DeleteMilestone)
	r.Post("/milestones/:id/prep", requireSession, h.AddMilestonePrep)
	r.Get("/milestones/:id/prep", requireSession, h.ListMilestonePrep)

	r.Post("/side-quests", requireSession, h.CreateSideQuest)
	r.Get("/side-quests", requireSession, h.ListSideQuests)
	r.Get("/side-quests/:id", requireSession, h.GetSideQuest)
	r.Patch("/side-quests/:id", requireSession, h.UpdateSideQuest)
	r.Delete("/side-quests/:id", requireSession, h.DeleteSideQuest)
}
