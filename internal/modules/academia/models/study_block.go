package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/noirrs/fortis-one-backend/internal/shared/models"
	"github.com/noirrs/fortis-one-backend/internal/shared/scheduling"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

func StudyBlockCollection() string { return "study_blocks" }

// StudyBlock is a recurring study-schedule template. It embeds the shared
// RecurringSpec (a single Recurrence rule + Active + HorizonDate) and
// materializes StudySession instances via the shared engine. Unlike Athletic
// training programs, study blocks are independent — many can be active at once.
type StudyBlock struct {
	models.BaseModel         `bson:",inline"`
	scheduling.RecurringSpec `bson:",inline"` // Recurrence + Active + HorizonDate
	CourseID                 *uuid.UUID       `bson:"courseId,omitempty" json:"courseId,omitempty"` // nil = general study
	Title                    string           `bson:"title" json:"title"`
	Time                     string           `bson:"time,omitempty" json:"time,omitempty"` // "HH:MM" optional
	DurationMin              int              `bson:"durationMin" json:"durationMin"`       // planned minutes
	TopicID                  *uuid.UUID       `bson:"topicId,omitempty" json:"topicId,omitempty"`
}

func (b *StudyBlock) Validate() error {
	if b.Title == "" {
		return fmt.Errorf("title required: %w", errs.ErrInvalidInput)
	}
	if b.DurationMin < 0 {
		return fmt.Errorf("durationMin negative: %w", errs.ErrInvalidInput)
	}
	if b.Time != "" {
		if _, err := time.Parse("15:04", b.Time); err != nil {
			return fmt.Errorf("time %q must be HH:MM: %w", b.Time, errs.ErrInvalidInput)
		}
	}
	return b.Recurrence.Validate()
}
