package models

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func SideQuestCollection() string { return "side_quests" }

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// SideQuest is a simple progress-tracked personal goal (frontend: logistics
// "Side Quests"). Plain CRUD — no scheduling/milestone base. "Done" is derived
// (Progress >= Total) by the client; not stored.
type SideQuest struct {
	models.BaseModel `bson:",inline"`
	Name             string  `bson:"name" json:"name"`
	Progress         float64 `bson:"progress" json:"progress"`
	Total            float64 `bson:"total" json:"total"`
	Unit             string  `bson:"unit" json:"unit"`
	Accent           string  `bson:"accent" json:"accent"`
}

// Validate enforces the SideQuest's structural invariants.
func (s *SideQuest) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	if s.Total <= 0 {
		return fmt.Errorf("total must be > 0: %w", errs.ErrInvalidInput)
	}
	if s.Progress < 0 || s.Progress > s.Total {
		return fmt.Errorf("progress must be in [0, total]: %w", errs.ErrInvalidInput)
	}
	if strings.TrimSpace(s.Unit) == "" {
		return fmt.Errorf("unit required: %w", errs.ErrInvalidInput)
	}
	if !hexColor.MatchString(s.Accent) {
		return fmt.Errorf("accent %q must be #RRGGBB: %w", s.Accent, errs.ErrInvalidInput)
	}
	return nil
}
