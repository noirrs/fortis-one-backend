//go:build integration

package academia_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkBlock(active bool, courseID *uuid.UUID) *models.StudyBlock {
	b := &models.StudyBlock{Title: "Study", DurationMin: 60, CourseID: courseID}
	b.Active = active
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"MON"}, StartDate: "2026-06-01"}
	b.BeforeCreate()
	return b
}

func TestStudyBlockRepo_CRUD_ListActive_CourseFilter(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "acad_sblock")
	repo := academia.NewStudyBlockRepository(db, nil)

	course := uuid.New()
	a := mkBlock(true, &course)
	b := mkBlock(false, nil)
	if err := repo.Create(ctx, a); err != nil {
		t.Fatalf("create a: %v", err)
	}
	if err := repo.Create(ctx, b); err != nil {
		t.Fatalf("create b: %v", err)
	}

	active, _ := repo.ListActive(ctx)
	if len(active) != 1 || active[0].UUID != a.UUID {
		t.Fatalf("ListActive should return only the active block, got %d", len(active))
	}
	byCourse, _ := repo.List(ctx, false, academia.StudyBlockQuery{CourseID: &course})
	if len(byCourse) != 1 || byCourse[0].UUID != a.UUID {
		t.Fatalf("course filter failed, got %d", len(byCourse))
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
	gone, _ := repo.GetByUUID(ctx, a.UUID)
	if gone != nil {
		t.Fatalf("block should be deleted")
	}
}
