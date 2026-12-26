package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestPR_Validate(t *testing.T) {
	r := &PersonalRecord{Name: "Back Squat", Value: NumberValue(180), Unit: "kg", Date: "2026-06-01", Kind: "LIFT"}
	if err := r.Validate(); err != nil {
		t.Fatalf("valid PR rejected: %v", err)
	}
	r.Kind = "CARDIO"
	if err := r.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad kind, got %v", err)
	}
}

func TestPR_Validate_BadDate(t *testing.T) {
	r := &PersonalRecord{Name: "Sprint", Value: StringValue("+15kg × 8"), Date: "nope", Kind: "SPEED"}
	if err := r.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad date, got %v", err)
	}
}
