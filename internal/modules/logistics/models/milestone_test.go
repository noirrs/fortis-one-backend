package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validMilestone() *Milestone {
	m := &Milestone{Category: "RELOCATION"}
	m.Title = "Move-out day"
	m.Date = "2027-03-15"
	return m
}

func TestMilestone_Validate(t *testing.T) {
	if err := validMilestone().Validate(); err != nil {
		t.Fatalf("valid milestone rejected: %v", err)
	}
	bad := map[string]func(*Milestone){
		"empty title":    func(m *Milestone) { m.Title = "" },
		"bad date":       func(m *Milestone) { m.Date = "nope" },
		"empty category": func(m *Milestone) { m.Category = "" },
	}
	for name, mut := range bad {
		m := validMilestone()
		mut(m)
		if err := m.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
