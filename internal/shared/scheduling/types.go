// Package scheduling holds the embeddable base types every schedulable domain
// model composes in, plus the generic materialize/cascade engine that operates
// over them. Written once; each domain plugs its own collection into the engine.
package scheduling

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/recurrence"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
)

// occurence = task/action (dated, done/skip lifecycle)
// reccurence = template (recurring spec, active/inactive, horizon date)
// milestone = fixed-date event (dated, no status, can link to prep tasks), can be used as a "pivot" for shifting linked occurrences

// Domain models embed it inline (bson:",inline").
type Occurrence struct {
	TemplateID        *uuid.UUID    `bson:"templateId,omitempty" json:"templateId,omitempty"`
	Date              string        `bson:"date" json:"date"`                     // "YYYY-MM-DD"
	Time              *string       `bson:"time,omitempty" json:"time,omitempty"` // "HH:MM"
	Status            domain.Status `bson:"status" json:"status"`
	CompletedAt       *time.Time    `bson:"completedAt,omitempty" json:"completedAt,omitempty"`
	LinkedMilestoneID *uuid.UUID    `bson:"linkedMilestoneId,omitempty" json:"linkedMilestoneId,omitempty"`
	Detached          bool          `bson:"detached" json:"detached"` // true if this occurrence was detached from its template (e.g., user edited it)
}

// RecurringSpec is the "recurring template" base.
type RecurringSpec struct {
	Recurrence  recurrence.Rule `bson:"recurrence" json:"recurrence"`
	Active      bool            `bson:"active" json:"active"`
	HorizonDate string          `bson:"horizonDate" json:"horizonDate"` // last date materialized through
}

// Milestone is the "fixed-date event" base (no status).
type Milestone struct {
	Date          string      `bson:"date" json:"date"`
	Time          *string     `bson:"time,omitempty" json:"time,omitempty"` // "HH:MM" — optional time-of-day (flight/exam/kickoff)
	Type          string      `bson:"type" json:"type"`
	Title         string      `bson:"title" json:"title"`
	LinkedTaskIDs []uuid.UUID `bson:"linkedTaskIds,omitempty" json:"linkedTaskIds,omitempty"`
}

// OccurrenceKey uniquely identifies a materialized occurrence within a collection.
type OccurrenceKey struct {
	TemplateID uuid.UUID
	Date       string
}

// Patch is a set of BSON field updates for a cascade UpdateMany.
type Patch map[string]any

// OccurrenceStore is what a domain repository implements over ITS collection so
// the generic engine can drive it. The cascade operations are template-scoped:
// they only ever touch occurrences whose templateId matches, so one template's
// edit can never affect another template's occurrences or one-off (nil
// templateId) occurrences sharing the collection.
type OccurrenceStore[T any] interface {
	// UpsertOccurrence inserts doc keyed on (templateId, date) using $setOnInsert;
	// it must never overwrite an existing occurrence.
	UpsertOccurrence(ctx context.Context, key OccurrenceKey, doc T) error
	// DeleteFutureUnprotected deletes occurrences of templateID with date >= from
	// that are not detached and not done.
	DeleteFutureUnprotected(ctx context.Context, templateID uuid.UUID, from string) error
	// UpdateFutureUnprotected applies patch to occurrences of templateID with
	// date >= from that are not detached and not done.
	UpdateFutureUnprotected(ctx context.Context, templateID uuid.UUID, from string, patch Patch) error
	// ShiftLinkedOpenOccurrences shifts every occurrence linked to milestoneID
	// that is still open (status != done AND not detached) by deltaDays,
	// preserving each occurrence's offset from the milestone. Done/detached
	// occurrences are never moved. A zero delta is a no-op. Returns the count moved.
	ShiftLinkedOpenOccurrences(ctx context.Context, milestoneID uuid.UUID, deltaDays int) (int, error)
}

// doc is a generic type that embeds one of the base types (Occurrence, RecurringSpec, Milestone) plus its own fields. The engine operates over any type T that embeds one of these bases, using the generic OccurrenceStore[T] interface to upsert occurrences and cascade updates.
