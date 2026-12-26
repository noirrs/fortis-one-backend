//go:build integration

package academia_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newStudySvc(t *testing.T, db string) *academia.StudyService {
	t.Helper()
	d := testutil.StartMongo(t, db)
	svc := academia.NewStudyService(academia.NewStudyBlockRepository(d, nil), academia.NewStudySessionRepository(d, nil), time.UTC, nil)
	svc.SetNow(func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }) // Monday
	return svc
}

func monBlock(title string) *models.StudyBlock {
	b := &models.StudyBlock{Title: title, DurationMin: 60}
	b.Active = true
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"MON"}, StartDate: "2026-06-01"}
	return b
}

func TestStudyService_EditActive_RegeneratesFutureKeepsDone(t *testing.T) {
	ctx := context.Background()
	svc := newStudySvc(t, "acad_study_edit")
	b := monBlock("Calc")
	if err := svc.CreateBlock(ctx, b); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := svc.ListSessions(ctx, academia.StudySessionQuery{BlockID: &b.UUID})
	var todayID uuid.UUID
	for _, s := range sess {
		if s.Date == "2026-06-01" {
			todayID = s.UUID
		}
	}
	if todayID == uuid.Nil {
		t.Fatal("no 2026-06-01 session")
	}
	if _, err := svc.SetSessionStatus(ctx, todayID, domain.StatusDone); err != nil {
		t.Fatalf("set done: %v", err)
	}

	dur := 120
	active := true
	if _, err := svc.UpdateBlock(ctx, b.UUID, academia.UpdateStudyBlockReq{DurationMin: &dur, Active: &active}); err != nil {
		t.Fatalf("update: %v", err)
	}

	after, _ := svc.ListSessions(ctx, academia.StudySessionQuery{BlockID: &b.UUID})
	if len(after) <= 1 {
		t.Fatalf("active edit must regenerate future sessions, got %d", len(after))
	}
	var keptDone bool
	for _, s := range after {
		if s.UUID == todayID && s.Status == domain.StatusDone {
			keptDone = true
		}
	}
	if !keptDone {
		t.Error("done 2026-06-01 session must survive the active edit")
	}
}

func TestStudyService_TwoBlocksIndependent(t *testing.T) {
	ctx := context.Background()
	svc := newStudySvc(t, "acad_study_two")
	a := monBlock("A")
	if err := svc.CreateBlock(ctx, a); err != nil {
		t.Fatalf("create a: %v", err)
	}
	b := monBlock("B")
	if err := svc.CreateBlock(ctx, b); err != nil {
		t.Fatalf("create b: %v", err)
	}
	bBefore, _ := svc.ListSessions(ctx, academia.StudySessionQuery{BlockID: &b.UUID})

	// editing A must not touch B's sessions, and both stay active (many-active)
	dur := 120
	active := true
	if _, err := svc.UpdateBlock(ctx, a.UUID, academia.UpdateStudyBlockReq{DurationMin: &dur, Active: &active}); err != nil {
		t.Fatalf("update a: %v", err)
	}
	bAfter, _ := svc.ListSessions(ctx, academia.StudySessionQuery{BlockID: &b.UUID})
	if len(bAfter) != len(bBefore) {
		t.Fatalf("editing A changed B's sessions: before %d after %d", len(bBefore), len(bAfter))
	}
	activeBlocks, _ := svc.ListBlocks(ctx, true, academia.StudyBlockQuery{})
	if len(activeBlocks) != 2 {
		t.Fatalf("both blocks should remain active, got %d", len(activeBlocks))
	}
}

func TestStudyService_LogSession(t *testing.T) {
	ctx := context.Background()
	svc := newStudySvc(t, "acad_study_log")
	b := monBlock("Calc")
	if err := svc.CreateBlock(ctx, b); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, _ := svc.ListSessions(ctx, academia.StudySessionQuery{BlockID: &b.UUID})
	hrs := 2.0
	got, err := svc.LogSession(ctx, sess[0].UUID, &hrs, "deep work")
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	if got.Status != domain.StatusDone || got.HoursLogged == nil || *got.HoursLogged != 2.0 {
		t.Fatalf("log not applied: %+v", got)
	}
}
