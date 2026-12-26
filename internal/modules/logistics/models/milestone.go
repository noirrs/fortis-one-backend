package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func MilestoneCollection() string { return "logistics_milestones" }

const milestoneDateLayout = "2006-01-02"

// Milestone is a fixed-date logistics event with NO done-state of its own
// (e.g. "Move-out day") that anchors a cluster of prep tasks. Prep tasks are
// GroundOps missions carrying LinkedMilestoneID == this Milestone's UUID; their
// ids are tracked in Milestone.LinkedTaskIDs. When the milestone's date moves,
// its open (not-done) prep tasks shift by the same delta — exactly like a
// Document's expiry. Unlike a RecurringSpec, a Milestone does not recur.
type Milestone struct {
	models.BaseModel     `bson:",inline"`
	scheduling.Milestone `bson:",inline"` // Date (the event date), Time, Type, Title, LinkedTaskIDs
	Category             string           `bson:"category" json:"category"`
	Notes                string           `bson:"notes" json:"notes"`
}

// Validate enforces the Milestone's structural invariants. Category is
// normalized+validated elsewhere (the service uppercases it before Validate),
// so here it need only be non-empty, consistent with GroundOps missions.
func (m *Milestone) Validate() error {
	if strings.TrimSpace(m.Title) == "" {
		return fmt.Errorf("title required: %w", errs.ErrInvalidInput)
	}
	if _, err := time.Parse(milestoneDateLayout, m.Date); err != nil {
		return fmt.Errorf("date %q: %w", m.Date, errs.ErrInvalidInput)
	}
	if !ValidCategory(m.Category) {
		return fmt.Errorf("category required: %w", errs.ErrInvalidInput)
	}
	return nil
}
