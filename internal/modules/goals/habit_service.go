package goals

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

// DefaultStreakCutoffHour is the grace-hour applied when a habit is created
// without an explicit StreakCutoffHour. The default lives at the API boundary
// (the handler), which can tell "unspecified" from an explicit 0 ("no grace,
// strict midnight") via a pointer field; the service trusts whatever value it
// is handed. Validate still bounds it to 0..23.
const DefaultStreakCutoffHour = 2

// HabitView is a Habit decorated with its derived stats for the list endpoint.
type HabitView struct {
	*models.Habit
	Streak         int  `json:"streak"`
	BestStreak     int  `json:"bestStreak"`
	CompletedToday bool `json:"completedToday"`
}

// HabitHistory is the /habits/:id/history response.
type HabitHistory struct {
	Items      []*models.HabitInstance `json:"items"`
	Streak     int                     `json:"streak"`
	BestStreak int                     `json:"bestStreak"`
	Adherence  int                     `json:"adherence"`
}

// UpdateHabitReq is a partial update; nil fields are left unchanged.
type UpdateHabitReq struct {
	Name             *string
	Description      *string
	Category         *string
	Active           *bool
	StreakCutoffHour *int
	Recurrence       *recurrence.Rule
}

type HabitService struct {
	habits    HabitRepository
	instances HabitInstanceRepository
	logger    *logging.Logger
	now       func() time.Time
	loc       *time.Location
}

func NewHabitService(habits HabitRepository, instances HabitInstanceRepository, loc *time.Location, logger *logging.Logger) *HabitService {
	if loc == nil {
		loc = time.UTC
	}
	return &HabitService{habits: habits, instances: instances, logger: logger, now: time.Now, loc: loc}
}

func (s *HabitService) SetNow(f func() time.Time) { s.now = f }

func (s *HabitService) today() string { return s.now().In(s.loc).Format(statsLayout) }

func habitDayBefore(d string) string {
	t, err := time.Parse(statsLayout, d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, -1).Format(statsLayout)
}

func (s *HabitService) log(msg types.LogMessage, fields map[string]any) {
	if s.logger != nil {
		s.logger.Log(types.Info, msg, fields)
	}
}

// --- habits ------------------------------------------------------------------

func (s *HabitService) CreateHabit(ctx context.Context, h *models.Habit) error {
	if err := h.Validate(); err != nil {
		return err
	}
	today := s.today()
	h.HorizonDate = habitDayBefore(today)
	if err := s.habits.Create(ctx, h); err != nil {
		return err
	}
	s.log(types.MsgHabitCreated, map[string]any{"habitId": h.UUID, "active": h.Active})
	if h.Active {
		if err := s.materialize(ctx, h, today); err != nil {
			return err
		}
	}
	return nil
}

func (s *HabitService) GetHabit(ctx context.Context, id uuid.UUID) (*models.Habit, error) {
	h, err := s.habits.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if h == nil {
		return nil, errs.ErrNotFound
	}
	return h, nil
}

// ListHabits returns each habit decorated with its derived streak/bestStreak/
// completedToday. All instances for the listed habits are fetched in a single
// query and grouped in memory — not one List per habit.
func (s *HabitService) ListHabits(ctx context.Context, activeOnly bool) ([]HabitView, error) {
	hs, err := s.habits.List(ctx, activeOnly)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(hs))
	for _, h := range hs {
		ids = append(ids, h.UUID)
	}
	all, err := s.instances.ListByHabits(ctx, ids)
	if err != nil {
		return nil, err
	}
	// Grouping preserves the repo's global date-ascending order within each
	// habit, which HabitStats requires.
	byHabit := make(map[uuid.UUID][]InstanceRef, len(hs))
	for _, m := range all {
		byHabit[m.HabitID] = append(byHabit[m.HabitID], InstanceRef{Date: m.Date, Done: m.Status == domain.StatusDone})
	}
	now := s.now().In(s.loc)
	out := make([]HabitView, 0, len(hs))
	for _, h := range hs {
		streak, best, today := HabitStats(byHabit[h.UUID], EffectiveToday(now, h.StreakCutoffHour))
		out = append(out, HabitView{Habit: h, Streak: streak, BestStreak: best, CompletedToday: today})
	}
	return out, nil
}

// GetHabitView returns a single habit decorated with its derived stats — the
// same shape list rows carry, so a single-habit fetch isn't missing
// streak/bestStreak/completedToday.
func (s *HabitService) GetHabitView(ctx context.Context, id uuid.UUID) (*HabitView, error) {
	h, err := s.GetHabit(ctx, id)
	if err != nil {
		return nil, err
	}
	streak, best, today, err := s.statsFor(ctx, h)
	if err != nil {
		return nil, err
	}
	return &HabitView{Habit: h, Streak: streak, BestStreak: best, CompletedToday: today}, nil
}

