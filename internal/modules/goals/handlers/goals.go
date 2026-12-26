package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

type createGoalRequest struct {
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Category      string          `json:"category"`
	Priority      domain.Priority `json:"priority,omitempty"`
	Status        string          `json:"status"`
	DueDate       string          `json:"dueDate,omitempty"`
	Progress      int             `json:"progress"`
	LinkedTaskIDs []uuid.UUID     `json:"linkedTaskIds,omitempty"`
	Notes         string          `json:"notes,omitempty"`
}

// CreateGoal handles POST /goals.
func (h *Handler) CreateGoal(c fiber.Ctx) error {
	var req createGoalRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	g := &models.Goal{
		Title: req.Title, Description: req.Description, Category: req.Category,
		Priority: req.Priority, Status: models.GoalStatus(req.Status), DueDate: req.DueDate,
		Progress: req.Progress, LinkedTaskIDs: req.LinkedTaskIDs, Notes: req.Notes,
	}
	if err := h.Goals.Create(c.Context(), g); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(g)
}

// ListGoals handles GET /goals?status=&category=.
func (h *Handler) ListGoals(c fiber.Ctx) error {
	q := goals.GoalQuery{Category: c.Query("category")}
	if s := c.Query("status"); s != "" {
		q.Status = models.GoalStatus(s)
	}
	items, stats, err := h.Goals.List(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items, "stats": stats})
}

// GetGoal handles GET /goals/:id.
func (h *Handler) GetGoal(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	g, err := h.Goals.Get(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(g)
}

type updateGoalRequest struct {
	Title         *string          `json:"title,omitempty"`
	Description   *string          `json:"description,omitempty"`
	Category      *string          `json:"category,omitempty"`
	Priority      *domain.Priority `json:"priority,omitempty"`
	Status        *string          `json:"status,omitempty"`
	DueDate       *string          `json:"dueDate,omitempty"`
	Progress      *int             `json:"progress,omitempty"`
	LinkedTaskIDs *[]uuid.UUID     `json:"linkedTaskIds,omitempty"`
	Notes         *string          `json:"notes,omitempty"`
}

// UpdateGoal handles PATCH /goals/:id.
func (h *Handler) UpdateGoal(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateGoalRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	up := goals.UpdateGoalReq{
		Title: req.Title, Description: req.Description, Category: req.Category,
		Priority: req.Priority, DueDate: req.DueDate, Progress: req.Progress,
		LinkedTaskIDs: req.LinkedTaskIDs, Notes: req.Notes,
	}
	if req.Status != nil {
		st := models.GoalStatus(*req.Status)
		up.Status = &st
	}
	g, err := h.Goals.Update(c.Context(), id, up)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(g)
}

// DeleteGoal handles DELETE /goals/:id.
func (h *Handler) DeleteGoal(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Goals.Delete(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
