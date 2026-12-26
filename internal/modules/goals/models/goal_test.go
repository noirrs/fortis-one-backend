package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestGoal_Validate(t *testing.T) {
	g := &Goal{Title: "Run a 10k", Status: "on-track", Progress: 40, Category: "fitness", DueDate: "2026-12-01"}
	if err := g.Validate(); err != nil {
		t.Fatalf("valid goal rejected: %v", err)
	}
	g.Status = "whatever"
	if err := g.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("bad status want ErrInvalidInput, got %v", err)
	}
	g.Status = "on-track"
	g.Progress = 140
	if err := g.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("progress>100 want ErrInvalidInput, got %v", err)
	}
}

func TestGoal_Validate_OptionalFields(t *testing.T) {
	g := &Goal{Title: "someday", Status: "paused", Progress: 0} // no dueDate, no priority
	if err := g.Validate(); err != nil {
		t.Fatalf("empty dueDate/priority must be allowed: %v", err)
	}
	g.Priority = "nope"
	if err := g.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("bad priority want ErrInvalidInput, got %v", err)
	}
	g.Priority = "high"
	g.DueDate = "bad-date"
	if err := g.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("bad dueDate want ErrInvalidInput, got %v", err)
	}
}
