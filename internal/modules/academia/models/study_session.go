package models

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func StudySessionCollection() string { return "study_sessions" }

// StudySession is one materialized, dated instance of a StudyBlock. The
// embedded Occurrence.TemplateID is the BlockID, so the engine's (templateId,
// date) key is (blockId, date). completed ⇔ status done.
type StudySession struct {
	models.BaseModel      `bson:",inline"`
	scheduling.Occurrence `bson:",inline"` // TemplateID(=BlockID), Date, Time, Status, CompletedAt, Detached
	BlockID               uuid.UUID        `bson:"blockId" json:"blockId"`
	CourseID              *uuid.UUID       `bson:"courseId,omitempty" json:"courseId,omitempty"`
	Title                 string           `bson:"title" json:"title"`
	TopicID               *uuid.UUID       `bson:"topicId,omitempty" json:"topicId,omitempty"`
	PlannedMin            int              `bson:"plannedMin" json:"plannedMin"`
	HoursLogged           *float64         `bson:"hoursLogged,omitempty" json:"hoursLogged,omitempty"`
	Notes                 string           `bson:"notes,omitempty" json:"notes,omitempty"`
}

func (s *StudySession) Validate() error {
	if s.Date == "" {
		return fmt.Errorf("date required: %w", errs.ErrInvalidInput)
	}
	if s.Status != "" && !s.Status.Valid() {
		return fmt.Errorf("status %q invalid: %w", s.Status, errs.ErrInvalidInput)
	}
	if s.HoursLogged != nil && *s.HoursLogged < 0 {
		return fmt.Errorf("hoursLogged negative: %w", errs.ErrInvalidInput)
	}
	return nil
}
