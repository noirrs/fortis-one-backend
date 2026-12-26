package athletic

import (
	"context"

	"github.com/noirrs/fortis-one-backend/internal/core/scheduler"
)

type materializeJob struct{ svc *TrainingService }

// NewMaterializeJob returns the nightly job that materializes the active
// training program forward.
func NewMaterializeJob(s *TrainingService) scheduler.Job { return &materializeJob{svc: s} }
func (j *materializeJob) Name() string                   { return "training-materialize" }
func (j *materializeJob) Run(ctx context.Context, today string) error {
	return j.svc.MaterializeActive(ctx, today)
}
