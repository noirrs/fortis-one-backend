package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type recordJob struct {
	mu   sync.Mutex
	name string
	days []string
	fail bool
}

func (j *recordJob) Name() string { return j.name }
func (j *recordJob) Run(_ context.Context, today string) error {
	j.mu.Lock()
	j.days = append(j.days, today)
	j.mu.Unlock()
	if j.fail {
		return errors.New("boom")
	}
	return nil
}

func TestRunOnce_RunsAllJobsWithBaseTZDate(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	// 03:30 UTC on Mar 10 == 22:30 Mar 9 in New York (EST, UTC-5) -> "today" must be Mar 9.
	clk := fixedClock{t: time.Date(2026, 3, 10, 3, 30, 0, 0, time.UTC)}
	a := &recordJob{name: "a"}
	b := &recordJob{name: "b", fail: true} // failing job must NOT stop the other
	r := NewRunner(clk, loc, 2, nil)
	r.Register(a)
	r.Register(b)

	r.RunOnce(context.Background())

	if len(a.days) != 1 || a.days[0] != "2026-03-09" {
		t.Errorf("job a today: got %v want [2026-03-09]", a.days)
	}
	if len(b.days) != 1 {
		t.Errorf("failing job b should still have run once, got %v", b.days)
	}
}

func TestNextFire(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	// now = 01:00 New York, hour=2 -> fire today at 02:00.
	now := time.Date(2026, 3, 10, 1, 0, 0, 0, loc)
	got := nextFire(now, loc, 2)
	want := time.Date(2026, 3, 10, 2, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("before hour: got %v want %v", got, want)
	}

	// now = 03:00 New York, hour=2 -> already past, fire tomorrow at 02:00.
	now2 := time.Date(2026, 3, 10, 3, 0, 0, 0, loc)
	got2 := nextFire(now2, loc, 2)
	want2 := time.Date(2026, 3, 11, 2, 0, 0, 0, loc)
	if !got2.Equal(want2) {
		t.Errorf("after hour: got %v want %v", got2, want2)
	}
}
