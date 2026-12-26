package models

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func HabitInstanceCollection() string { return "habit_instances" }

// HabitInstance is one materialized, dated occurrence of a Habit. The embedded
// Occurrence.TemplateID is the HabitID. completed ⇔ status done.
type HabitInstance struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"` // TemplateID(=HabitID), Date, Status, CompletedAt, Detached
	HabitID               uuid.UUID        `bson:"habitId" json:"habitId"`
	Name                  string           `bson:"name" json:"name"`
	Category              string           `bson:"category" json:"category"`
}

func (m *HabitInstance) Validate() error {
	if m.Date == "" {
		return fmt.Errorf("date required: %w", errs.ErrInvalidInput)
	}
	if m.Status != "" && !m.Status.Valid() {
		return fmt.Errorf("status %q invalid: %w", m.Status, errs.ErrInvalidInput)
	}
	return nil
}
