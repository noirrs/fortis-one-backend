package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func DocumentCollection() string { return "documents" }

// ExpiringSoonDays is the window (in days) before expiry within which a
// Document's derived status becomes expiring_soon.
const ExpiringSoonDays = 60

// DocumentType classifies an expiring document.
type DocumentType string

const (
	DocPassport       DocumentType = "passport"
	DocVisa           DocumentType = "visa"
	DocDriversLicense DocumentType = "drivers_license"
	DocInsurance      DocumentType = "insurance"
	DocOther          DocumentType = "other"
)

// ValidDocumentType reports whether t is a known document type.
func ValidDocumentType(t DocumentType) bool {
	switch t {
	case DocPassport, DocVisa, DocDriversLicense, DocInsurance, DocOther:
		return true
	default:
		return false
	}
}

// DocumentStatus is the derived (never stored) validity state of a Document.
type DocumentStatus string

const (
	StatusValid        DocumentStatus = "valid"
	StatusExpiringSoon DocumentStatus = "expiring_soon"
	StatusExpired      DocumentStatus = "expired"
)

// Document is an expiring document whose expiry (Milestone.Date) anchors its
// renewal/prep tasks. Prep tasks are GroundOps missions carrying
// LinkedMilestoneID == this Document's UUID; their ids are tracked in
// Milestone.LinkedTaskIDs.
type Document struct {
	models.BaseModel     `bson:",inline"`
	scheduling.Milestone `bson:",inline"` // Date (expiry), Time, Type, Title, LinkedTaskIDs
	DocumentType         DocumentType     `bson:"documentType" json:"documentType"`
	IssuingCountry       string           `bson:"issuingCountry" json:"issuingCountry"`
	IssuedDate           string           `bson:"issuedDate,omitempty" json:"issuedDate,omitempty"`
	Notes                string           `bson:"notes" json:"notes"`
	// Status is derived at read time and never persisted.
	Status DocumentStatus `bson:"-" json:"status,omitempty"`
}

const docDateLayout = "2006-01-02"

// Validate enforces the Document's structural invariants.
func (d *Document) Validate() error {
	if !ValidDocumentType(d.DocumentType) {
		return fmt.Errorf("documentType %q: %w", d.DocumentType, errs.ErrInvalidInput)
	}
	if strings.TrimSpace(d.Title) == "" {
		return fmt.Errorf("title required: %w", errs.ErrInvalidInput)
	}
	if _, err := time.Parse(docDateLayout, d.Date); err != nil {
		return fmt.Errorf("expiry date %q: %w", d.Date, errs.ErrInvalidInput)
	}
	if d.IssuedDate != "" {
		if _, err := time.Parse(docDateLayout, d.IssuedDate); err != nil {
			return fmt.Errorf("issuedDate %q: %w", d.IssuedDate, errs.ErrInvalidInput)
		}
	}
	if d.IssuingCountry != "" && len(d.IssuingCountry) != 2 {
		return fmt.Errorf("issuingCountry %q must be ISO 3166-1 alpha-2: %w", d.IssuingCountry, errs.ErrInvalidInput)
	}
	return nil
}

// DeriveStatus computes the Document's status relative to today ("YYYY-MM-DD").
// A malformed expiry yields StatusValid (Validate guards writes, so this is a
// defensive default only).
func (d *Document) DeriveStatus(today string) DocumentStatus {
	exp, err := time.Parse(docDateLayout, d.Date)
	if err != nil {
		return StatusValid
	}
	now, err := time.Parse(docDateLayout, today)
	if err != nil {
		return StatusValid
	}
	if exp.Before(now) {
		return StatusExpired
	}
	if exp.Before(now.AddDate(0, 0, ExpiringSoonDays)) {
		return StatusExpiringSoon
	}
	return StatusValid
}
