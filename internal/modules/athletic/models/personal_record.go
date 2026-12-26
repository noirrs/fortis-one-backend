package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func PersonalRecordCollection() string { return "personal_records" }

type PersonalRecord struct {
	models.BaseModel `bson:",inline"`
	Name             string         `bson:"name" json:"name"`
	Value            StringOrNumber `bson:"value" json:"value"`
	Unit             string         `bson:"unit" json:"unit"`
	Date             string         `bson:"date" json:"date"`
	Kind             string         `bson:"kind" json:"kind"`
	Featured         bool           `bson:"featured" json:"featured"`
}

func ValidPRKind(k string) bool { return k == "LIFT" || k == "SPEED" || k == "POWER" }

func (r *PersonalRecord) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("name required: %w", errs.ErrInvalidInput)
	}
	if !ValidPRKind(r.Kind) {
		return fmt.Errorf("kind %q must be LIFT|SPEED|POWER: %w", r.Kind, errs.ErrInvalidInput)
	}
	if _, err := time.Parse("2006-01-02", r.Date); err != nil {
		return fmt.Errorf("date %q must be YYYY-MM-DD: %w", r.Date, errs.ErrInvalidInput)
	}
	return nil
}
