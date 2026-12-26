//go:build integration

package goals_test

import (
	"context"
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newGoalSvc(t *testing.T, db string) *goals.GoalService {
	t.Helper()
	d := testutil.StartMongo(t, db)
	return goals.NewGoalService(goals.NewGoalRepository(d, nil), nil)
}

func TestGoalService_CRUD_AndStats(t *testing.T) {
	ctx := context.Background()
	svc := newGoalSvc(t, "goals_crud")

	mk := func(title string, status models.GoalStatus, cat string) *models.Goal {
		return &models.Goal{Title: title, Status: status, Category: cat, Progress: 10}
	}
	for _, g := range []*models.Goal{
		mk("A", "on-track", "fitness"), mk("B", "on-track", "career"), mk("C", "at-risk", "fitness"),
	} {
		if err := svc.Create(ctx, g); err != nil {
			t.Fatalf("create %s: %v", g.Title, err)
		}
	}

	items, stats, err := svc.List(ctx, goals.GoalQuery{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("want 3 goals, got %d", len(items))
	}
	if stats.ByStatus["on-track"] != 2 || stats.ByStatus["at-risk"] != 1 {
		t.Fatalf("byStatus wrong: %+v", stats.ByStatus)
	}
	if stats.ByCategory["fitness"] != 2 || stats.ByCategory["career"] != 1 {
		t.Fatalf("byCategory wrong: %+v", stats.ByCategory)
	}

	// filter by status
	onTrack, _, _ := svc.List(ctx, goals.GoalQuery{Status: "on-track"})
	if len(onTrack) != 2 {
		t.Fatalf("status filter: want 2 got %d", len(onTrack))
	}

	// update progress, then delete
	prog := 90
	g0 := items[0]
	if _, err := svc.Update(ctx, g0.UUID, goals.UpdateGoalReq{Progress: &prog}); err != nil {
		t.Fatalf("update: %v", err)
	}
	reload, _ := svc.Get(ctx, g0.UUID)
	if reload.Progress != 90 {
		t.Fatalf("progress not updated: %d", reload.Progress)
	}
	if err := svc.Delete(ctx, g0.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.Get(ctx, g0.UUID); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}
