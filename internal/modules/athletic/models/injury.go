package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func InjuryCollection() string { return "injuries" }

type InjuryUpdate struct {
	Date string `bson:"date" json:"date"`
	Note string `bson:"note" json:"note"`
}
type Injury struct {
	models.BaseModel `bson:",inline"`
	Name             string         `bson:"name" json:"name"`
	Status           string         `bson:"status" json:"status"`
	StartedAt        string         `bson:"startedAt" json:"startedAt"`
	Notes            string         `bson:"notes,omitempty" json:"notes,omitempty"`
	Updates          []InjuryUpdate `bson:"updates" json:"updates"`
}

func ValidInjuryStatus(s string) bool {
	return s == "ACTIVE" || s == "RECOVERING" || s == "RESOLVED"
}

func (i *Injury) Validate() error {
	if strings.TrimSpace(i.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	if !ValidInjuryStatus(i.Status) {
		return fmt.Errorf("status %q must be ACTIVE|RECOVERING|RESOLVED: %w", i.Status, errs.ErrInvalidInput)
	}
	if _, err := time.Parse("2006-01-02", i.StartedAt); err != nil {
		return fmt.Errorf("startedAt %q must be YYYY-MM-DD: %w", i.StartedAt, errs.ErrInvalidInput)
	}
	for _, u := range i.Updates {
		if _, err := time.Parse("2006-01-02", u.Date); err != nil {
			return fmt.Errorf("update date %q must be YYYY-MM-DD: %w", u.Date, errs.ErrInvalidInput)
		}
	}
	return nil
}
