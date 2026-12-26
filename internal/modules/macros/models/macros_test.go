package models

import (
	"testing"

	"errors"
	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validTemplate() *MacroTemplate {
	return &MacroTemplate{
		Active: true, TargetCalories: 2400, TargetProtein: 180, TargetCarbs: 250,
		TargetFat: 70, TargetWaterMl: 3000, TargetSleepHours: 8,
		Supplements: []Supplement{{Name: "Creatine", Timing: "morning"}},
	}
}

func TestMacroTemplate_Validate(t *testing.T) {
	if err := validTemplate().Validate(); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}
	bad := map[string]func(*MacroTemplate){
		"neg calories": func(m *MacroTemplate) { m.TargetCalories = -1 },
		"calories max": func(m *MacroTemplate) { m.TargetCalories = 99999 },
		"sleep max":    func(m *MacroTemplate) { m.TargetSleepHours = 25 },
		"bad timing":   func(m *MacroTemplate) { m.Supplements[0].Timing = "noon" },
		"empty supp":   func(m *MacroTemplate) { m.Supplements[0].Name = "" },
	}
	for name, mutate := range bad {
		tm := validTemplate()
		mutate(tm)
		if err := tm.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s: expected ErrInvalidInput, got %v", name, err)
		}
	}
}

func TestMacroInstance_ValidateAndIsLogged(t *testing.T) {
	fresh := &MacroInstance{Date: "2026-07-01"}
	if err := fresh.Validate(); err != nil {
		t.Fatalf("fresh instance rejected: %v", err)
	}
	if fresh.IsLogged() {
		t.Error("a zero instance must be un-logged")
	}
	// logged via a current value
	logged := &MacroInstance{Date: "2026-07-01", CurrentCalories: 500}
	if !logged.IsLogged() {
		t.Error("nonzero CurrentCalories => logged")
	}
	// logged via supplement taken
	supp := &MacroInstance{Date: "2026-07-01", Supplements: []SupplementLog{{Name: "C", Timing: "morning", Taken: true}}}
	if !supp.IsLogged() {
		t.Error("taken supplement => logged")
	}
	// logged via bedtime
	bt := "23:30"
	bed := &MacroInstance{Date: "2026-07-01", BedTime: &bt}
	if !bed.IsLogged() {
		t.Error("set bedTime => logged")
	}
	// bad bedtime format rejected
	badbt := "25:99"
	if err := (&MacroInstance{Date: "2026-07-01", BedTime: &badbt}).Validate(); !errors.Is(err, errs.ErrInvalidInput) {
		t.Error("bad bedTime must fail Validate")
	}
	_ = models.BaseModel{}
}
