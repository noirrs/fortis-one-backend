package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
)

type createStudyBlockRequest struct {
	CourseID    *uuid.UUID      `json:"courseId,omitempty"`
	Title       string          `json:"title"`
	Time        string          `json:"time,omitempty"`
	DurationMin int             `json:"durationMin"`
	TopicID     *uuid.UUID      `json:"topicId,omitempty"`
	Active      bool            `json:"active"`
	Recurrence  recurrence.Rule `json:"recurrence"`
}

// CreateStudyBlock handles POST /study-blocks.
func (h *Handler) CreateStudyBlock(c fiber.Ctx) error {
	var req createStudyBlockRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	b := &models.StudyBlock{CourseID: req.CourseID, Title: req.Title, Time: req.Time, DurationMin: req.DurationMin, TopicID: req.TopicID}
	b.Active = req.Active
	b.Recurrence = req.Recurrence
	if err := h.Study.CreateBlock(c.Context(), b); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(b)
}

// ListStudyBlocks handles GET /study-blocks?active=true&courseId=.
func (h *Handler) ListStudyBlocks(c fiber.Ctx) error {
	q := academia.StudyBlockQuery{}
	if cid := c.Query("courseId"); cid != "" {
		id, err := uuid.Parse(cid)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid courseId"})
		}
		q.CourseID = &id
	}
	items, err := h.Study.ListBlocks(c.Context(), c.Query("active") == "true", q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetStudyBlock handles GET /study-blocks/:id.
func (h *Handler) GetStudyBlock(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	b, err := h.Study.GetBlock(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(b)
}

type updateStudyBlockRequest struct {
	Title       *string          `json:"title,omitempty"`
	Active      *bool            `json:"active,omitempty"`
	CourseID    *uuid.UUID       `json:"courseId,omitempty"`
	Time        *string          `json:"time,omitempty"`
	DurationMin *int             `json:"durationMin,omitempty"`
	TopicID     *uuid.UUID       `json:"topicId,omitempty"`
	Recurrence  *recurrence.Rule `json:"recurrence,omitempty"`
}

// UpdateStudyBlock handles PATCH /study-blocks/:id.
func (h *Handler) UpdateStudyBlock(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateStudyBlockRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	b, err := h.Study.UpdateBlock(c.Context(), id, academia.UpdateStudyBlockReq{
		Title: req.Title, Active: req.Active, CourseID: req.CourseID, Time: req.Time,
		DurationMin: req.DurationMin, TopicID: req.TopicID, Recurrence: req.Recurrence,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(b)
}

// DeleteStudyBlock handles DELETE /study-blocks/:id.
func (h *Handler) DeleteStudyBlock(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Study.DeleteBlock(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
