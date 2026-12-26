package athletic

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// TrainingService owns training programs, their materialized instances, the
// per-program exercise pool, and post-session logging.
type TrainingService struct {
	programs  ProgramRepository
	instances InstanceRepository
	logger    *logging.Logger
	now       func() time.Time
	loc       *time.Location
}

func NewTrainingService(programs ProgramRepository, instances InstanceRepository, loc *time.Location, logger *logging.Logger) *TrainingService {
	if loc == nil {
		loc = time.UTC
	}
	return &TrainingService{programs: programs, instances: instances, logger: logger, now: time.Now, loc: loc}
}

func (s *TrainingService) SetNow(f func() time.Time) { s.now = f }

func (s *TrainingService) today() string { return s.now().In(s.loc).Format(dateLayout) }

func dayBefore(d string) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, -1).Format(dateLayout)
}

func (s *TrainingService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// UpdateProgramReq is a partial update; nil fields are left unchanged.
type UpdateProgramReq struct {
	Name         *string
	Active       *bool
	Sessions     *[]models.SessionDef
	Week         *[]models.DayPlan
	ExercisePool *[]models.PoolCategory
}

// --- programs ----------------------------------------------------------------

func (s *TrainingService) CreateProgram(ctx context.Context, p *models.TrainingProgram) error {
	p.EnsureIDs()
	if err := p.Validate(); err != nil {
		return err
	}
	today := s.today()
	p.HorizonDate = dayBefore(today) // so the first materialize covers [today, target]
	if p.Active {
		if err := s.deactivateOthers(ctx, uuid.Nil, today); err != nil {
			return err
		}
	}
	if err := s.programs.Create(ctx, p); err != nil {
		return err
	}
	s.log(types.MsgTrainingProgramCreated, map[string]any{"programId": p.UUID, "active": p.Active})
	if p.Active {
		if err := s.MaterializeActive(ctx, today); err != nil {
			return err
		}
	}
	return nil
}

func (s *TrainingService) GetProgram(ctx context.Context, id uuid.UUID) (*models.TrainingProgram, error) {
	p, err := s.programs.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errs.ErrNotFound
	}
	return p, nil
}

func (s *TrainingService) ListPrograms(ctx context.Context, activeOnly bool) ([]*models.TrainingProgram, error) {
	return s.programs.List(ctx, activeOnly)
}

