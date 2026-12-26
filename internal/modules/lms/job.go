package lms

import (
	"context"

	"github.com/noirrs/fortis-one-backend/internal/core/scheduler"
)

type syncJob struct{ svc *SyncService }

// NewSyncJob returns the nightly scheduler.Job that syncs every approved LMS
// course. It reuses SyncAll, so one course failing never aborts the others.
func NewSyncJob(svc *SyncService) scheduler.Job { return &syncJob{svc: svc} }

func (j *syncJob) Name() string { return "lms-sync" }

func (j *syncJob) Run(ctx context.Context, _ string) error {
	_, err := j.svc.SyncAll(ctx)
	return err
}
