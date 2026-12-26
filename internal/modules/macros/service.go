package macros

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson"

	"github.com/noirrs/fortis-one-backend/internal/modules/macros/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const dateLayout = "2006-01-02"

// UpdateTemplateReq carries a partial update to the standing MacroTemplate
// singleton. A nil field means "leave unchanged".
type UpdateTemplateReq struct {
	TargetCalories   *int
	TargetProtein    *int
	TargetCarbs      *int
	TargetFat        *int
	TargetWaterMl    *int
	TargetSleepHours *float64
	TargetWeightKg   *float64
	Supplements      *[]models.Supplement
}

// SupplementToggle flips a single named supplement's Taken state on a day's
// MacroInstance.
type SupplementToggle struct {
	Name  string
	Taken bool
}

// LogReq carries a partial update to a day's MacroInstance. A nil field
// means "leave unchanged"; Supplements toggles are applied by name.
type LogReq struct {
	CurrentCalories   *int
	CurrentProtein    *int
	CurrentCarbs      *int
	CurrentFat        *int
	CurrentWaterMl    *int
	CurrentSleepHours *float64
	CurrentWeightKg   *float64
	BedTime           *string
	WakeTime          *string
	Supplements       []SupplementToggle
}

// MacroService owns the get-or-create standing MacroTemplate singleton and
// the lazily-materialized per-day MacroInstances, including the cascade of a
// template edit's new targets onto every future, not-yet-logged day.
type MacroService struct {
	repo   MacroRepository
	loc    *time.Location
	logger *logging.Logger
	now    func() time.Time
}

// NewMacroService wires a MacroService over the given repository.
func NewMacroService(repo MacroRepository, loc *time.Location, logger *logging.Logger) *MacroService {
	return &MacroService{
		repo:   repo,
		loc:    loc,
		logger: logger,
		now:    time.Now,
	}
}

// SetNow overrides the service's clock. Intended for tests only.
func (s *MacroService) SetNow(now func() time.Time) { s.now = now }

// today returns the current calendar date ("YYYY-MM-DD") in the service's
// base timezone.
func (s *MacroService) today() string {
	return s.now().In(s.loc).Format(dateLayout)
}

// toLogs converts a template's Supplement list into per-day SupplementLog
// entries, all initialized to not-taken.
func toLogs(supplements []models.Supplement) []models.SupplementLog {
	out := make([]models.SupplementLog, len(supplements))
	for i, sup := range supplements {
		out[i] = models.SupplementLog{Name: sup.Name, Timing: sup.Timing, Taken: false}
	}
	return out
}

// GetTemplate returns the single active MacroTemplate, get-or-create: on
// first use it creates a zeroed default (Active=true, no supplements) and
// persists it as the singleton. Race-safe: if two callers both try to
// materialize the singleton concurrently, the loser's insert conflicts on
// the partial unique `active` index and it falls back to fetching the
// winner's row.
func (s *MacroService) GetTemplate(ctx context.Context) (*models.MacroTemplate, error) {
	t, err := s.repo.GetActiveTemplate(ctx)
	if err != nil {
		return nil, err
	}
	if t != nil {
		return t, nil
	}

	t = &models.MacroTemplate{Active: true}
	if err := s.repo.CreateTemplate(ctx, t); err != nil {
		if errors.Is(err, errs.ErrConflict) {
			return s.repo.GetActiveTemplate(ctx)
		}
		return nil, err
	}

	return t, nil
}

// UpdateTemplate applies the non-nil fields of req onto the standing
// template, validates, persists, and cascades the new targets onto every
// future, not-yet-logged MacroInstance (logged days are protected — see
// MacroRepository.UpdateFutureUnloggedTargets).
func (s *MacroService) UpdateTemplate(ctx context.Context, req UpdateTemplateReq) (*models.MacroTemplate, error) {
	t, err := s.GetTemplate(ctx)
	if err != nil {
		return nil, err
	}

	if req.TargetCalories != nil {
		t.TargetCalories = *req.TargetCalories
	}
	if req.TargetProtein != nil {
		t.TargetProtein = *req.TargetProtein
	}
	if req.TargetCarbs != nil {
		t.TargetCarbs = *req.TargetCarbs
	}
	if req.TargetFat != nil {
		t.TargetFat = *req.TargetFat
	}
	if req.TargetWaterMl != nil {
		t.TargetWaterMl = *req.TargetWaterMl
	}
	if req.TargetSleepHours != nil {
		t.TargetSleepHours = *req.TargetSleepHours
	}
	if req.TargetWeightKg != nil {
		t.TargetWeightKg = *req.TargetWeightKg
	}
	if req.Supplements != nil {
		t.Supplements = *req.Supplements
	}

	if err := t.Validate(); err != nil {
		return nil, err
	}

	if err := s.repo.UpdateTemplate(ctx, t); err != nil {
		return nil, err
	}
	s.logger.WithField("templateUUID", t.UUID).Info(types.MsgMacroTemplateUpdated)

	snapshot := bson.M{
		"targetCalories":   t.TargetCalories,
		"targetProtein":    t.TargetProtein,
		"targetCarbs":      t.TargetCarbs,
		"targetFat":        t.TargetFat,
		"targetWaterMl":    t.TargetWaterMl,
		"targetSleepHours": t.TargetSleepHours,
		"targetWeightKg":   t.TargetWeightKg,
		"supplements":      toLogs(t.Supplements),
		"updated_at":       time.Now().UTC(),
	}
	if err := s.repo.UpdateFutureUnloggedTargets(ctx, s.today(), snapshot); err != nil {
		return nil, err
	}
	s.logger.WithField("templateUUID", t.UUID).Info(types.MsgMacroCascade)

	return t, nil
}

