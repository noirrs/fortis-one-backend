package models_test

import (
	"testing"

	"errors"
	"github.com/noirrs/fortis-one-backend/internal/modules/logistics/models"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func validDoc() *models.Document {
	d := &models.Document{
		DocumentType:   models.DocPassport,
		IssuingCountry: "DE",
	}
	d.Title = "DE Passport"
	d.Date = "2027-01-01" // expiry
	return d
}

func TestDocument_Validate_OK(t *testing.T) {
	if err := validDoc().Validate(); err != nil {
		t.Fatalf("valid doc rejected: %v", err)
	}
}

func TestDocument_Validate_Rejects(t *testing.T) {
	cases := map[string]func(*models.Document){
		"bad type":        func(d *models.Document) { d.DocumentType = "wizard" },
		"empty title":     func(d *models.Document) { d.Title = "  " },
		"bad expiry":      func(d *models.Document) { d.Date = "01/01/2027" },
		"bad issuedDate":  func(d *models.Document) { d.IssuedDate = "nope" },
		"bad country len": func(d *models.Document) { d.IssuingCountry = "CAN" },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			d := validDoc()
			mut(d)
			if err := d.Validate(); !errors.Is(err, errs.ErrInvalidInput) {
				t.Errorf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestDocument_DeriveStatus(t *testing.T) {
	d := validDoc()
	d.Date = "2026-08-01"
	if got := d.DeriveStatus("2026-09-01"); got != models.StatusExpired {
		t.Errorf("past expiry: got %q want expired", got)
	}
	if got := d.DeriveStatus("2026-07-01"); got != models.StatusExpiringSoon { // within 60d
		t.Errorf("within window: got %q want expiring_soon", got)
	}
	if got := d.DeriveStatus("2026-01-01"); got != models.StatusValid { // far away
		t.Errorf("far off: got %q want valid", got)
	}
}
