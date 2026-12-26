package goals

import (
	"context"

	"github.com/noirrs/fortis-one-backend/internal/core/scheduler"
)

type habitMaterializeJob struct{ svc *HabitService }

// NewHabitMaterializeJob returns the nightly job that materializes every active
// habit forward.
func NewHabitMaterializeJob(s *HabitService) scheduler.Job { return &habitMaterializeJob{svc: s} }
func (j *habitMaterializeJob) Name() string                { return "habit-materialize" }
func (j *habitMaterializeJob) Run(ctx context.Context, today string) error {
	return j.svc.MaterializeActiveHabits(ctx, today)
}
