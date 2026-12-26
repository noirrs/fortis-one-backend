package models

import (
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestInstance_Validate_RPEBounds(t *testing.T) {
	m := &TrainingInstance{Title: "Lower A"}
	m.Date = "2026-06-01"
	m.Status = domain.StatusPending
	bad := 11
	m.RPE = &bad
	if err := m.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for RPE 11, got %v", err)
	}
	ok := 7
	m.RPE = &ok
	if err := m.Validate(); err != nil {
		t.Fatalf("RPE 7 should pass: %v", err)
	}
}

func TestInstance_Validate_RequiresDate(t *testing.T) {
	m := &TrainingInstance{Title: "No date"}
	if err := m.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for missing date, got %v", err)
	}
}
