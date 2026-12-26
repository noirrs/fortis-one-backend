package models

import (
	"errors"
	"testing"

	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TestMacroTemplate_Validate_Weight(t *testing.T) {
	tm := validTemplate()
	tm.TargetWeightKg = 81.4
	if err := tm.Validate(); err != nil {
		t.Fatalf("valid target weight rejected: %v", err)
	}

	for name, w := range map[string]float64{"negative": -1, "over max": maxWeightKg + 1} {
		tm := validTemplate()
		tm.TargetWeightKg = w
		if err := tm.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s target weight: want ErrInvalidInput, got %v", name, err)
		}
	}
}

func TestMacroInstance_Validate_And_IsLogged_Weight(t *testing.T) {
	// valid current weight
	ok := &MacroInstance{Date: "2026-07-01", CurrentWeightKg: 81.4}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid current weight rejected: %v", err)
	}
	// a logged weigh-in marks the day logged (protected from template cascade)
	if !ok.IsLogged() {
		t.Error("nonzero CurrentWeightKg => logged")
	}
	// out of range rejected
	for name, w := range map[string]float64{"negative": -1, "over max": maxWeightKg + 1} {
		bad := &MacroInstance{Date: "2026-07-01", CurrentWeightKg: w}
		if err := bad.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
			t.Errorf("%s current weight: want ErrInvalidInput, got %v", name, err)
		}
	}
}
