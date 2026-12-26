//go:build integration

package academia_test

import (
	"context"
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newCourseService(t *testing.T) (*academia.CourseService, *academia.AssessmentService, logistics.MissionRepository) {
	db := testutil.StartMongo(t, "acad_test")
	missions := logistics.NewMissionRepository(db, nil)
	arepo := academia.NewAssessmentRepository(db, nil)
	crepo := academia.NewCourseRepository(db, nil)
	asvc := academia.NewAssessmentService(arepo, missions, nil)
	csvc := academia.NewCourseService(crepo, arepo, missions, nil)
	return csvc, asvc, missions
}

func TestCourseService_RunningGrade(t *testing.T) {
	csvc, asvc, _ := newCourseService(t)
	ctx := context.Background()

	comp := 90.0
	c, err := csvc.CreateCourse(ctx, academia.CreateCourseReq{
		Name: "Algo", Code: "CS301", Term: "F26", Status: models.CourseActive,
		Components: []models.GradeComponent{{Name: "Participation", Weight: 10, Score: &comp}},
	})
	if err != nil {
		t.Fatalf("create course: %v", err)
	}
	// scored exam: weight 30, score 80
	w1, s1 := 30.0, 80.0
	_, _ = asvc.CreateAssessment(ctx, academia.CreateAssessmentReq{CourseID: c.UUID, Kind: models.KindExam, Title: "Mid", Date: "2026-10-01", Weight: &w1, Score: &s1})
	// unscored assignment: weight 60, no score -> excluded
	w2 := 60.0
	_, _ = asvc.CreateAssessment(ctx, academia.CreateAssessmentReq{CourseID: c.UUID, Kind: models.KindAssignment, Title: "A1", Date: "2026-11-01", Weight: &w2})

	got, assessments, err := csvc.GetCourse(ctx, c.UUID)
	if err != nil {
		t.Fatalf("get course: %v", err)
	}
	if len(assessments) != 2 {
		t.Fatalf("want 2 assessments, got %d", len(assessments))
	}
	// grade = (80*30 + 90*10) / (30+10) = (2400+900)/40 = 82.5
	if got.CurrentGrade == nil || *got.CurrentGrade != 82.5 {
		t.Errorf("running grade: got %v want 82.5", got.CurrentGrade)
	}
}

func TestCourseService_RunningGrade_NothingScored_Nil(t *testing.T) {
	csvc, _, _ := newCourseService(t)
	ctx := context.Background()
	c, _ := csvc.CreateCourse(ctx, academia.CreateCourseReq{Name: "X", Code: "X1", Term: "F26", Status: models.CoursePlanned})
	got, _, _ := csvc.GetCourse(ctx, c.UUID)
	if got.CurrentGrade != nil {
		t.Errorf("no scored items -> nil grade, got %v", got.CurrentGrade)
	}
}

func TestCourseService_Delete_CascadesAssessmentsAndUnlinksPrep(t *testing.T) {
	csvc, asvc, missions := newCourseService(t)
	ctx := context.Background()
	c, _ := csvc.CreateCourse(ctx, academia.CreateCourseReq{Name: "X", Code: "X1", Term: "F26", Status: models.CourseActive})
	a, _ := asvc.CreateAssessment(ctx, academia.CreateAssessmentReq{CourseID: c.UUID, Kind: models.KindExam, Title: "Mid", Date: "2026-10-01"})
	prep, _ := asvc.AddPrep(ctx, a.UUID, academia.AddPrepReq{Title: "study", Date: "2026-09-25", Category: "ADMIN"})

	if err := csvc.DeleteCourse(ctx, c.UUID); err != nil {
		t.Fatalf("delete course: %v", err)
	}
	// course gone -> GetCourse returns ErrNotFound
	if _, _, err := csvc.GetCourse(ctx, c.UUID); !errors.Is(err, errs.ErrNotFound) {
		t.Errorf("course should be gone, want ErrNotFound, got %v", err)
	}
	left, _ := asvc.ListAssessments(ctx, academia.AssessmentQuery{CourseID: &c.UUID})
	if len(left) != 0 {
		t.Errorf("assessments must be cascade-deleted, got %d", len(left))
	}
	// prep survives, unlinked
	m, _ := missions.GetByUUID(ctx, prep.UUID)
	if m == nil || m.LinkedMilestoneID != nil {
		t.Errorf("prep must survive unlinked: %v", m)
	}
}
