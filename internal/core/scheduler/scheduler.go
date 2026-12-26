// Package scheduler runs registered Jobs once per day at a configured local hour.
// time.Timer-based, no cron dependency; the Clock is injectable for tests.
package scheduler

import (
	"context"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/logging"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
)

const dateLayout = "2006-01-02"

// Job is a unit of nightly work. `today` is the base-timezone calendar date.
type Job interface {
	Name() string
	Run(ctx context.Context, today string) error
}

// Clock is injectable so tests can pin "now".
type Clock interface{ Now() time.Time }

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// SystemClock returns the real wall-clock.
func SystemClock() Clock { return systemClock{} }

type Runner struct {
	clock  Clock
	loc    *time.Location
	hour   int
	jobs   []Job
	logger *logging.Logger
}

func NewRunner(clock Clock, loc *time.Location, hour int, logger *logging.Logger) *Runner {
	return &Runner{clock: clock, loc: loc, hour: hour, logger: logger}
}

func (r *Runner) Register(j Job) { r.jobs = append(r.jobs, j) }

// RunOnce runs every registered job once with the current base-tz date. A job
// error is logged and skipped; it never stops the others.
func (r *Runner) RunOnce(ctx context.Context) {
	today := r.clock.Now().In(r.loc).Format(dateLayout)
	for _, j := range r.jobs {
		r.log(types.MsgJobStarted, j.Name(), today, nil)
		if err := j.Run(ctx, today); err != nil {
			r.log(types.MsgJobFailed, j.Name(), today, err)
			continue
		}
		r.log(types.MsgJobCompleted, j.Name(), today, nil)
	}
}

// Start blocks, firing RunOnce each day at the configured hour until ctx is done.
func (r *Runner) Start(ctx context.Context) {
	for {
		next := nextFire(r.clock.Now().In(r.loc), r.loc, r.hour)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			r.RunOnce(ctx)
		}
	}
}

// nextFire returns the next instant at `hour:00` local time strictly after now.
func nextFire(now time.Time, loc *time.Location, hour int) time.Time {
	n := now.In(loc)
	fire := time.Date(n.Year(), n.Month(), n.Day(), hour, 0, 0, 0, loc)
	if !fire.After(n) {
		fire = fire.AddDate(0, 0, 1)
	}
	return fire
}

func (r *Runner) log(msg types.LogMessage, job, today string, err error) {
	if r.logger == nil {
		return
	}
	fields := map[string]any{"job": job, "today": today}
	if err != nil {
		fields["error"] = err.Error()
	}
	switch msg {
	case types.MsgJobFailed:
		r.logger.Error(msg, fields)
	default:
		r.logger.Info(msg, fields)
	}
}
