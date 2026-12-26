package models

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestAssessment_Validate_Priority(t *testing.T) {
	a := validAssessment()
	a.Priority = "high"
	if err := a.Validate(); err != nil {
		t.Fatalf("valid priority rejected: %v", err)
	}
	a.Priority = "whenever"
	if err := a.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad priority, got %v", err)
	}
	a.Priority = "" // unset allowed
	if err := a.Validate(); err != nil {
		t.Fatalf("empty priority must be allowed: %v", err)
	}
}

func validAssessment() *Assessment {
	a := &Assessment{CourseID: uuid.New(), Kind: KindExam}
	a.Title = "Midterm"
	a.Date = "2026-10-15"
	return a
}

func TestAssessment_Validate_Happy(t *testing.T) {
	a := validAssessment()
	w, s := 30.0, 88.0
	a.Weight, a.Score = &w, &s
	if err := a.Validate(); err != nil {
		t.Fatalf("valid assessment rejected: %v", err)
	}
}

func TestAssessment_Validate_Rejections(t *testing.T) {
	cases := map[string]func(*Assessment){
		"zero courseId": func(a *Assessment) { a.CourseID = uuid.Nil },
		"bad kind":      func(a *Assessment) { a.Kind = "homework" },
		"empty title":   func(a *Assessment) { a.Title = "" },
		"bad date":      func(a *Assessment) { a.Date = "15-10-2026" },
		"zero weight":   func(a *Assessment) { w := 0.0; a.Weight = &w },
		"neg score":     func(a *Assessment) { s := -5.0; a.Score = &s },
	}
	for name, mut := range cases {
		a := validAssessment()
		mut(a)
		if err := a.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
