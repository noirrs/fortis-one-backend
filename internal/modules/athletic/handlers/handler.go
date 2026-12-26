// Package handlers exposes the Athletic module's HTTP layer: training programs
// and instances, personal records, injuries, and the discipline index. Session
// auth is injected (RequireSession) in bootstrap, not a dependency here.
package handlers

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// TrainingSvc is the subset of *athletic.TrainingService the HTTP layer uses.
type TrainingSvc interface {
	CreateProgram(ctx context.Context, p *models.TrainingProgram) error
	GetProgram(ctx context.Context, id uuid.UUID) (*models.TrainingProgram, error)
	ListPrograms(ctx context.Context, activeOnly bool) ([]*models.TrainingProgram, error)
	UpdateProgram(ctx context.Context, id uuid.UUID, req athletic.UpdateProgramReq) (*models.TrainingProgram, error)
	DeleteProgram(ctx context.Context, id uuid.UUID) error
	AddPoolCategory(ctx context.Context, id uuid.UUID, category string, exercises []string) error
	AddPoolExercise(ctx context.Context, id uuid.UUID, category, name string) error
	DeletePoolCategory(ctx context.Context, id uuid.UUID, category string) error
	ListInstances(ctx context.Context, q athletic.InstanceQuery) ([]*models.TrainingInstance, error)
	GetInstance(ctx context.Context, id uuid.UUID) (*models.TrainingInstance, error)
	LogInstance(ctx context.Context, id uuid.UUID, actual *int, rpe *int, notes string) (*models.TrainingInstance, error)
	SetInstanceStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.TrainingInstance, error)
}

// PRSvc is the subset of *athletic.PRService the HTTP layer uses.
type PRSvc interface {
	Create(ctx context.Context, r *models.PersonalRecord) error
	Get(ctx context.Context, id uuid.UUID) (*models.PersonalRecord, error)
	List(ctx context.Context, kind string) ([]*models.PersonalRecord, error)
	Update(ctx context.Context, id uuid.UUID, req athletic.UpdatePRReq) (*models.PersonalRecord, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// InjurySvc is the subset of *athletic.InjuryService the HTTP layer uses.
type InjurySvc interface {
	Create(ctx context.Context, i *models.Injury) error
	Get(ctx context.Context, id uuid.UUID) (*models.Injury, error)
	List(ctx context.Context, status string) ([]*models.Injury, error)
	Update(ctx context.Context, id uuid.UUID, req athletic.UpdateInjuryReq) (*models.Injury, error)
	Delete(ctx context.Context, id uuid.UUID) error
	AppendUpdate(ctx context.Context, id uuid.UUID, u models.InjuryUpdate) error
}

// DisciplineSvc is the subset of *athletic.DisciplineService the HTTP layer uses.
type DisciplineSvc interface {
	Range(ctx context.Context, from, to string) ([]athletic.DisciplineEntry, error)
}

// compile-time assertions that the real services satisfy the interfaces.
var (
	_ TrainingSvc   = (*athletic.TrainingService)(nil)
	_ PRSvc         = (*athletic.PRService)(nil)
	_ InjurySvc     = (*athletic.InjuryService)(nil)
	_ DisciplineSvc = (*athletic.DisciplineService)(nil)
)

// Handler holds the Athletic HTTP dependencies.
type Handler struct {
	Training   TrainingSvc
	PRs        PRSvc
	Injuries   InjurySvc
	Discipline DisciplineSvc
	Logger     *logging.Logger
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	return uuid.Parse(c.Params("id"))
}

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
	h.Logger.WithField("error", err.Error()).Error(types.MsgServiceError)
}
