//go:build integration

package academia_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func mkSession(ctx context.Context, t *testing.T, repo academia.StudySessionRepository, block uuid.UUID, date string, status domain.Status) *models.StudySession {
	t.Helper()
	s := &models.StudySession{BlockID: block, Title: "S"}
	s.Date = date
	s.Status = status
	bid := block
	s.TemplateID = &bid
	s.BeforeCreate()
	if err := repo.UpsertOccurrence(ctx, scheduling.OccurrenceKey{TemplateID: block, Date: date}, s); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	return s
}

func TestStudySessionRepo_DeleteFutureByBlock_SkipsDone(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "acad_ssess")
	repo := academia.NewStudySessionRepository(db, nil)
	block := uuid.New()
	mkSession(ctx, t, repo, block, "2026-06-01", domain.StatusDone)
	mkSession(ctx, t, repo, block, "2026-06-08", domain.StatusPending)

	if err := repo.DeleteFutureByBlock(ctx, block, "2026-06-08"); err != nil {
		t.Fatalf("delete future: %v", err)
	}
	got, _ := repo.List(ctx, academia.StudySessionQuery{BlockID: &block})
	if len(got) != 1 || got[0].Date != "2026-06-01" {
		t.Fatalf("want only the done 2026-06-01 session left, got %+v", got)
	}
}

func TestStudySessionRepo_SetLog_PersistsAndMarksDone(t *testing.T) {
	ctx := context.Background()
	db := testutil.StartMongo(t, "acad_ssess_log")
	repo := academia.NewStudySessionRepository(db, nil)
	block := uuid.New()
	s := mkSession(ctx, t, repo, block, "2026-06-08", domain.StatusPending)

	hrs := 1.5
	if err := repo.SetLog(ctx, s.UUID, &hrs, "pomodoros", nil); err != nil {
		t.Fatalf("set log: %v", err)
	}
	got, _ := repo.GetByUUID(ctx, s.UUID)
	if got.Status != domain.StatusDone || got.HoursLogged == nil || *got.HoursLogged != 1.5 || got.Notes != "pomodoros" {
		t.Fatalf("log not persisted / not done: %+v", got)
	}
}
