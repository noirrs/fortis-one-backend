package academia

import (
	"context"

	"github.com/noirrs/fortis-one-backend/internal/core/scheduler"
)

type studyMaterializeJob struct{ svc *StudyService }

// NewStudyMaterializeJob returns the nightly job that materializes every active
// study block forward.
func NewStudyMaterializeJob(s *StudyService) scheduler.Job { return &studyMaterializeJob{svc: s} }
func (j *studyMaterializeJob) Name() string                { return "study-materialize" }
func (j *studyMaterializeJob) Run(ctx context.Context, today string) error {
	return j.svc.MaterializeActiveBlocks(ctx, today)
}
