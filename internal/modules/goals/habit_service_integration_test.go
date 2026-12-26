//go:build integration

package goals_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

// fixedClock pins "now" so materialization and streak math are deterministic.
func fixedClock(t time.Time) func() time.Time { return func() time.Time { return t } }

func newHabitSvc(t *testing.T, name string, now time.Time) (*goals.HabitService, goals.HabitRepository, goals.HabitInstanceRepository) {
	t.Helper()
	db := testutil.StartMongo(t, name)
	hRepo := goals.NewHabitRepository(db, nil)
	iRepo := goals.NewHabitInstanceRepository(db, nil)
	svc := goals.NewHabitService(hRepo, iRepo, time.UTC, nil)
	svc.SetNow(fixedClock(now))
	return svc, hRepo, iRepo
}

func dailyHabit(name string) *models.Habit {
	h := &models.Habit{Name: name, Category: "wellbeing"}
	h.Active = true
	h.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	return h
}

func TestHabitService_CreateMaterializeEditHistory(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC) // 10:00 > default cutoff 2 => effectiveToday = 2026-06-01
	svc, _, _ := newHabitSvc(t, "goals_hsvc", now)

	h := dailyHabit("Meditate")
	if err := svc.CreateHabit(ctx, h); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Materialized over (horizon, today+30] = (2026-05-31, 2026-07-01] => 31 daily instances.
	insts, err := svc.ListInstances(ctx, goals.HabitInstanceQuery{HabitID: &h.UUID})
	if err != nil {
		t.Fatalf("list instances: %v", err)
	}
	if len(insts) != 31 {
		t.Fatalf("want 31 materialized instances, got %d", len(insts))
	}
	if insts[0].Date != "2026-06-01" || insts[len(insts)-1].Date != "2026-07-01" {
		t.Fatalf("window endpoints wrong: first=%s last=%s", insts[0].Date, insts[len(insts)-1].Date)
	}

	// Check in for today.
	if _, err := svc.SetInstanceStatus(ctx, insts[0].UUID, domain.StatusDone); err != nil {
		t.Fatalf("set status: %v", err)
	}

	// in_progress is meaningless for a habit check-in — the service rejects it.
	if _, err := svc.SetInstanceStatus(ctx, insts[1].UUID, domain.StatusInProgress); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("in_progress should be rejected with ErrInvalidInput, got %v", err)
	}

	// Derived stats via list + history.
	views, err := svc.ListHabits(ctx, true)
	if err != nil {
		t.Fatalf("list habits: %v", err)
	}
	if len(views) != 1 || views[0].Streak != 1 || !views[0].CompletedToday || views[0].BestStreak != 1 {
		t.Fatalf("view stats wrong: %+v", views[0])
	}

	hist, err := svc.History(ctx, h.UUID, "2026-06-01", "2026-07-01")
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	// Only 2026-06-01 has come due (today, done); the 30 future pending
	// instances must NOT count as misses => 1/1 = 100%, not 1/31.
	if hist.Streak != 1 || hist.BestStreak != 1 || hist.Adherence != 100 {
		t.Fatalf("history stats wrong: %+v", hist)
	}

	// Edit (description only) regenerates future instances but preserves the done one.
	desc := "mindfulness, 10 min"
	if _, err := svc.UpdateHabit(ctx, h.UUID, goals.UpdateHabitReq{Description: &desc}); err != nil {
		t.Fatalf("update: %v", err)
	}
	after, err := svc.ListInstances(ctx, goals.HabitInstanceQuery{HabitID: &h.UUID})
	if err != nil {
		t.Fatalf("list after edit: %v", err)
	}
	if len(after) != 31 {
		t.Fatalf("want 31 instances after edit, got %d", len(after))
	}
	if after[0].Date != "2026-06-01" || after[0].Status != domain.StatusDone {
		t.Fatalf("done instance not preserved across edit: %+v", after[0])
	}
}

func TestHabitService_TwoHabitsIndependent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	svc, _, _ := newHabitSvc(t, "goals_hsvc2", now)

	a := dailyHabit("Meditate")
	b := dailyHabit("Stretch")
	if err := svc.CreateHabit(ctx, a); err != nil {
		t.Fatalf("create a: %v", err)
	}
	if err := svc.CreateHabit(ctx, b); err != nil {
		t.Fatalf("create b: %v", err)
	}

	// Complete only A's today.
	aInsts, _ := svc.ListInstances(ctx, goals.HabitInstanceQuery{HabitID: &a.UUID})
	if _, err := svc.SetInstanceStatus(ctx, aInsts[0].UUID, domain.StatusDone); err != nil {
		t.Fatalf("set status a: %v", err)
	}

	ha, err := svc.History(ctx, a.UUID, "2026-06-01", "2026-07-01")
	if err != nil {
		t.Fatalf("history a: %v", err)
	}
	hb, err := svc.History(ctx, b.UUID, "2026-06-01", "2026-07-01")
	if err != nil {
		t.Fatalf("history b: %v", err)
	}
	if ha.Streak != 1 {
		t.Fatalf("A streak want 1, got %d", ha.Streak)
	}
	if hb.Streak != 0 || hb.BestStreak != 0 {
		t.Fatalf("B should be untouched, got streak=%d best=%d", hb.Streak, hb.BestStreak)
	}

	// Batch ListHabits must derive each habit's stats correctly (one query,
	// grouped in memory): A completed today, B not.
	views, err := svc.ListHabits(ctx, true)
	if err != nil {
		t.Fatalf("list habits: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("want 2 views, got %d", len(views))
	}
	byName := map[string]goals.HabitView{}
	for _, v := range views {
		byName[v.Name] = v
	}
	if byName["Meditate"].Streak != 1 || !byName["Meditate"].CompletedToday {
		t.Fatalf("A view wrong: %+v", byName["Meditate"])
	}
	if byName["Stretch"].Streak != 0 || byName["Stretch"].CompletedToday {
		t.Fatalf("B view wrong: %+v", byName["Stretch"])
	}
}
