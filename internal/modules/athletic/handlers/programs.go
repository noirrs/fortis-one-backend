package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
)

type createProgramRequest struct {
	Name         string                `json:"name"`
	Active       bool                  `json:"active"`
	Sessions     []models.SessionDef   `json:"sessions"`
	Week         []models.DayPlan      `json:"week"`
	ExercisePool []models.PoolCategory `json:"exercisePool"`
}

// CreateProgram handles POST /training/programs.
func (h *Handler) CreateProgram(c fiber.Ctx) error {
	var req createProgramRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	p := &models.TrainingProgram{Name: req.Name, Sessions: req.Sessions, Week: req.Week, ExercisePool: req.ExercisePool}
	p.Active = req.Active
	if err := h.Training.CreateProgram(c.Context(), p); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusCreated).JSON(p)
}

// ListPrograms handles GET /training/programs?active=true.
func (h *Handler) ListPrograms(c fiber.Ctx) error {
	activeOnly := c.Query("active") == "true"
	items, err := h.Training.ListPrograms(c.Context(), activeOnly)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetProgram handles GET /training/programs/:id.
func (h *Handler) GetProgram(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	p, err := h.Training.GetProgram(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

type updateProgramRequest struct {
	Name         *string                `json:"name,omitempty"`
	Active       *bool                  `json:"active,omitempty"`
	Sessions     *[]models.SessionDef   `json:"sessions,omitempty"`
	Week         *[]models.DayPlan      `json:"week,omitempty"`
	ExercisePool *[]models.PoolCategory `json:"exercisePool,omitempty"`
}

// UpdateProgram handles PATCH /training/programs/:id.
func (h *Handler) UpdateProgram(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req updateProgramRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	p, err := h.Training.UpdateProgram(c.Context(), id, athletic.UpdateProgramReq{
		Name: req.Name, Active: req.Active, Sessions: req.Sessions, Week: req.Week, ExercisePool: req.ExercisePool,
	})
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

// DeleteProgram handles DELETE /training/programs/:id.
func (h *Handler) DeleteProgram(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.Training.DeleteProgram(c.Context(), id); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// --- exercise pool -----------------------------------------------------------

type addPoolCategoryRequest struct {
	Category  string   `json:"category"`
	Exercises []string `json:"exercises"`
}

// AddPoolCategory handles POST /training/programs/:id/pool.
func (h *Handler) AddPoolCategory(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req addPoolCategoryRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	if err := h.Training.AddPoolCategory(c.Context(), id, req.Category, req.Exercises); err != nil {
		return h.writeServiceError(c, err)
	}
	p, err := h.Training.GetProgram(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

type addPoolExerciseRequest struct {
	Name string `json:"name"`
}

// AddPoolExercise handles POST /training/programs/:id/pool/:category/exercises.
func (h *Handler) AddPoolExercise(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req addPoolExerciseRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	category := models.NormalizeType(c.Params("category"))
	if err := h.Training.AddPoolExercise(c.Context(), id, category, req.Name); err != nil {
		return h.writeServiceError(c, err)
	}
	p, err := h.Training.GetProgram(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(p)
}

// DeletePoolCategory handles DELETE /training/programs/:id/pool/:category.
func (h *Handler) DeletePoolCategory(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	category := models.NormalizeType(c.Params("category"))
	if err := h.Training.DeletePoolCategory(c.Context(), id, category); err != nil {
		return h.writeServiceError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}
