package models

import (
	"errors"
	"testing"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validRecurrence() recurrence.Rule {
	return recurrence.Rule{Freq: recurrence.FreqDaily, Interval: 1, StartDate: "2026-06-01"}
}

func validTemplate() *GroundOpsTemplate {
	t := &GroundOpsTemplate{
		Title:    "Water plants",
		Category: "ADMIN",
		Priority: domain.PriorityMedium,
	}
	t.Recurrence = validRecurrence()
	return t
}

func validMission() *GroundOpsMission {
	m := &GroundOpsMission{
		Title:    "Pick up package",
		Category: "ERRAND",
		Priority: domain.PriorityMedium,
	}
	m.Status = domain.StatusPending
	return m
}

func TestGroundOpsTemplate_Validate(t *testing.T) {
	if err := validTemplate().Validate(); err != nil {
		t.Errorf("expected valid template to pass, got %v", err)
	}

	t.Run("empty category", func(t *testing.T) {
		// Categories are open-ended; only an empty label is invalid.
		tmpl := validTemplate()
		tmpl.Category = ""
		err := tmpl.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("bad priority", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Priority = domain.Priority("critical")
		err := tmpl.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("invalid recurrence", func(t *testing.T) {
		tmpl := validTemplate()
		tmpl.Recurrence.StartDate = ""
		err := tmpl.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})
}

func TestGroundOpsMission_Validate(t *testing.T) {
	if err := validMission().Validate(); err != nil {
		t.Errorf("expected valid mission to pass, got %v", err)
	}

	t.Run("empty category", func(t *testing.T) {
		m := validMission()
		m.Category = ""
		err := m.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("bad priority", func(t *testing.T) {
		m := validMission()
		m.Priority = domain.Priority("critical")
		err := m.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("bad status", func(t *testing.T) {
		m := validMission()
		m.Status = domain.Status("archived")
		err := m.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("bad time", func(t *testing.T) {
		m := validMission()
		badTime := "25:99"
		m.Time = &badTime
		err := m.Validate()
		if !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("valid time", func(t *testing.T) {
		m := validMission()
		goodTime := "07:30"
		m.Time = &goodTime
		if err := m.Validate(); err != nil {
			t.Errorf("expected valid time to pass, got %v", err)
		}
	})

	t.Run("nil time", func(t *testing.T) {
		m := validMission()
		m.Time = nil
		if err := m.Validate(); err != nil {
			t.Errorf("expected nil time to pass, got %v", err)
		}
	})
}