func (s *TrainingService) UpdateProgram(ctx context.Context, id uuid.UUID, req UpdateProgramReq) (*models.TrainingProgram, error) {
	p, err := s.GetProgram(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Sessions != nil {
		p.Sessions = *req.Sessions
	}
	if req.Week != nil {
		p.Week = *req.Week
	}
	if req.ExercisePool != nil {
		p.ExercisePool = *req.ExercisePool
	}
	desiredActive := p.Active
	if req.Active != nil {
		desiredActive = *req.Active
	}
	p.EnsureIDs()
	if err := p.Validate(); err != nil {
		return nil, err
	}

	today := s.today()
	if desiredActive {
		if err := s.deactivateOthers(ctx, id, today); err != nil {
			return nil, err
		}
		p.Active = true
		// Reset the horizon so MaterializeActive re-expands from today: without
		// this, the stale horizon (today+N from the last run) makes the
		// materializer's from>target and the just-deleted future is never
		// refilled (mirrors Create and the logistics edit path).
		p.HorizonDate = dayBefore(today)
		if err := s.programs.Update(ctx, p); err != nil {
			return nil, err
		}
		// regenerate this program's future from the edited schedule
		if err := s.instances.DeleteFutureByProgram(ctx, id, today); err != nil {
			return nil, err
		}
		if err := s.MaterializeActive(ctx, today); err != nil {
			return nil, err
		}
	} else {
		p.Active = false
		if err := s.programs.Update(ctx, p); err != nil {
			return nil, err
		}
		if err := s.instances.DeleteFutureByProgram(ctx, id, today); err != nil {
			return nil, err
		}
		if err := s.programs.SetHorizon(ctx, id, dayBefore(today)); err != nil {
			return nil, err
		}
	}
	s.log(types.MsgTrainingProgramUpdated, map[string]any{"programId": id, "active": desiredActive})
	return s.GetProgram(ctx, id)
}

func (s *TrainingService) DeleteProgram(ctx context.Context, id uuid.UUID) error {
	if err := s.programs.Delete(ctx, id); err != nil {
		return err
	}
	// remove its future pending instances; past/done rows stay as history
	if err := s.instances.DeleteFutureByProgram(ctx, id, s.today()); err != nil {
		return err
	}
	s.log(types.MsgTrainingProgramDeleted, map[string]any{"programId": id})
	return nil
}

// deactivateOthers deactivates every active program except keepID, deleting its
// future instances and resetting its horizon so a later re-activation starts
// cleanly from today. keepID == uuid.Nil means "no survivor" (create path).
func (s *TrainingService) deactivateOthers(ctx context.Context, keepID uuid.UUID, today string) error {
	actives, err := s.programs.List(ctx, true)
	if err != nil {
		return err
	}
	for _, a := range actives {
		if a.UUID == keepID {
			continue
		}
		if err := s.instances.DeleteFutureByProgram(ctx, a.UUID, today); err != nil {
			return err
		}
		if err := s.programs.SetHorizon(ctx, a.UUID, dayBefore(today)); err != nil {
			return err
		}
	}
	// Clear active flags on everyone; the caller re-sets its own target active.
	if err := s.programs.DeactivateAll(ctx); err != nil {
		return err
	}
	return nil
}

// MaterializeActive expands the single active program's window and advances its
// horizon. No active program is a no-op.
func (s *TrainingService) MaterializeActive(ctx context.Context, today string) error {
	p, err := s.programs.GetActive(ctx)
	if err != nil {
		return err
	}
	if p == nil {
		return nil
	}
	newHorizon, err := Materialize(ctx, s.instances, p, today, defaultHorizonDays)
	if err != nil {
		return err
	}
	if err := s.programs.SetHorizon(ctx, p.UUID, newHorizon); err != nil {
		return err
	}
	s.log(types.MsgTrainingMaterializeRun, map[string]any{"programId": p.UUID, "horizon": newHorizon})
	return nil
}

// --- exercise pool -----------------------------------------------------------

func (s *TrainingService) AddPoolCategory(ctx context.Context, id uuid.UUID, category string, exercises []string) error {
	p, err := s.GetProgram(ctx, id)
	if err != nil {
		return err
	}
	cat := models.NormalizeType(category)
	if cat == "" {
		return fmt.Errorf("category empty: %w", errs.ErrInvalidInput)
	}
	for _, c := range p.ExercisePool {
		if c.Category == cat {
			return fmt.Errorf("category %q already exists: %w", cat, errs.ErrInvalidInput)
		}
	}
	p.ExercisePool = append(p.ExercisePool, models.PoolCategory{Category: cat, Exercises: exercises})
	return s.programs.Update(ctx, p)
}

func (s *TrainingService) AddPoolExercise(ctx context.Context, id uuid.UUID, category, name string) error {
	p, err := s.GetProgram(ctx, id)
	if err != nil {
		return err
	}
	cat := models.NormalizeType(category)
	for i := range p.ExercisePool {
		if p.ExercisePool[i].Category == cat {
			p.ExercisePool[i].Exercises = append(p.ExercisePool[i].Exercises, name)
			return s.programs.Update(ctx, p)
		}
	}
	return errs.ErrNotFound
}

func (s *TrainingService) DeletePoolCategory(ctx context.Context, id uuid.UUID, category string) error {
	p, err := s.GetProgram(ctx, id)
	if err != nil {
		return err
	}
	cat := models.NormalizeType(category)
	out := p.ExercisePool[:0]
	found := false
	for _, c := range p.ExercisePool {
		if c.Category == cat {
			found = true
			continue
		}
		out = append(out, c)
	}
	if !found {
		return errs.ErrNotFound
	}
	p.ExercisePool = out
	return s.programs.Update(ctx, p)
}

// --- instances ---------------------------------------------------------------

func (s *TrainingService) ListInstances(ctx context.Context, q InstanceQuery) ([]*models.TrainingInstance, error) {
	return s.instances.List(ctx, q)
}

func (s *TrainingService) GetInstance(ctx context.Context, id uuid.UUID) (*models.TrainingInstance, error) {
	m, err := s.instances.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

func (s *TrainingService) LogInstance(ctx context.Context, id uuid.UUID, actual *int, rpe *int, notes string) (*models.TrainingInstance, error) {
	if rpe != nil && (*rpe < 1 || *rpe > 10) {
		return nil, fmt.Errorf("rpe %d out of range 1..10: %w", *rpe, errs.ErrInvalidInput)
	}
	if actual != nil && *actual < 0 {
		return nil, fmt.Errorf("actualDuration negative: %w", errs.ErrInvalidInput)
	}
	now := s.now().In(s.loc)
	if err := s.instances.SetLog(ctx, id, actual, rpe, notes, &now); err != nil {
		return nil, err
	}
	s.log(types.MsgTrainingInstanceLogged, map[string]any{"instanceId": id})
	return s.GetInstance(ctx, id)
}

func (s *TrainingService) SetInstanceStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.TrainingInstance, error) {
	if !status.Valid() {
		return nil, fmt.Errorf("status %q invalid: %w", status, errs.ErrInvalidInput)
	}
	var completedAt *time.Time
	if status == domain.StatusDone {
		now := s.now().In(s.loc)
		completedAt = &now
	}
	if err := s.instances.SetStatus(ctx, id, status, completedAt); err != nil {
		return nil, err
	}
	s.log(types.MsgTrainingInstanceStatusSet, map[string]any{"instanceId": id, "status": status})
	return s.GetInstance(ctx, id)
}
