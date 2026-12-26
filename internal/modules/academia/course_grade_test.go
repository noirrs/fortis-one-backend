package academia

import (
	"testing"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/modules/academia/models"
)

func ptr(f float64) *float64 { return &f }

// When an assessment carries scoreOutOf, computeGrade normalizes score to a
// percentage (score/scoreOutOf*100) before weighting.
func TestComputeGrade_ScoreOutOfNormalized(t *testing.T) {
	c := &models.Course{}
	a := &models.Assessment{Weight: ptr(100), Score: ptr(45), ScoreOutOf: ptr(50)}
	a.CourseID = uuid.New()
	g := computeGrade(c, []*models.Assessment{a})
	if g == nil || *g != 90.0 {
		t.Fatalf("want 90 (45/50*100), got %v", g)
	}
}

// Without scoreOutOf, score is already a percentage and used as-is.
func TestComputeGrade_NoOutOfTreatedAsPercent(t *testing.T) {
	c := &models.Course{}
	a := &models.Assessment{Weight: ptr(100), Score: ptr(88)}
	g := computeGrade(c, []*models.Assessment{a})
	if g == nil || *g != 88.0 {
		t.Fatalf("want 88, got %v", g)
	}
}

// Mixed: a raw-points assessment and a percentage component combine correctly.
func TestComputeGrade_MixedOutOfAndComponent(t *testing.T) {
	c := &models.Course{Components: []models.GradeComponent{{Name: "Participation", Weight: 50, Score: ptr(80)}}}
	a := &models.Assessment{Weight: ptr(50), Score: ptr(45), ScoreOutOf: ptr(50)} // => 90%
	g := computeGrade(c, []*models.Assessment{a})
	// (90*50 + 80*50) / 100 = 85
	if g == nil || *g != 85.0 {
		t.Fatalf("want 85, got %v", g)
	}
}
