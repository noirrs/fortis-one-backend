package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// ListStudySessions handles GET /study-sessions?from=&to=&blockId=&courseId=&status=.
func (h *Handler) ListStudySessions(c fiber.Ctx) error {
	q := academia.StudySessionQuery{
		From:   c.Query("from"),
		To:     c.Query("to"),
		Status: domain.Status(c.Query("status")),
	}
	if bid := c.Query("blockId"); bid != "" {
		id, err := uuid.Parse(bid)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid blockId"})
		}
		q.BlockID = &id
	}
	if cid := c.Query("courseId"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid courseId"})
		}
		q.CourseID = &id
	}
	items, err := h.Study.ListSessions(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetStudySession handles GET /study-sessions/:id.
func (h *Handler) GetStudySession(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	s, err := h.Study.GetSession(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(s)
}

type logStudySessionRequest struct {
	HoursLogged *float64 `json:"hoursLogged,omitempty"`
	Notes       string   `json:"notes"`
}

// LogStudySession handles PATCH /study-sessions/:id/log.
func (h *Handler) LogStudySession(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req logStudySessionRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	s, err := h.Study.LogSession(c.Context(), id, req.HoursLogged, req.Notes)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(s)
}

type setStudyStatusRequest struct {
	Status string `json:"status"`
}

// SetStudySessionStatus handles PATCH /study-sessions/:id/status.
func (h *Handler) SetStudySessionStatus(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req setStudyStatusRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	s, err := h.Study.SetSessionStatus(c.Context(), id, domain.Status(req.Status))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(s)
}
