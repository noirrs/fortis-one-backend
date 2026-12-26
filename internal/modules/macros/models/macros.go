// Package models holds the Macros module's persisted document types.
package models

import (
	"fmt"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func MacroTemplateCollection() string { return "macrotemplates" }
func MacroInstanceCollection() string { return "macroinstances" }

// ValidTiming reports whether t is a known supplement timing.
func ValidTiming(t string) bool {
	switch t {
	case "morning", "midday", "evening", "preworkout", "postworkout":
		return true
	default:
		return false
	}
}

type Supplement struct {
	Name   string `bson:"name" json:"name"`
	Timing string `bson:"timing" json:"timing"`
}

type SupplementLog struct {
	Name   string `bson:"name" json:"name"`
	Timing string `bson:"timing" json:"timing"`
	Taken  bool   `bson:"taken" json:"taken"`
}

// MacroTemplate is the single active standing daily target.
type MacroTemplate struct {
	models.BaseModel `bson:",inline"`
	Active           bool         `bson:"active" json:"active"`
	TargetCalories   int          `bson:"targetCalories" json:"targetCalories"`
	TargetProtein    int          `bson:"targetProtein" json:"targetProtein"`
	TargetCarbs      int          `bson:"targetCarbs" json:"targetCarbs"`
	TargetFat        int          `bson:"targetFat" json:"targetFat"`
	TargetWaterMl    int          `bson:"targetWaterMl" json:"targetWaterMl"`
	TargetSleepHours float64      `bson:"targetSleepHours" json:"targetSleepHours"`
	TargetWeightKg   float64      `bson:"targetWeightKg" json:"targetWeightKg"`
	Supplements      []Supplement `bson:"supplements" json:"supplements"`
}

// MacroInstance is one calendar day's macro log, created lazily.
type MacroInstance struct {
	models.BaseModel  `bson:",inline"`
	Date              string          `bson:"date" json:"date"`
	TargetCalories    int             `bson:"targetCalories" json:"targetCalories"`
	TargetProtein     int             `bson:"targetProtein" json:"targetProtein"`
	TargetCarbs       int             `bson:"targetCarbs" json:"targetCarbs"`
	TargetFat         int             `bson:"targetFat" json:"targetFat"`
	TargetWaterMl     int             `bson:"targetWaterMl" json:"targetWaterMl"`
	TargetSleepHours  float64         `bson:"targetSleepHours" json:"targetSleepHours"`
	TargetWeightKg    float64         `bson:"targetWeightKg" json:"targetWeightKg"`
	CurrentCalories   int             `bson:"currentCalories" json:"currentCalories"`
	CurrentProtein    int             `bson:"currentProtein" json:"currentProtein"`
	CurrentCarbs      int             `bson:"currentCarbs" json:"currentCarbs"`
	CurrentFat        int             `bson:"currentFat" json:"currentFat"`
	CurrentWaterMl    int             `bson:"currentWaterMl" json:"currentWaterMl"`
	CurrentSleepHours float64         `bson:"currentSleepHours" json:"currentSleepHours"`
	CurrentWeightKg   float64         `bson:"currentWeightKg" json:"currentWeightKg"`
	BedTime           *string         `bson:"bedTime,omitempty" json:"bedTime,omitempty"`
	WakeTime          *string         `bson:"wakeTime,omitempty" json:"wakeTime,omitempty"`
	Supplements       []SupplementLog `bson:"supplements" json:"supplements"`
}

// bounds
const (
	maxCalories = 15000
	maxMacroG   = 2000
	maxWaterMl  = 20000
	maxSleepHrs = 24.0
	maxWeightKg = 1000.0
)

func inRange(v, max int) bool      { return v >= 0 && v <= max }
func inRangeF(v, max float64) bool { return v >= 0 && v <= max }

func validHHMM(s *string) error {
	if s == nil {
		return nil
	}
	if _, err := time.Parse("15:04", *s); err != nil {
		return fmt.Errorf("time %q: %w", *s, errs.ErrInvalidInput)
	}
	return nil
}

func (t *MacroTemplate) Validate() error {
	if !inRange(t.TargetCalories, maxCalories) ||
		!inRange(t.TargetProtein, maxMacroG) || !inRange(t.TargetCarbs, maxMacroG) ||
		!inRange(t.TargetFat, maxMacroG) || !inRange(t.TargetWaterMl, maxWaterMl) {
		return fmt.Errorf("target out of range: %w", errs.ErrInvalidInput)
	}
	if !inRangeF(t.TargetSleepHours, maxSleepHrs) {
		return fmt.Errorf("targetSleepHours out of range: %w", errs.ErrInvalidInput)
	}
	if !inRangeF(t.TargetWeightKg, maxWeightKg) {
		return fmt.Errorf("targetWeightKg out of range: %w", errs.ErrInvalidInput)
	}
	for _, s := range t.Supplements {
		if s.Name == "" || !ValidTiming(s.Timing) {
			return fmt.Errorf("supplement %q/%q: %w", s.Name, s.Timing, errs.ErrInvalidInput)
		}
	}
	return nil
}

func (m *MacroInstance) Validate() error {
	if !inRange(m.CurrentCalories, maxCalories) ||
		!inRange(m.CurrentProtein, maxMacroG) || !inRange(m.CurrentCarbs, maxMacroG) ||
		!inRange(m.CurrentFat, maxMacroG) || !inRange(m.CurrentWaterMl, maxWaterMl) {
		return fmt.Errorf("current out of range: %w", errs.ErrInvalidInput)
	}
	if !inRangeF(m.CurrentSleepHours, maxSleepHrs) {
		return fmt.Errorf("currentSleepHours out of range: %w", errs.ErrInvalidInput)
	}
	if !inRangeF(m.CurrentWeightKg, maxWeightKg) {
		return fmt.Errorf("currentWeightKg out of range: %w", errs.ErrInvalidInput)
	}
	if err := validHHMM(m.BedTime); err != nil {
		return err
	}
	if err := validHHMM(m.WakeTime); err != nil {
		return err
	}
	for _, s := range m.Supplements {
		if s.Name == "" || !ValidTiming(s.Timing) {
			return fmt.Errorf("supplement %q/%q: %w", s.Name, s.Timing, errs.ErrInvalidInput)
		}
	}
	return nil
}

// IsLogged reports whether the operator has recorded anything for this day.
// A logged day is "protected" — a template edit must never overwrite it.
func (m *MacroInstance) IsLogged() bool {
	if m.CurrentCalories > 0 || m.CurrentProtein > 0 || m.CurrentCarbs > 0 ||
		m.CurrentFat > 0 || m.CurrentWaterMl > 0 || m.CurrentSleepHours > 0 ||
		m.CurrentWeightKg > 0 {
		return true
	}
	if m.BedTime != nil || m.WakeTime != nil {
		return true
	}
	for _, s := range m.Supplements {
		if s.Taken {
			return true
		}
	}
	return false
}
