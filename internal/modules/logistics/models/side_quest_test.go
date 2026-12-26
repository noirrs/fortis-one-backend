package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validSideQuest() *SideQuest {
	return &SideQuest{Name: "Driving License", Progress: 65, Total: 100, Unit: "%", Accent: "#00D2BE"}
}

func TestSideQuest_Validate_Happy(t *testing.T) {
	if err := validSideQuest().Validate(); err != nil {
		t.Fatalf("valid side quest rejected: %v", err)
	}
}

func TestSideQuest_Validate_Rejections(t *testing.T) {
	cases := map[string]func(*SideQuest){
		"empty name":     func(s *SideQuest) { s.Name = "" },
		"zero total":     func(s *SideQuest) { s.Total = 0 },
		"neg total":      func(s *SideQuest) { s.Total = -1 },
		"neg progress":   func(s *SideQuest) { s.Progress = -1 },
		"progress>total": func(s *SideQuest) { s.Progress = 101 },
		"empty unit":     func(s *SideQuest) { s.Unit = "" },
		"accent no hash": func(s *SideQuest) { s.Accent = "00D2BE" },
		"accent word":    func(s *SideQuest) { s.Accent = "red" },
		"accent short":   func(s *SideQuest) { s.Accent = "#fff" },
		"accent nonhex":  func(s *SideQuest) { s.Accent = "#GGGGGG" },
	}
	for name, mut := range cases {
		s := validSideQuest()
		mut(s)
		if err := s.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
