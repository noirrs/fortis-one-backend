// Package models holds the Goals module's persisted document types.
package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func GoalCollection() string { return "goals" }

// GoalStatus is the goal lifecycle state.
type GoalStatus string

func ValidGoalStatus(s GoalStatus) bool {
	switch s {
	case "on-track", "at-risk", "completed", "behind", "paused":
		return true
	}
	return false
}

// Goal is a stored objective with a progress number (not a task). Category is
// an open free-text string (goals are cross-module).
type Goal struct {
	models.BaseModel `bson:",inline"`
	Title            string          `bson:"title" json:"title"`
	Description      string          `bson:"description" json:"description"`
	Category         string          `bson:"category" json:"category"`
	Priority         domain.Priority `bson:"priority,omitempty" json:"priority,omitempty"`
	Status           GoalStatus      `bson:"status" json:"status"`
	DueDate          string          `bson:"dueDate,omitempty" json:"dueDate,omitempty"`
	Progress         int             `bson:"progress" json:"progress"`
	LinkedTaskIDs    []uuid.UUID     `bson:"linkedTaskIds,omitempty" json:"linkedTaskIds,omitempty"`
	Notes            string          `bson:"notes,omitempty" json:"notes,omitempty"`
}

func (g *Goal) Validate() error {
	if strings.TrimSpace(g.Title) == "" {
		return fmt.Errorf("title required: %w", errs.ErrInvalidInput)
	}
	if !ValidGoalStatus(g.Status) {
		return fmt.Errorf("status %q invalid: %w", g.Status, errs.ErrInvalidInput)
	}
	if g.Progress < 0 || g.Progress > 100 {
		return fmt.Errorf("progress %d out of 0..100: %w", g.Progress, errs.ErrInvalidInput)
	}
	if g.Priority != "" && !g.Priority.Valid() {
		return fmt.Errorf("priority %q invalid: %w", g.Priority, errs.ErrInvalidInput)
	}
	if g.DueDate != "" {
		if _, err := time.Parse("2006-01-02", g.DueDate); err != nil {
			return fmt.Errorf("dueDate %q must be YYYY-MM-DD: %w", g.DueDate, errs.ErrInvalidInput)
		}
	}
	return nil
}
