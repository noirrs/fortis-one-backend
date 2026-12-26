//go:build integration

package athletic_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/athletic"
	"github.com/noirrs/fortis-one-backend/internal/modules/athletic/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkInstance(ctx context.Context, t *testing.T, repo athletic.InstanceRepository, prog, sess uuid.UUID, date string, status domain.Status) *models.TrainingInstance {
	t.Helper()
	m := &models.TrainingInstance{ProgramID: prog, SessionID: sess, Title: "S"}
	m.Date = date
	m.Status = status
	sid := sess
	m.TemplateID = &sid
	m.BeforeCreate()
	if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: sess, Date: date}, m); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	return m
}

func TestInstanceRepo_DeleteFutureByProgram_SkipsDone(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "ath_inst")
	repo := athletic.NewInstanceRepository(db, nil)
	prog := uuid.New()
	mkInstance(ctx, t, repo, prog, uuid.New(), "2026-06-01", domain.StatusDone)
	mkInstance(ctx, t, repo, prog, uuid.New(), "2026-06-02", domain.StatusPending)

	if err := repo.DeleteFutureByProgram(ctx, prog, "2026-06-02"); err != nil {
		t.Fatalf("delete future: %v", err)
	}
	got, err := repo.List(ctx, athletic.InstanceQuery{ProgramID: &prog})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 1 || got[0].Date != "2026-06-01" {
		t.Fatalf("want only the done 2026-06-01 instance left, got %+v", got)
	}
}

func TestInstanceRepo_SetLog_PersistsAndMarksDone(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "ath_inst_log")
	repo := athletic.NewInstanceRepository(db, nil)
	prog := uuid.New()
	m := mkInstance(ctx, t, repo, prog, uuid.New(), "2026-06-02", domain.StatusPending)

	dur, rpe := 55, 8
	if err := repo.SetLog(ctx, m.UUID, &dur, &rpe, "solid", nil); err != nil {
		t.Fatalf("set log: %v", err)
	}
	got, err := repo.GetByUUID(ctx, m.UUID)
	if err != nil || got == nil {
		t.Fatalf("get: %v", err)
	}
	if got.Status != domain.StatusDone || got.ActualDuration == nil || *got.ActualDuration != 55 || got.RPE == nil || *got.RPE != 8 || got.LogNotes != "solid" {
		t.Fatalf("log not persisted / not marked done: %+v", got)
	}
}
