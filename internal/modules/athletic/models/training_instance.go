package models

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func TrainingInstanceCollection() string { return "training_instances" }

// TrainingInstance is one materialized, dated occurrence of a program session.
// The embedded Occurrence.TemplateID is the SessionID (each session is its own
// recurring stream), so the engine's (templateId, date) key is (sessionId, date).
type TrainingInstance struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"` // TemplateID(=SessionID), Date, Time, Status, CompletedAt, Detached
	ProgramID             uuid.UUID        `bson:"programId" json:"programId"`
	SessionID             uuid.UUID        `bson:"sessionId" json:"sessionId"`
	Type                  string           `bson:"type" json:"type"`
	Title                 string           `bson:"title" json:"title"`
	Focus                 string           `bson:"focus,omitempty" json:"focus,omitempty"`
	SessionTime           string           `bson:"sessionTime" json:"sessionTime"` // AM|PM
	Load                  string           `bson:"load" json:"load"`
	PlannedDuration       int              `bson:"plannedDuration" json:"plannedDuration"`
	Blocks                []Block          `bson:"blocks" json:"blocks"`
	ActualDuration        *int             `bson:"actualDuration,omitempty" json:"actualDuration,omitempty"`
	RPE                   *int             `bson:"rpe,omitempty" json:"rpe,omitempty"`
	LogNotes              string           `bson:"logNotes,omitempty" json:"logNotes,omitempty"`
}

func (m *TrainingInstance) Validate() error {
	if m.Date == "" {
		return fmt.Errorf("date required: %w", errs.ErrInvalidInput)
	}
	if m.Status != "" && !m.Status.Valid() {
		return fmt.Errorf("status %q invalid: %w", m.Status, errs.ErrInvalidInput)
	}
	if m.RPE != nil && (*m.RPE < 1 || *m.RPE > 10) {
		return fmt.Errorf("rpe %d out of range 1..10: %w", *m.RPE, errs.ErrInvalidInput)
	}
	if m.ActualDuration != nil && *m.ActualDuration < 0 {
		return fmt.Errorf("actualDuration negative: %w", errs.ErrInvalidInput)
	}
	return nil
}
