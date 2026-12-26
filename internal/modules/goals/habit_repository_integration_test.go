//go:build integration

package goals_test

import (
	"context"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkHabit(active bool) *models.Habit {
	h := &models.Habit{Name: "Meditate", Category: "wellbeing", StreakCutoffHour: 2}
	h.Active = active
	h.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	h.BeforeCreate()
	return h
}

func TestHabitRepo_CRUD_ListActive(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "goals_habit")
	repo := goals.NewHabitRepository(db, nil)

	a, b := mkHabit(true), mkHabit(false)
	if err := repo.Create(ctx, a); err != nil {
		t.Fatalf("create a: %v", err)
	}
	if err := repo.Create(ctx, b); err != nil {
		t.Fatalf("create b: %v", err)
	}
	active, _ := repo.ListActive(ctx)
	if len(active) != 1 || active[0].UUID != a.UUID {
		t.Fatalf("ListActive should return only the active habit, got %d", len(active))
	}
	if err := repo.Deactivate(ctx, a.UUID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if err := repo.SetHorizon(ctx, a.UUID, "2026-07-01"); err != nil {
		t.Fatalf("set horizon: %v", err)
	}
	got, _ := repo.GetByUUID(ctx, a.UUID)
	if got.Active || got.HorizonDate != "2026-07-01" {
		t.Fatalf("deactivate/horizon not persisted: %+v", got)
	}
	if err := repo.Delete(ctx, a.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if gone, _ := repo.GetByUUID(ctx, a.UUID); gone != nil {
		t.Fatalf("habit should be deleted")
	}
}
