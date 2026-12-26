//go:build integration

package goals_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/goals"
	"github.com/noirrs/fortis-one-backend/internal/modules/goals/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkInst(ctx context.Context, t *testing.T, repo goals.HabitInstanceRepository, habit uuid.UUID, date string, status domain.Status) *models.HabitInstance {
	t.Helper()
	m := &models.HabitInstance{HabitID: habit, Name: "Meditate"}
	m.Date = date
	m.Status = status
	hid := habit
	m.TemplateID = &hid
	m.BeforeCreate()
	if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: habit, Date: date}, m); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	return m
}

func TestHabitInstanceRepo_DeleteFutureByHabit_SkipsDone_AndSetStatus(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "goals_hinst")
	repo := goals.NewHabitInstanceRepository(db, nil)
	habit := uuid.New()
	mkInst(ctx, t, repo, habit, "2026-06-01", domain.StatusDone)
	pending := mkInst(ctx, t, repo, habit, "2026-06-02", domain.StatusPending)

	if err := repo.DeleteFutureByHabit(ctx, habit, "2026-06-02"); err != nil {
		t.Fatalf("delete future: %v", err)
	}
	got, _ := repo.List(ctx, goals.HabitInstanceQuery{HabitID: &habit})
	if len(got) != 1 || got[0].Date != "2026-06-01" {
		t.Fatalf("want only the done 2026-06-01 instance, got %+v", got)
	}

	// re-create a pending one and mark done
	pending = mkInst(ctx, t, repo, habit, "2026-06-03", domain.StatusPending)
	if err := repo.SetStatus(ctx, pending.UUID, domain.StatusDone, nil); err != nil {
		t.Fatalf("set status: %v", err)
	}
	after, _ := repo.GetByUUID(ctx, pending.UUID)
	if after.Status != domain.StatusDone {
		t.Fatalf("status not set done: %+v", after)
	}
}
