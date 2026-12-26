package logistics

import (
	"context"

	"github.com/noirrs/fortis-one-backend/internal/core/scheduler"
)

type materializeJob struct{ svc *GroundOpsService }

func NewMaterializeJob(s *GroundOpsService) scheduler.Job { return &materializeJob{svc: s} }
func (j *materializeJob) Name() string                    { return "groundops-materialize" }
func (j *materializeJob) Run(ctx context.Context, today string) error {
	return j.svc.MaterializeAll(ctx, today)
}
