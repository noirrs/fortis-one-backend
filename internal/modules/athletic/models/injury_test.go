package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestInjury_Validate(t *testing.T) {
	i := &Injury{Name: "L hamstring", Status: "ACTIVE", StartedAt: "2026-06-01"}
	if err := i.Validate(); err != nil {
		t.Fatalf("valid injury rejected: %v", err)
	}
	i.Status = "HURT"
	if err := i.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad status, got %v", err)
	}
}

func TestInjury_Validate_BadUpdateDate(t *testing.T) {
	i := &Injury{Name: "Knee", Status: "RECOVERING", StartedAt: "2026-06-01",
		Updates: []InjuryUpdate{{Date: "bad", Note: "x"}}}
	if err := i.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad update date, got %v", err)
	}
}
