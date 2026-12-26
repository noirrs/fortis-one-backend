package models

import (
	"fmt"
	"strings"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func HabitCollection() string { return "habits" }

// Habit is a thin recurring template (embeds RecurringSpec, a full recurrence
// Rule) that materializes habit_instances via the shared engine. streak/
// adherence are derived from instance history, never stored. Many habits are
// active at once (independent) — no single-active rule.
type Habit struct {
	models.BaseModel         `bson:",inline"`
	scheduling.RecurringSpec `bson:",inline"` // Recurrence + Active + HorizonDate
	Name                     string           `bson:"name" json:"name"`
	Description              string           `bson:"description" json:"description"`
	Category                 string           `bson:"category" json:"category"`
	// StreakCutoffHour (0..23): a check-in before this local hour counts for the
	// prior day. Service defaults it to 2 on create when zero.
	StreakCutoffHour int `bson:"streakCutoffHour" json:"streakCutoffHour"`
}

func (h *Habit) Validate() error {
	if strings.TrimSpace(h.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	if h.StreakCutoffHour < 0 || h.StreakCutoffHour > 23 {
		return fmt.Errorf("streakCutoffHour %d out of 0..23: %w", h.StreakCutoffHour, errs.ErrInvalidInput)
	}
	return h.Recurrence.Validate()
}
