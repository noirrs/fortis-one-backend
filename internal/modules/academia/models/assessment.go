package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	"github.com/noirrs/fortis-one-backend/internal/shared/types/domain"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func AssessmentCollection() string { return "assessments" }

const assessDateLayout = "2006-01-02"

// AssessmentKind discriminates the graded milestone types that used to be split
// across exams/assignments collections; now one collection, one shape.
type AssessmentKind string

const (
	KindExam       AssessmentKind = "exam"
	KindAssignment AssessmentKind = "assignment"
	KindQuiz       AssessmentKind = "quiz"
	KindProject    AssessmentKind = "project"
	KindOther      AssessmentKind = "other"
)

func ValidAssessmentKind(k AssessmentKind) bool {
	switch k {
	case KindExam, KindAssignment, KindQuiz, KindProject, KindOther:
		return true
	default:
		return false
	}
}

// Assessment is a dated, optionally-weighted-and-scored milestone on a course.
// It embeds scheduling.Milestone (Date/Time/Type/Title/LinkedTaskIDs) exactly
// like logistics.Document; prep tasks are GroundOps missions carrying
// LinkedMilestoneID == this Assessment's UUID.
type Assessment struct {
	models.BaseModel     `bson:",inline"`
	scheduling.Milestone `bson:",inline"`
	CourseID             uuid.UUID      `bson:"courseId" json:"courseId"`
	Kind                 AssessmentKind `bson:"kind" json:"kind"`
	Weight               *float64       `bson:"weight,omitempty" json:"weight,omitempty"`
	Score                *float64       `bson:"score,omitempty" json:"score,omitempty"`
	// ScoreOutOf, when set, is the maximum raw mark (e.g. 50 in "45/50"); the
	// running grade then uses score/scoreOutOf. When nil, Score is already a
	// percentage. Must be > 0 when present.
	ScoreOutOf *float64 `bson:"scoreOutOf,omitempty" json:"scoreOutOf,omitempty"`
	Notes      string   `bson:"notes,omitempty" json:"notes,omitempty"`
	// Priority is the operator's optional ranking of this assessment ("" = unset).
	Priority domain.Priority `bson:"priority,omitempty" json:"priority,omitempty"`
	// Source/ExternalID tie this assessment to an external system. Source is ""
	// for an operator-created assessment and models.SourceLMS when imported
	// from a Canvas assignment; ExternalID is then the Canvas assignment id (as a
	// string). Together with CourseID they form the sync upsert key.
	Source     string `bson:"source,omitempty" json:"source,omitempty"`
	ExternalID string `bson:"externalId,omitempty" json:"externalId,omitempty"`
}

func (a *Assessment) Validate() error {
	if a.CourseID == uuid.Nil {
		return fmt.Errorf("courseId required: %w", errs.ErrInvalidInput)
	}
	if !ValidAssessmentKind(a.Kind) {
		return fmt.Errorf("kind %q: %w", a.Kind, errs.ErrInvalidInput)
	}
	if strings.TrimSpace(a.Title) == "" {
		return fmt.Errorf("title required: %w", errs.ErrInvalidInput)
	}
	if _, err := time.Parse(assessDateLayout, a.Date); err != nil {
		return fmt.Errorf("date %q: %w", a.Date, errs.ErrInvalidInput)
	}
	if a.Weight != nil && *a.Weight <= 0 {
		return fmt.Errorf("weight must be > 0: %w", errs.ErrInvalidInput)
	}
	if a.Score != nil && *a.Score < 0 {
		return fmt.Errorf("score must be >= 0: %w", errs.ErrInvalidInput)
	}
	if a.ScoreOutOf != nil && *a.ScoreOutOf <= 0 {
		return fmt.Errorf("scoreOutOf must be > 0: %w", errs.ErrInvalidInput)
	}
	if a.Priority != "" && !a.Priority.Valid() {
		return fmt.Errorf("priority %q invalid: %w", a.Priority, errs.ErrInvalidInput)
	}
	return nil
}
