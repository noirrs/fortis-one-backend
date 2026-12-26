package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestAssessment_Validate_ScoreOutOf(t *testing.T) {
	a := validAssessment()
	bad := -1.0
	a.ScoreOutOf = &bad
	if err := a.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("scoreOutOf <= 0 must be rejected, got %v", err)
	}

	zero := 0.0
	a.ScoreOutOf = &zero
	if err := a.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("scoreOutOf == 0 must be rejected, got %v", err)
	}

	out := 50.0
	sc := 45.0
	a.ScoreOutOf = &out
	a.Score = &sc
	if err := a.Validate(); err != nil {
		t.Fatalf("valid scoreOutOf rejected: %v", err)
	}
}
