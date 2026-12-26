// Package models holds the Logistics module's persisted document types.
package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func GroundOpsTemplateCollection() string { return "groundops_templates" }
func GroundOpsMissionCollection() string  { return "groundops_missions" }

// GroundOpsTemplate is a recurring GroundOps mission definition. It materializes
// into GroundOpsMission rows via the shared scheduling engine.
type GroundOpsTemplate struct {
	models.BaseModel         `bson:",inline"`
	scheduling.RecurringSpec `bson:",inline"` // Recurrence, Active, HorizonDate
	Title                    string           `bson:"title" json:"title"`
	Notes                    string           `bson:"notes" json:"notes"`
	Category                 string           `bson:"category" json:"category"`
	Priority                 domain.Priority  `bson:"priority" json:"priority"`
}

// GroundOpsMission is a single dated actionable — materialized from a template
// (embedded Occurrence.TemplateID set) or one-time (TemplateID nil).
type GroundOpsMission struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"` // TemplateID, Date, Time, Status, CompletedAt, Detached
	Title                 string           `bson:"title" json:"title"`
	Notes                 string           `bson:"notes" json:"notes"`
	Category              string           `bson:"category" json:"category"`
	Priority              domain.Priority  `bson:"priority" json:"priority"`
}

// Validate checks the template's structural field rules (not temporal state).
func (t *GroundOpsTemplate) Validate() error {
	if !ValidCategory(t.Category) {
		return fmt.Errorf("category %q: %w", t.Category, errs.ErrInvalidInput)
	}
	if !t.Priority.Valid() {
		return fmt.Errorf("priority %q: %w", t.Priority, errs.ErrInvalidInput)
	}
	return t.Recurrence.Validate()
}

// Validate checks the mission's structural field rules (not temporal state
// like date >= today).
func (m *GroundOpsMission) Validate() error {
	if !ValidCategory(m.Category) {
		return fmt.Errorf("category %q: %w", m.Category, errs.ErrInvalidInput)
	}
	if !m.Priority.Valid() {
		return fmt.Errorf("priority %q: %w", m.Priority, errs.ErrInvalidInput)
	}
	if !m.Status.Valid() {
		return fmt.Errorf("status %q: %w", m.Status, errs.ErrInvalidInput)
	}
	if m.Time != nil {
		if _, err := time.Parse("15:04", *m.Time); err != nil {
			return fmt.Errorf("time %q: %w", *m.Time, errs.ErrInvalidInput)
		}
	}
	return nil
}

// NormalizeCategory trims and uppercases a category label. Categories are
// operator-defined and open-ended — created and removed freely (a category
// vanishes once nothing uses it) — so the only normalization is case/space, to
// keep "first-call" and "FIRST-CALL" the same bucket.
func NormalizeCategory(c string) string {
	return strings.ToUpper(strings.TrimSpace(c))
}

// ValidCategory reports whether c is a usable category: any non-empty label.
// There is no fixed set — see NormalizeCategory.
func ValidCategory(c string) bool {
	return strings.TrimSpace(c) != ""
}
