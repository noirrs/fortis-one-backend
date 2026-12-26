// Package models defines the shared Contact entity (one outreach contact
// shape replacing the frontend's five duplicated arrays) and its append-only
// ContactActivity interaction log.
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

const dateLayout = "2006-01-02"

func ContactCollection() string         { return "contacts" }
func ContactActivityCollection() string { return "contact_activities" }

// ContactCategory buckets a contact by outreach role.
type ContactCategory string

const (
	CategoryRecruiter    ContactCategory = "recruiter"
	CategoryHousing      ContactCategory = "housing"
	CategoryProfessional ContactCategory = "professional"
	CategoryMentor       ContactCategory = "mentor"
	CategoryNetwork      ContactCategory = "network"
)

func (c ContactCategory) Valid() bool {
	switch c {
	case CategoryRecruiter, CategoryHousing, CategoryProfessional, CategoryMentor, CategoryNetwork:
		return true
	}
	return false
}

// ContactStatus is the outreach lifecycle state.
type ContactStatus string

const (
	StatusActive   ContactStatus = "active"
	StatusPending  ContactStatus = "pending"
	StatusCold     ContactStatus = "cold"
	StatusDormant  ContactStatus = "dormant"
	StatusDeclined ContactStatus = "declined"
)

func (s ContactStatus) Valid() bool {
	switch s {
	case StatusActive, StatusPending, StatusCold, StatusDormant, StatusDeclined:
		return true
	}
	return false
}

// ActivityType classifies a single interaction-log touchpoint. "other" is the
// deliberate escape hatch for anything outside the common set.
type ActivityType string

const (
	ActivityEmail   ActivityType = "email"
	ActivityCall    ActivityType = "call"
	ActivityMeeting ActivityType = "meeting"
	ActivityNote    ActivityType = "note"
	ActivityOther   ActivityType = "other"
)

func (a ActivityType) Valid() bool {
	switch a {
	case ActivityEmail, ActivityCall, ActivityMeeting, ActivityNote, ActivityOther:
		return true
	}
	return false
}

// ContactMeta holds optional links to pipeline records owned by later phases
// (Phase 6). Stored verbatim; no cross-collection resolution happens here.
type ContactMeta struct {
	LinkedTrialID   string `json:"linkedTrialId,omitempty" bson:"linkedTrialId,omitempty"`
	LinkedJobAppID  string `json:"linkedJobAppId,omitempty" bson:"linkedJobAppId,omitempty"`
	LinkedHousingID string `json:"linkedHousingId,omitempty" bson:"linkedHousingId,omitempty"`
	Source          string `json:"source,omitempty" bson:"source,omitempty"`
}

// Contact is the single shared outreach entity.
type Contact struct {
	models.BaseModel `bson:",inline"`
	Name             string          `json:"name" bson:"name"`
	Email            string          `json:"email" bson:"email"`
	Phone            string          `json:"phone" bson:"phone"`
	Role             string          `json:"role" bson:"role"`
	Organization     string          `json:"organization" bson:"organization"`
	Category         ContactCategory `json:"category" bson:"category"`
	Module           domain.Module   `json:"relatedModule" bson:"relatedModule"`
	Status           ContactStatus   `json:"status" bson:"status"`
	LastContact      string          `json:"lastContact" bson:"lastContact"`
	NextAction       string          `json:"nextAction" bson:"nextAction"`
	Notes            string          `json:"notes" bson:"notes"`
	Metadata         ContactMeta     `json:"metadata" bson:"metadata"`
}

const maxNameLen = 200

func validOptionalDate(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// Validate enforces the Contact invariants. Optional free-text fields
// (email/phone/role/organization/nextAction/notes) are not format-checked —
// only structural fields (name, enums, date) are.
func (c *Contact) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("name is required: %w", errs.ErrInvalidInput)
	}
	if len(c.Name) > maxNameLen {
		return fmt.Errorf("name too long: %w", errs.ErrInvalidInput)
	}
	if !c.Category.Valid() {
		return fmt.Errorf("invalid category %q: %w", c.Category, errs.ErrInvalidInput)
	}
	if !c.Module.Valid() {
		return fmt.Errorf("invalid relatedModule %q: %w", c.Module, errs.ErrInvalidInput)
	}
	if !c.Status.Valid() {
		return fmt.Errorf("invalid status %q: %w", c.Status, errs.ErrInvalidInput)
	}
	if !validOptionalDate(c.LastContact) {
		return fmt.Errorf("lastContact %q must be YYYY-MM-DD: %w", c.LastContact, errs.ErrInvalidInput)
	}
	return nil
}

// ContactActivity is one append-only interaction-log touchpoint.
type ContactActivity struct {
	models.BaseModel `bson:",inline"`
	ContactID        uuid.UUID    `json:"contactId" bson:"contactId"`
	Type             ActivityType `json:"type" bson:"type"`
	Note             string       `json:"note" bson:"note"`
	Date             string       `json:"date" bson:"date"`
}

func (a *ContactActivity) Validate() error {
	if a.ContactID == uuid.Nil {
		return fmt.Errorf("contactId is required: %w", errs.ErrInvalidInput)
	}
	if !a.Type.Valid() {
		return fmt.Errorf("invalid activity type %q: %w", a.Type, errs.ErrInvalidInput)
	}
	if _, err := time.Parse(dateLayout, a.Date); err != nil {
		return fmt.Errorf("date %q must be YYYY-MM-DD: %w", a.Date, errs.ErrInvalidInput)
	}
	return nil
}
