//go:build integration

package academia_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newAssessmentService(t *testing.T) (*academia.AssessmentService, logistics.MissionRepository, academia.AssessmentRepository) {
	db := testutil.StartMongo(t, "acad_test")
	missions := logistics.NewMissionRepository(db, nil)
	arepo := academia.NewAssessmentRepository(db, nil)
	svc := academia.NewAssessmentService(arepo, missions, nil)
	return svc, missions, arepo
}

func mkAssessment(t *testing.T, svc *academia.AssessmentService, course uuid.UUID, date string) *models.Assessment {
	a, err := svc.CreateAssessment(context.Background(), academia.CreateAssessmentReq{
		CourseID: course, Kind: models.KindExam, Title: "Midterm", Date: date,
	})
	if err != nil {
		t.Fatalf("create assessment: %v", err)
	}
	return a
}

// AddPrep bypasses the GroundOps CreateMission path, so it must normalize the
// category itself — otherwise a lowercase prep category forks from the same
// intended category elsewhere.
func TestAssessmentService_AddPrep_NormalizesCategory(t *testing.T) {
	svc, _, _ := newAssessmentService(t)
	ctx := context.Background()
	a := mkAssessment(t, svc, uuid.New(), "2026-10-15")

	prep, err := svc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "study", Date: "2026-10-05", Category: "first-call"})
	if err != nil {
		t.Fatalf("addprep: %v", err)
	}
	if prep.Category != "FIRST-CALL" {
		t.Errorf("prep category must be normalized uppercase, got %q", prep.Category)
	}
}

func TestAssessmentService_DateMove_RecomputesOpenPrep(t *testing.T) {
	svc, missions, _ := newAssessmentService(t)
	ctx := context.Background()
	course := uuid.New()
	a := mkAssessment(t, svc, course, "2026-10-15")

	openPrep, _ := svc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "study ch3", Date: "2026-10-05", Category: "ADMIN"})
	donePrep, _ := svc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "notes", Date: "2026-10-01", Category: "ERRAND"})
	_ = missions.SetStatus(ctx, donePrep.UUID, domain.StatusDone, ptrTime(time.Now()))

	newDate := "2026-10-25" // +10d
	if _, err := svc.UpdateAssessment(ctx, a.UUID, academia.UpdateAssessmentReq{Date: &newDate}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := missions.GetByUUID(ctx, openPrep.UUID)
	if got.Date != "2026-10-15" { // 10-05 + 10d
		t.Errorf("open prep should shift +10d: got %q", got.Date)
	}
	gotDone, _ := missions.GetByUUID(ctx, donePrep.UUID)
	if gotDone.Date != "2026-10-01" {
		t.Errorf("done prep must not shift: got %q", gotDone.Date)
	}
}

func TestAssessmentService_Delete_UnlinksPrep(t *testing.T) {
	svc, missions, _ := newAssessmentService(t)
	ctx := context.Background()
	a := mkAssessment(t, svc, uuid.New(), "2026-12-01")
	prep, _ := svc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "review", Date: "2026-11-20", Category: "ADMIN"})

	if err := svc.DeleteAssessment(ctx, a.UUID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	m, _ := missions.GetByUUID(ctx, prep.UUID)
	if m == nil || m.LinkedMilestoneID != nil {
		t.Errorf("prep must survive unlinked: %v", m)
	}
}

func TestAssessmentService_AddPrep_RejectsMalformedDate(t *testing.T) {
	svc, missions, _ := newAssessmentService(t)
	ctx := context.Background()
	a := mkAssessment(t, svc, uuid.New(), "2026-12-01")

	_, err := svc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "bad", Date: "not-a-date", Category: "ADMIN"})
	if !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("malformed prep date must be ErrInvalidInput, got %v", err)
	}
	prep, _ := missions.List(ctx, logistics.MissionQuery{LinkedMilestoneID: &a.UUID})
	if len(prep) != 0 {
		t.Errorf("no prep should persist on bad date, got %d", len(prep))
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

// ListAssessments with no CourseID returns assessments across ALL courses, and
// From/To windows them — the cross-course launcher/exams/calendar surfaces.
func TestAssessmentService_ListAll_CrossCourseAndDateRange(t *testing.T) {
	svc, _, _ := newAssessmentService(t)
	ctx := context.Background()
	cA, cB := uuid.New(), uuid.New()
	mkAssessment(t, svc, cA, "2026-10-10")
	mkAssessment(t, svc, cA, "2026-11-20")
	mkAssessment(t, svc, cB, "2026-10-15")

	all, err := svc.ListAssessments(ctx, academia.AssessmentQuery{})
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("cross-course (no filter): want 3, got %d", len(all))
	}

	oct, err := svc.ListAssessments(ctx, academia.AssessmentQuery{From: "2026-10-01", To: "2026-10-31"})
	if err != nil {
		t.Fatalf("list oct: %v", err)
	}
	if len(oct) != 2 {
		t.Fatalf("date window Oct: want 2, got %d", len(oct))
	}

	onlyA, err := svc.ListAssessments(ctx, academia.AssessmentQuery{CourseID: &cA})
	if err != nil {
		t.Fatalf("list cA: %v", err)
	}
	if len(onlyA) != 2 {
		t.Fatalf("courseId filter: want 2, got %d", len(onlyA))
	}

	// bad date → ErrInvalidInput
	if _, err := svc.ListAssessments(ctx, academia.AssessmentQuery{From: "nope"}); !errors.Is(err, errs.ErrInvalidInput) {
		t.Errorf("bad from date: want ErrInvalidInput, got %v", err)
	}
}

// Clearing an optional field (ClearScore) persists as unset through Mongo, and
// leaves un-cleared fields (weight) alone.
func TestAssessmentService_Update_ClearScorePersists(t *testing.T) {
	svc, _, _ := newAssessmentService(t)
	ctx := context.Background()
	w, s := 30.0, 85.0
	a, err := svc.CreateAssessment(ctx, academia.CreateAssessmentReq{
		CourseID: uuid.New(), Kind: models.KindExam, Title: "Mid", Date: "2026-10-10", Weight: &w, Score: &s,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := svc.UpdateAssessment(ctx, a.UUID, academia.UpdateAssessmentReq{ClearScore: true}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	got, err := svc.GetAssessment(ctx, a.UUID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Score != nil {
		t.Errorf("cleared score must persist as nil, got %v", *got.Score)
	}
	if got.Weight == nil || *got.Weight != 30 {
		t.Errorf("un-cleared weight must stay 30, got %v", got.Weight)
	}
}
