package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

type createHabitRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Active      bool   `json:"active"`
	// Pointer so an omitted field defaults to DefaultStreakCutoffHour while an
	// explicit 0 ("strict midnight, no grace") is honored.
	StreakCutoffHour *int            `json:"streakCutoffHour,omitempty"`
	Recurrence       recurrence.Rule `json:"recurrence"`
}

// CreateHabit handles POST /habits.
func (h *Handler) CreateHabit(c fiber.Ctx) error {
	var req createHabitRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	cutoff := goals.DefaultStreakCutoffHour
	if req.StreakCutoffHour != nil {
		cutoff = *req.StreakCutoffHour
	}
	hb := &models.Habit{
		Name: req.Name, Description: req.Description, Category: req.Category,
		StreakCutoffHour: cutoff,
	}
	hb.Active = req.Active
	hb.Recurrence = req.Recurrence
	if err := h.Habits.CreateHabit(c.Context(), hb); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(hb)
}

// ListHabits handles GET /habits?active=true. Items are habits decorated with
// derived {streak, bestStreak, completedToday}.
func (h *Handler) ListHabits(c fiber.Ctx) error {
	items, err := h.Habits.ListHabits(c.Context(), c.Query("active") == "true")
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetHabit handles GET /habits/:id. It returns the habit decorated with its
// derived streak/bestStreak/completedToday — the same shape list rows carry.
func (h *Handler) GetHabit(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	hb, err := h.Habits.GetHabitView(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(hb)
}

type updateHabitRequest struct {
	Name             *string          `json:"name,omitempty"`
	Description      *string          `json:"description,omitempty"`
	Category         *string          `json:"category,omitempty"`
	Active           *bool            `json:"active,omitempty"`
	StreakCutoffHour *int             `json:"streakCutoffHour,omitempty"`
	Recurrence       *recurrence.Rule `json:"recurrence,omitempty"`
}

// UpdateHabit handles PATCH /habits/:id.
func (h *Handler) UpdateHabit(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateHabitRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	hb, err := h.Habits.UpdateHabit(c.Context(), id, goals.UpdateHabitReq{
		Name: req.Name, Description: req.Description, Category: req.Category,
		Active: req.Active, StreakCutoffHour: req.StreakCutoffHour, Recurrence: req.Recurrence,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(hb)
}

// DeleteHabit handles DELETE /habits/:id.
func (h *Handler) DeleteHabit(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Habits.DeleteHabit(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// ListHabitInstances handles GET /habits/:id/instances?from=&to=.
func (h *Handler) ListHabitInstances(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	from, err := dateParam(c, "from")
	if err != nil {
		return h.writeServiceError(c, err)
	}
	to, err := dateParam(c, "to")
	if err != nil {
		return h.writeServiceError(c, err)
	}
	items, err := h.Habits.ListInstances(c.Context(), goals.HabitInstanceQuery{
		HabitID: &id, From: from, To: to,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

type setInstanceStatusRequest struct {
	Status string `json:"status"`
}

// SetHabitInstanceStatus handles PATCH /habits/instances/:id/status. It logs a
// check-in (done / skip) or undoes one (back to pending).
func (h *Handler) SetHabitInstanceStatus(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req setInstanceStatusRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Habits.SetInstanceStatus(c.Context(), id, domain.Status(req.Status))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

// GetHabitHistory handles GET /habits/:id/history?from=&to=. Returns the
// windowed instances plus derived streak/bestStreak/adherence.
func (h *Handler) GetHabitHistory(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	from, err := dateParam(c, "from")
	if err != nil {
		return h.writeServiceError(c, err)
	}
	to, err := dateParam(c, "to")
	if err != nil {
		return h.writeServiceError(c, err)
	}
	hist, err := h.Habits.History(c.Context(), id, from, to)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(hist)
}
