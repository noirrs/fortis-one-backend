package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestStudySession_Validate_HoursLogged(t *testing.T) {
	s := &StudySession{Title: "s"}
	s.Date = "2026-06-01"
	neg := -1.0
	s.HoursLogged = &neg
	if err := s.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for negative hours, got %v", err)
	}
	ok := 2.5
	s.HoursLogged = &ok
	if err := s.Validate(); err != nil {
		t.Fatalf("valid session rejected: %v", err)
	}
}

func TestStudySession_Validate_RequiresDate(t *testing.T) {
	s := &StudySession{Title: "no date"}
	if err := s.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for missing date, got %v", err)
	}
}
