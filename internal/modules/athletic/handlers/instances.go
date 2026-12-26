package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// ListInstances handles GET /training/instances?from=&to=&programId=&status=.
func (h *Handler) ListInstances(c fiber.Ctx) error {
	q := athletic.InstanceQuery{
		From:   c.Query("from"),
		To:     c.Query("to"),
		Status: domain.Status(c.Query("status")),
	}
	if pid := c.Query("programId"); pid != "" {
		id, err := uuid.Parse(pid)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid programId"})
		}
		q.ProgramID = &id
	}
	items, err := h.Training.ListInstances(c.Context(), q)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": items})
}

// GetInstance handles GET /training/instances/:id.
func (h *Handler) GetInstance(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	m, err := h.Training.GetInstance(c.Context(), id)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

type logInstanceRequest struct {
	ActualDuration *int   `json:"actualDuration,omitempty"`
	RPE            *int   `json:"rpe,omitempty"`
	Notes          string `json:"notes"`
}

// LogInstance handles PATCH /training/instances/:id/log.
func (h *Handler) LogInstance(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req logInstanceRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Training.LogInstance(c.Context(), id, req.ActualDuration, req.RPE, req.Notes)
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}

type setStatusRequest struct {
	Status string `json:"status"`
}

// SetInstanceStatus handles PATCH /training/instances/:id/status.
func (h *Handler) SetInstanceStatus(c fiber.Ctx) error {
	id, err := parseID(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req setStatusRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid input"})
	}
	m, err := h.Training.SetInstanceStatus(c.Context(), id, domain.Status(req.Status))
	if err != nil {
		return h.writeServiceError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(m)
}