func (s *HabitService) UpdateHabit(ctx context.Context, id uuid.UUID, req UpdateHabitReq) (*models.Habit, error) {
	h, err := s.GetHabit(ctx, id)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		h.Name = *req.Name
	}
	if req.Description != nil {
		h.Description = *req.Description
	}
	if req.Category != nil {
		h.Category = *req.Category
	}
	if req.Active != nil {
		h.Active = *req.Active
	}
	if req.StreakCutoffHour != nil {
		h.StreakCutoffHour = *req.StreakCutoffHour
	}
	if req.Recurrence != nil {
		h.Recurrence = *req.Recurrence
	}
	if err := h.Validate(); err != nil {
		return nil, err
	}
	today := s.today()
	// reset horizon BEFORE re-materializing (else from>target refills nothing)
	h.HorizonDate = habitDayBefore(today)
	if err := s.habits.Update(ctx, h); err != nil {
		return nil, err
	}
	if err := s.instances.DeleteFutureByHabit(ctx, id, today); err != nil {
		return nil, err
	}
	if h.Active {
		if err := s.materialize(ctx, h, today); err != nil {
			return nil, err
		}
	}
	s.log(types.MsgHabitUpdated, map[string]any{"habitId": id, "active": h.Active})
	return s.GetHabit(ctx, id)
}

func (s *HabitService) DeleteHabit(ctx context.Context, id uuid.UUID) error {
	if err := s.habits.Delete(ctx, id); err != nil {
		return err
	}
	if err := s.instances.DeleteFutureByHabit(ctx, id, s.today()); err != nil {
		return err
	}
	s.log(types.MsgHabitDeleted, map[string]any{"habitId": id})
	return nil
}

func (s *HabitService) materialize(ctx context.Context, h *models.Habit, today string) error {
	newHorizon, err := MaterializeHabit(ctx, s.instances, h, today, defaultHabitHorizonDays)
	if err != nil {
		return err
	}
	if err := s.habits.SetHorizon(ctx, h.UUID, newHorizon); err != nil {
		return err
	}
	s.log(types.MsgHabitMaterializeRun, map[string]any{"habitId": h.UUID, "horizon": newHorizon})
	return nil
}

// MaterializeActiveHabits materializes every active habit forward (nightly job + boot).
func (s *HabitService) MaterializeActiveHabits(ctx context.Context, today string) error {
	active, err := s.habits.ListActive(ctx)
	if err != nil {
		return err
	}
	for _, h := range active {
		if err := s.materialize(ctx, h, today); err != nil {
			return err
		}
	}
	return nil
}

// --- instances & derived stats ----------------------------------------------

func (s *HabitService) ListInstances(ctx context.Context, q HabitInstanceQuery) ([]*models.HabitInstance, error) {
	return s.instances.List(ctx, q)
}

func (s *HabitService) SetInstanceStatus(ctx context.Context, id uuid.UUID, status domain.Status) (*models.HabitInstance, error) {
	// A habit check-in is only ever done / skipped / undone (pending).
	// in_progress is a valid domain.Status but meaningless for a habit, so it's
	// rejected here rather than silently stored.
	switch status {
	case domain.StatusDone, domain.StatusSkipped, domain.StatusPending:
	default:
		return nil, fmt.Errorf("status %q not valid for a habit check-in (want done, skipped, or pending): %w", status, errs.ErrInvalidInput)
	}
	var completedAt *time.Time
	if status == domain.StatusDone {
		now := s.now().In(s.loc)
		completedAt = &now
	}
	if err := s.instances.SetStatus(ctx, id, status, completedAt); err != nil {
		return nil, err
	}
	s.log(types.MsgHabitInstanceStatusSet, map[string]any{"instanceId": id, "status": status})
	m, err := s.instances.GetByUUID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errs.ErrNotFound
	}
	return m, nil
}

// History returns the habit's instances within [from,to] plus derived streak/
// bestStreak (over ALL history) and adherence (over the window).
func (s *HabitService) History(ctx context.Context, habitID uuid.UUID, from, to string) (*HabitHistory, error) {
	h, err := s.GetHabit(ctx, habitID)
	if err != nil {
		return nil, err
	}
	streak, best, _, err := s.statsFor(ctx, h)
	if err != nil {
		return nil, err
	}
	windowed, err := s.instances.List(ctx, HabitInstanceQuery{HabitID: &habitID, From: from, To: to})
	if err != nil {
		return nil, err
	}
	// Adherence counts only instances that have come due as of effectiveToday —
	// the future `pending` instances materialized ahead must not count as misses.
	eff := EffectiveToday(s.now().In(s.loc), h.StreakCutoffHour)
	return &HabitHistory{Items: windowed, Streak: streak, BestStreak: best, Adherence: AdherenceAsOf(toRefs(windowed), eff)}, nil
}

// statsFor derives streak/bestStreak/completedToday over a habit's FULL instance
// history (sorted ascending by the repo).
func (s *HabitService) statsFor(ctx context.Context, h *models.Habit) (streak, best int, completedToday bool, err error) {
	all, err := s.instances.List(ctx, HabitInstanceQuery{HabitID: &h.UUID})
	if err != nil {
		return 0, 0, false, err
	}
	eff := EffectiveToday(s.now().In(s.loc), h.StreakCutoffHour)
	streak, best, completedToday = HabitStats(toRefs(all), eff)
	return streak, best, completedToday, nil
}

func toRefs(instances []*models.HabitInstance) []InstanceRef {
	out := make([]InstanceRef, 0, len(instances))
	for _, m := range instances {
		out = append(out, InstanceRef{Date: m.Date, Done: m.Status == domain.StatusDone})
	}
	return out
}
