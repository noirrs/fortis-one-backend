package models

import (
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validHabit() *Habit {
	h := &Habit{Name: "Meditate", Category: "wellbeing", StreakCutoffHour: 2}
	h.Recurrence = recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
	return h
}

func TestHabit_Validate(t *testing.T) {
	if err := validHabit().Validate(); err != nil {
		t.Fatalf("valid habit rejected: %v", err)
	}
	h := validHabit()
	h.Name = ""
	if err := h.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("empty name want ErrInvalidInput, got %v", err)
	}
	h = validHabit()
	h.StreakCutoffHour = 25
	if err := h.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("cutoff 25 want ErrInvalidInput, got %v", err)
	}
}

func TestHabitInstance_Validate(t *testing.T) {
	m := &HabitInstance{Name: "Meditate"}
	if err := m.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("missing date want ErrInvalidInput, got %v", err)
	}
	m.Date = "2026-06-01"
	if err := m.Validate(); err != nil {
		t.Fatalf("valid instance rejected: %v", err)
	}
}
