package models

import (
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestStudyBlock_Validate(t *testing.T) {
	b := &StudyBlock{Title: "Calc review", DurationMin: 60}
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqWeekly, Interval: 1, ByWeekday: []string{"MON"}, StartDate: "2026-06-01"}
	if err := b.Validate(); err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
	b.Title = ""
	if err := b.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for empty title, got %v", err)
	}
}

func TestStudyBlock_Validate_BadTime(t *testing.T) {
	b := &StudyBlock{Title: "x", DurationMin: 30, Time: "9am"}
	b.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	if err := b.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for bad time, got %v", err)
	}
}