// GetTodayInstance lazily materializes today's MacroInstance from the
// standing template on first access, then returns the same instance on
// every subsequent call. Race-safe: if two callers both try to materialize
// "today" concurrently, the loser's insert conflicts on the unique date
// index and it falls back to fetching the winner's row.
func (s *MacroService) GetTodayInstance(ctx context.Context) (*models.MacroInstance, error) {
	today := s.today()

	inst, err := s.repo.GetInstanceByDate(ctx, today)
	if err != nil {
		return nil, err
	}
	if inst != nil {
		return inst, nil
	}

	tmpl, err := s.GetTemplate(ctx)
	if err != nil {
		return nil, err
	}

	inst = &models.MacroInstance{
		Date:             today,
		TargetCalories:   tmpl.TargetCalories,
		TargetProtein:    tmpl.TargetProtein,
		TargetCarbs:      tmpl.TargetCarbs,
		TargetFat:        tmpl.TargetFat,
		TargetWaterMl:    tmpl.TargetWaterMl,
		TargetSleepHours: tmpl.TargetSleepHours,
		TargetWeightKg:   tmpl.TargetWeightKg,
		Supplements:      toLogs(tmpl.Supplements),
	}

	if err := s.repo.InsertInstance(ctx, inst); err != nil {
		if errors.Is(err, errs.ErrConflict) {
			return s.repo.GetInstanceByDate(ctx, today)
		}
		return nil, err
	}

	s.logger.WithField("date", today).Info(types.MsgMacroInstanceCreated)

	return inst, nil
}

// ListInstances returns MacroInstances with date in [from, to]. limit is
// capped to a sane default/max (100/500) and a negative offset is clamped
// to 0.
func (s *MacroService) ListInstances(ctx context.Context, from, to string, limit, offset int) ([]*models.MacroInstance, error) {
	if _, err := time.Parse(dateLayout, from); err != nil {
		return nil, fmt.Errorf("%w: invalid 'from' date %q", errs.ErrInvalidInput, from)
	}
	if _, err := time.Parse(dateLayout, to); err != nil {
		return nil, fmt.Errorf("%w: invalid 'to' date %q", errs.ErrInvalidInput, to)
	}

	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	return s.repo.ListInstances(ctx, from, to, limit, offset)
}

// LogInstance applies the non-nil Current*/BedTime/WakeTime fields of req
// and any named supplement Taken toggles onto the MacroInstance identified
// by id, validates, and persists.
func (s *MacroService) LogInstance(ctx context.Context, id uuid.UUID, req LogReq) (*models.MacroInstance, error) {
	inst, err := s.repo.GetInstanceByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if inst == nil {
		return nil, errs.ErrNotFound
	}

	if req.CurrentCalories != nil {
		inst.CurrentCalories = *req.CurrentCalories
	}
	if req.CurrentProtein != nil {
		inst.CurrentProtein = *req.CurrentProtein
	}
	if req.CurrentCarbs != nil {
		inst.CurrentCarbs = *req.CurrentCarbs
	}
	if req.CurrentFat != nil {
		inst.CurrentFat = *req.CurrentFat
	}
	if req.CurrentWaterMl != nil {
		inst.CurrentWaterMl = *req.CurrentWaterMl
	}
	if req.CurrentSleepHours != nil {
		inst.CurrentSleepHours = *req.CurrentSleepHours
	}
	if req.CurrentWeightKg != nil {
		inst.CurrentWeightKg = *req.CurrentWeightKg
	}
	if req.BedTime != nil {
		inst.BedTime = req.BedTime
	}
	if req.WakeTime != nil {
		inst.WakeTime = req.WakeTime
	}

	for _, toggle := range req.Supplements {
		matched := false
		for i := range inst.Supplements {
			if inst.Supplements[i].Name == toggle.Name {
				inst.Supplements[i].Taken = toggle.Taken
				matched = true
			}
		}
		if !matched {
			return nil, fmt.Errorf("%w: unknown supplement %q", errs.ErrInvalidInput, toggle.Name)
		}
	}

	if err := inst.Validate(); err != nil {
		return nil, err
	}

	if err := s.repo.UpdateInstance(ctx, inst); err != nil {
		return nil, err
	}

	s.logger.WithField("instanceUUID", inst.UUID).Info(types.MsgMacroLogged)

	return inst, nil
}
