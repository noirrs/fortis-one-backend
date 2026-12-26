//go:build integration

package academia_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia"
	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
	"github.com/noirrs/fortis-one-backend/internal/testutil"
)

func newAssessment(courseID uuid.UUID, date string, kind models.AssessmentKind) *models.Assessment {
	a := &models.Assessment{CourseID: courseID, Kind: kind}
	a.Title = "t"
	a.Date = date
	return a
}

func TestAssessmentRepo_CRUD_ByCourse_DeleteByCourse(t *testing.T) {
	db := testutil.StartMongo(t, "acad_test")
	repo := academia.NewAssessmentRepository(db, nil)
	ctx := context.Background()
	course := uuid.New()
	other := uuid.New()

	a1 := newAssessment(course, "2026-10-01", models.KindExam)
	a2 := newAssessment(course, "2026-11-01", models.KindAssignment)
	a3 := newAssessment(other, "2026-10-05", models.KindExam)
	for _, a := range []*models.Assessment{a1, a2, a3} {
		if err := repo.Create(ctx, a); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	// ByCourse + Kind filter
	exams, err := repo.List(ctx, academia.AssessmentQuery{CourseID: &course, Kind: models.KindExam})
	if err != nil || len(exams) != 1 || exams[0].UUID != a1.UUID {
		t.Fatalf("course+kind filter: err=%v got=%v", err, exams)
	}
	all, _ := repo.List(ctx, academia.AssessmentQuery{CourseID: &course})
	if len(all) != 2 || all[0].Date != "2026-10-01" { // sorted by date asc
		t.Fatalf("by-course sort: got %v", all)
	}

	// Update
	a1.Title = "Midterm"
	if err := repo.Update(ctx, a1); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := repo.GetByUUID(ctx, a1.UUID)
	if got.Title != "Midterm" {
		t.Errorf("update not applied: %q", got.Title)
	}

	// DeleteByCourse removes only this course's assessments
	n, err := repo.DeleteByCourse(ctx, course)
	if err != nil || n != 2 {
		t.Fatalf("deleteByCourse: n=%d err=%v", n, err)
	}
	left, _ := repo.List(ctx, academia.AssessmentQuery{})
	if len(left) != 1 || left[0].UUID != a3.UUID {
		t.Errorf("other course must survive: %v", left)
	}
	// zero-match DeleteByCourse is not an error
	if n, err := repo.DeleteByCourse(ctx, uuid.New()); err != nil || n != 0 {
		t.Errorf("zero-match delete: n=%d err=%v", n, err)
	}
}
