// Package handlers exposes the Goals & Habits HTTP layer: goal CRUD, habit
// CRUD, habit-instance check-in, and derived history — all behind
// RequireSession. Every failure returns a real HTTP status (400/404/409/500):
// the caller has already proven identity via a valid session cookie, so there
// is nothing left to hide by collapsing errors into a 404 (unlike the auth
// module's unauthenticated flow).
package handlers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// GoalSvc is the subset of *goals.GoalService the HTTP layer depends on.
// Declaring it as an interface here lets tests substitute an in-memory fake
// without spinning up Mongo.
type GoalSvc interface {
	Create(ctx context.Context, g *models.Goal) error
	Get(ctx context.Context, id uuid.UUID) (*models.Goal, error)
	List(ctx context.Context, q goals.GoalQuery) ([]*models.Goal, goals.GoalStats, error)
	Update(ctx context.Context, id uuid.UUID, req goals.UpdateGoalReq) (*models.Goal, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// HabitSvc is the subset of *goals.HabitService the HTTP layer depends on.
type HabitSvc interface {
	CreateHabit(ctx context.Context, h *models.Habit) error
	GetHabitView(ctx context.Context, id uuid.UUID) (*goals.HabitView, error)
	ListHabits(ctx context.Context, activeOnly bool) ([]goals.HabitView, error)
	UpdateHabit(ctx context.Context, id uuid.UUID, req goals.UpdateHabitReq) (*models.Habit, error)
	DeleteHabit(ctx context.Context, id uuid.UUID) error
	ListInstances(ctx context.Context, q goals.HabitInstanceQuery) ([]*models.HabitInstance, error)
	SetInstanceStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.HabitInstance, error)
	History(ctx context.Context, habitID uuid.UUID, from, to string) (*goals.HabitHistory, error)
}

// compile-time assertions that the real services satisfy the interfaces above.
var (
	_ GoalSvc  = (*goals.GoalService)(nil)
	_ HabitSvc = (*goals.HabitService)(nil)
)

// Handler holds the Goals & Habits HTTP dependencies. Session auth is not
// among them: RequireSession is built once in bootstrap and injected into
// RegisterRoutes.
type Handler struct {
	Goals  GoalSvc
	Habits HabitSvc
	Logger *logging.Logger
}

// parseID extracts and validates the ":id" path param (application-level UUID).
func parseID(c fiber.Ctx) (uuid.UUID, error) {
	return uuid.Parse(c.Params("id"))
}

// dateParam reads a query param that must be empty or a YYYY-MM-DD date. An
// empty value means "no bound"; a malformed value is a client error rather than
// a silent lexical mis-compare against stored dates.
func dateParam(c fiber.Ctx, name string) (string, error) {
	v := c.Query(name)
	if v == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", fmt.Errorf("%s must be YYYY-MM-DD: %w", name, errs.ErrInvalidInput)
	}
	return v, nil
}

// writeServiceError maps a service error to the real HTTP status it deserves.
// These routes sit behind RequireSession, so there's nothing left to hide by
// collapsing every failure into a 404.
func (h *Handler) writeServiceError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, errs.ErrInvalidInput):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, errs.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not found"})
	case errors.Is(err, errs.ErrConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "conflict"})
	default:
		h.logInternalError(err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}
}

func (h *Handler) logInternalError(err error) {
	if h.Logger == nil {
		return
	}
	h.Logger.WithField("error", err.Error()).Error(types.MsgGoalsHandlerFailed)
}
